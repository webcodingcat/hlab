//go:build linux

package linux_test

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/hostnet"
	hlinux "github.com/webcodingcat/hlab/internal/hostnet/linux"
)

// dialError is what a TCP connect returns with errno e.
func dialError(e syscall.Errno) error {
	return &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", e)}
}

// fakeDial answers every dial with err and records the addresses dialled.
type fakeDial struct {
	mu    sync.Mutex
	err   error
	addrs []netip.AddrPort
}

func (f *fakeDial) dial(_ context.Context, a netip.AddrPort) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addrs = append(f.addrs, a)
	return f.err
}

func (f *fakeDial) dialled() []netip.AddrPort {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]netip.AddrPort(nil), f.addrs...)
}

// saysNothingChanged reports whether msg says hlab changed nothing.
func saysNothingChanged(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "changed nothing") || strings.Contains(m, "changes nothing") ||
		strings.Contains(m, "not changed") || strings.Contains(m, "did not change")
}

func TestFirewall(t *testing.T) {
	t.Run("LHOST_09_Message", func(t *testing.T) {
		const bridge = "hlabdev"
		ufw := "sudo ufw route allow in on hlabdev out on hlabdev"
		fwdZone := "sudo firewall-cmd --permanent --zone=trusted --change-interface=hlabdev"
		fwdReload := "sudo firewall-cmd --reload"
		docker := "sudo iptables -I DOCKER-USER -i hlabdev -o hlabdev -j ACCEPT"
		all := []string{ufw, fwdZone, docker}

		cases := []struct {
			name  string
			facts hlinux.FirewallFacts
			want  []string // commands the message holds
			words []string // further words the message holds
		}{
			{"ufw", hlinux.FirewallFacts{BridgeNFCallIptables: true, UFW: true}, []string{ufw}, nil},
			{"firewalld", hlinux.FirewallFacts{BridgeNFCallIptables: true, Firewalld: true}, []string{fwdZone, fwdReload}, nil},
			{"docker", hlinux.FirewallFacts{BridgeNFCallIptables: true, DockerUser: true}, []string{docker}, nil},
			{"several", hlinux.FirewallFacts{BridgeNFCallIptables: true, UFW: true, Firewalld: true, DockerUser: true},
				[]string{ufw, fwdZone, fwdReload, docker}, nil},
			{"none found", hlinux.FirewallFacts{BridgeNFCallIptables: true}, nil, []string{"br_netfilter", "forward", bridge}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				msg := hlinux.FirewallMessage(bridge, tc.facts)
				for _, w := range append(append([]string{}, tc.want...), tc.words...) {
					if !strings.Contains(msg, w) {
						t.Errorf("message lacks %q:\n%s", w, msg)
					}
				}
				for _, c := range all {
					if !strings.Contains(strings.Join(tc.want, "\n"), c) && strings.Contains(msg, c) {
						t.Errorf("message names %q, a firewall not found:\n%s", c, msg)
					}
				}
				// One line each: no line holds the commands of two firewalls.
				for line := range strings.Lines(msg) {
					n := 0
					for _, c := range all {
						if strings.Contains(line, c) {
							n++
						}
					}
					if n > 1 {
						t.Errorf("line %q names more than one firewall", line)
					}
				}
				if !saysNothingChanged(msg) {
					t.Errorf("message does not say hlab changed nothing:\n%s", msg)
				}
			})
		}
	})

	t.Run("LHOST_09_Probe", func(t *testing.T) {
		cfg := config()
		cfg.Agent = netip.MustParseAddrPort("198.19.0.1:8443")
		const original = "nameserver 192.168.178.1\nsearch fritz.box\n"
		cases := []struct {
			name    string
			facts   hlinux.FirewallFacts
			err     error
			blocked bool
		}{
			{"br_netfilter off", hlinux.FirewallFacts{UFW: true}, dialError(syscall.ETIMEDOUT), false},
			{"connects", hlinux.FirewallFacts{BridgeNFCallIptables: true, UFW: true}, nil, false},
			{"refused", hlinux.FirewallFacts{BridgeNFCallIptables: true, UFW: true}, dialError(syscall.ECONNREFUSED), false},
			{"keeps failing", hlinux.FirewallFacts{BridgeNFCallIptables: true, UFW: true}, dialError(syscall.ETIMEDOUT), true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				conf := filepath.Join(t.TempDir(), "resolv.conf")
				writeFile(t, conf, original, 0o644)
				before := snapshot(t, conf)
				state := t.TempDir()
				d := &fakeDial{err: tc.err}
				opts, _ := nameOptions(state, conf, "")
				opts.FirewallFacts = func(context.Context) hlinux.FirewallFacts { return tc.facts }
				opts.Dial = d.dial
				opts.ProbeEvery = 10 * time.Millisecond
				opts.ProbeTimeout = 200 * time.Millisecond
				h := hlinux.New(opts)
				t.Cleanup(func() { _ = h.Down(context.Background()) })

				err := h.Up(ctx, cfg)
				dialled := d.dialled()
				if !tc.facts.BridgeNFCallIptables && len(dialled) != 0 {
					t.Errorf("with br_netfilter off Up dialled %v", dialled)
				}
				if tc.facts.BridgeNFCallIptables && (len(dialled) == 0 || dialled[0] != cfg.Agent) {
					t.Errorf("Up dialled %v, want %v", dialled, cfg.Agent)
				}
				if !tc.blocked {
					if err != nil {
						t.Fatalf("Up: %v", err)
					}
					return
				}

				var pe *hostnet.ProblemError
				if !errors.As(err, &pe) {
					t.Fatalf("Up = %v, want a *hostnet.ProblemError", err)
				}
				want := hostnet.Problem{
					Code:    hostnet.ProblemFirewallBlocks,
					Message: hlinux.FirewallMessage(tag, tc.facts),
					Fatal:   true,
				}
				if pe.Problem != want {
					t.Errorf("problem = %+v, want %+v", pe.Problem, want)
				}
				if got := snapshot(t, conf); got != before {
					t.Errorf("resolver file after a blocked Up = %+v, want unchanged %+v", got, before)
				}
			})
		}
	})
}
