//go:build linux

package linux

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/google/nftables"

	"github.com/webcodingcat/hlab/internal/hostnet"
)

const (
	busFirewalld   = "org.fedoraproject.FirewallD1"
	bridgeNFCall   = "/proc/sys/net/bridge/bridge-nf-call-iptables"
	ufwConf        = "/etc/ufw/ufw.conf"
	dockerUserName = "DOCKER-USER"
)

// FirewallFacts is what the firewall check reads.
type FirewallFacts struct {
	BridgeNFCallIptables bool // /proc/sys/net/bridge/bridge-nf-call-iptables is 1
	UFW                  bool // /etc/ufw/ufw.conf has ENABLED=yes
	Firewalld            bool // org.fedoraproject.FirewallD1 has an owner
	DockerUser           bool // chain DOCKER-USER exists in table ip filter
}

// FirewallMessage names every firewall found and its command for bridge.
func FirewallMessage(bridge string, f FirewallFacts) string {
	var b strings.Builder
	b.WriteString("A host firewall blocks the traffic through the bridge " + bridge + "; hlab changed nothing on it. Run:\n")
	found := false
	if f.UFW {
		found = true
		fmt.Fprintf(&b, "ufw: sudo ufw route allow in on %s out on %s\n", bridge, bridge)
	}
	if f.Firewalld {
		found = true
		fmt.Fprintf(&b, "firewalld: sudo firewall-cmd --permanent --zone=trusted --change-interface=%s, then sudo firewall-cmd --reload\n", bridge)
	}
	if f.DockerUser {
		found = true
		fmt.Fprintf(&b, "Docker: sudo iptables -I DOCKER-USER -i %s -o %s -j ACCEPT\n", bridge, bridge)
	}
	if !found {
		fmt.Fprintf(&b, "br_netfilter sends bridged traffic through the firewall; allow forwarding in on %s and out on %s in the firewall you use.\n", bridge, bridge)
	}
	return strings.TrimRight(b.String(), "\n")
}

// readFirewallFacts reads the host.
func (h *HostNet) readFirewallFacts(context.Context) FirewallFacts {
	var f FirewallFacts
	if b, err := os.ReadFile(bridgeNFCall); err == nil {
		f.BridgeNFCallIptables = strings.TrimSpace(string(b)) == "1"
	}
	if file, err := os.Open(ufwConf); err == nil {
		sc := bufio.NewScanner(file)
		for sc.Scan() {
			if strings.EqualFold(strings.TrimSpace(sc.Text()), "ENABLED=yes") {
				f.UFW = true
			}
		}
		_ = file.Close()
	}
	onBus := h.opts.OnBus
	if onBus == nil {
		onBus = busHasOwner
	}
	f.Firewalld = onBus(busFirewalld)
	if c, err := nftables.New(); err == nil {
		if chains, err := c.ListChains(); err == nil {
			for _, ch := range chains {
				if ch.Name == dockerUserName && ch.Table != nil && ch.Table.Name == "filter" && ch.Table.Family == nftables.TableFamilyIPv4 {
					f.DockerUser = true
				}
			}
		}
	}
	return f
}

func dialTCP(ctx context.Context, a netip.AddrPort) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", a.String())
	if err == nil {
		_ = c.Close()
	}
	return err
}

// probeFirewall dials the agent through the bridge when br_netfilter is on;
// a connect or a refusal shows the path is open. It keeps trying until
// ProbeTimeout, then returns the firewall_blocks problem.
func (h *HostNet) probeFirewall(ctx context.Context, cfg hostnet.Config) error {
	if !cfg.Agent.IsValid() {
		return nil
	}
	facts := h.opts.FirewallFacts
	if facts == nil {
		facts = h.readFirewallFacts
	}
	f := facts(ctx)
	if !f.BridgeNFCallIptables {
		return nil
	}
	dial, every, timeout := h.opts.Dial, h.opts.ProbeEvery, h.opts.ProbeTimeout
	if dial == nil {
		dial = dialTCP
	}
	if every == 0 {
		every = 2 * time.Second
	}
	if timeout == 0 {
		timeout = 3 * time.Minute
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		err := dial(ctx, cfg.Agent)
		if err == nil || errors.Is(err, syscall.ECONNREFUSED) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return &hostnet.ProblemError{Problem: hostnet.Problem{
				Code:    hostnet.ProblemFirewallBlocks,
				Message: FirewallMessage(h.opts.Tag, f),
				Fatal:   true,
			}}
		case <-tick.C:
		}
	}
}
