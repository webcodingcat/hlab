//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/nftables"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// routeProtocol marks the routes hlab adds, so Down finds them.
const routeProtocol = 98

// Options configures a HostNet.
type Options struct {
	Tag        string // profile tag; links "<Tag>", "<Tag>-host", "<Tag>-hp", "<Tag>-t*"
	StateDir   string
	Net        NetOps   // nil: netlink
	Resolver   Resolver // nil: D-Bus, when IsResolvedStub and resolve1 is on the bus
	NFT        qemu.NFT // nil: nftables.New()
	ResolvConf string   // "" = /etc/resolv.conf, the file taken over

	OnBus             func(name string) bool                            // nil: NameHasOwner on the system bus
	ResolvconfVersion func(ctx context.Context) string                  // nil: `resolvconf --version`, first line
	Resolvconf        Runner                                            // nil: exec
	RewriteEvery      time.Duration                                     // 0: 5 s
	FirewallFacts     func(ctx context.Context) FirewallFacts           // nil: read the host
	Dial              func(ctx context.Context, a netip.AddrPort) error // nil: TCP connect
	ProbeEvery        time.Duration                                     // 0: 2 s
	ProbeTimeout      time.Duration                                     // 0: 3 min
}

// Runner runs a host command with stdin; tests pass a fake.
type Runner interface {
	Run(ctx context.Context, stdin []byte, name string, args ...string) error
}

// HostNet implements hostnet.HostNet for Linux.
type HostNet struct {
	opts Options

	mu       sync.Mutex
	resolver Resolver // set once chosen, in mode resolved
	mode     Mode
	chosen   bool
	zones    []string
	cfg      hostnet.Config
	up       bool
	cancel   context.CancelFunc
}

var _ hostnet.HostNet = (*HostNet)(nil)

// New returns a HostNet for opts.
func New(opts Options) *HostNet {
	if opts.Net == nil {
		opts.Net = netlinkOps{}
	}
	if opts.ResolvConf == "" {
		opts.ResolvConf = "/etc/resolv.conf"
	}
	return &HostNet{opts: opts}
}

func (h *HostNet) hostLink() string { return h.opts.Tag + "-host" }

// readResolvConf returns the file and its link target ("" for a plain file).
func (h *HostNet) readResolvConf() ([]byte, string) {
	target, _ := os.Readlink(h.opts.ResolvConf)
	b, _ := os.ReadFile(h.opts.ResolvConf)
	return b, target
}

// choose restores a takeover left by a crash, then detects the mode once.
func (h *HostNet) choose(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.chosen {
		return
	}
	h.chosen = true
	_ = h.restore(ctx)
	if h.opts.Resolver != nil {
		h.mode, h.resolver = ModeResolved, h.opts.Resolver
		return
	}
	h.mode = DetectMode(h.readFacts(ctx))
	if h.mode == ModeResolved {
		if r, ok := newDBusResolver(); ok {
			h.resolver = r
		} else {
			h.mode = ModeDirect
		}
	}
}

// Mode returns the mode chosen for this start (detecting it on first use,
// after restoring a takeover left by a crash).
func (h *HostNet) Mode(ctx context.Context) Mode {
	h.choose(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mode
}

// resolverMode returns the resolver when names go through systemd-resolved.
func (h *HostNet) resolverMode(ctx context.Context) Resolver {
	h.choose(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.resolver
}

// Check reports the host's problems.
func (h *HostNet) Check(ctx context.Context, cfg hostnet.Config) []hostnet.Problem {
	h.choose(ctx)
	return CheckProblems(cfg, ReadProbe(ctx, cfg, h.opts.Tag))
}

// Up sets the host address and route and takes the names over.
func (h *HostNet) Up(ctx context.Context, cfg hostnet.Config) error {
	if err := h.opts.Net.SetAddr(h.hostLink(), cfg.HostAddr); err != nil {
		return fmt.Errorf("set host address: %w", err)
	}
	err := h.opts.Net.AddRoute(Route{Dst: cfg.PublicRange, Via: cfg.ApplianceAddr, Link: h.hostLink(), Protocol: routeProtocol})
	if err != nil {
		return fmt.Errorf("add route: %w", err)
	}
	h.mu.Lock()
	h.cfg, h.up = cfg, true
	h.mu.Unlock()
	if err := h.probeFirewall(ctx, cfg); err != nil {
		return err
	}
	switch h.Mode(ctx) {
	case ModeResolvconf:
		return h.resolvconfAdd(ctx, cfg.ApplianceAddr)
	case ModeNetworkManager, ModeDirect:
		if err := h.takeOver(cfg.ApplianceAddr); err != nil {
			return err
		}
		wctx, cancel := context.WithCancel(context.Background())
		h.mu.Lock()
		if h.cancel != nil {
			h.cancel()
		}
		h.cancel = cancel
		h.mu.Unlock()
		go h.keepOurs(wctx, cfg.ApplianceAddr)
		return nil
	}
	r := h.resolverMode(ctx)
	if r == nil {
		return nil
	}
	if err := h.apply(ctx, r); err != nil {
		return err
	}
	wctx, cancel := context.WithCancel(context.Background())
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
	}
	h.cancel = cancel
	h.mu.Unlock()
	restarts := r.Restarts(wctx)
	go func() {
		for {
			select {
			case <-wctx.Done():
				return
			case <-restarts:
				_ = h.apply(wctx, r)
			}
		}
	}()
	return nil
}

func (h *HostNet) ifindex() (int32, bool, error) {
	links, err := h.opts.Net.Links()
	if err != nil {
		return 0, false, err
	}
	for _, l := range links {
		if l.Name == h.hostLink() {
			return int32(l.Index), true, nil
		}
	}
	return 0, false, nil
}

// apply tells resolved: DNS of the appliance, every zone routing-only, no
// default route.
func (h *HostNet) apply(ctx context.Context, r Resolver) error {
	idx, ok, err := h.ifindex()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("link %s not found", h.hostLink())
	}
	h.mu.Lock()
	cfg := h.cfg
	domains := slices.Clone(cfg.BaseZones)
	domains = append(domains, h.zones...)
	h.mu.Unlock()
	slices.Sort(domains)
	domains = slices.Compact(domains)
	if err := r.SetLinkDNS(ctx, idx, []netip.Addr{cfg.ApplianceAddr}); err != nil {
		return fmt.Errorf("set link DNS: %w", err)
	}
	if err := r.SetLinkDomains(ctx, idx, domains); err != nil {
		return fmt.Errorf("set link domains: %w", err)
	}
	if err := r.SetLinkDefaultRoute(ctx, idx, false); err != nil {
		return fmt.Errorf("set link default route: %w", err)
	}
	return nil
}

// SetZones replaces the zones next to the base zones.
func (h *HostNet) SetZones(ctx context.Context, zones []string) error {
	h.mu.Lock()
	h.zones = slices.Clone(zones)
	up := h.up
	h.mu.Unlock()
	r := h.resolverMode(ctx)
	if !up || r == nil {
		return nil
	}
	return h.apply(ctx, r)
}

// isOwn reports whether name is a link of the tag.
func (h *HostNet) isOwn(name string) bool {
	t := h.opts.Tag
	return name == t || name == t+"-host" || name == t+"-hp" || strings.HasPrefix(name, t+"-t") && isDigits(name[len(t)+2:])
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Down removes the tag's routes, links, resolver settings and bridge table;
// it needs no state and a second call is no error.
func (h *HostNet) Down(ctx context.Context) error {
	h.mu.Lock()
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.up = false
	h.mu.Unlock()

	var errs []error
	routes, err := h.opts.Net.Routes(routeProtocol)
	if err != nil {
		errs = append(errs, err)
	}
	for _, r := range routes {
		if h.isOwn(r.Link) {
			if err := h.opts.Net.DeleteRoute(r); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if r := h.resolverMode(ctx); r != nil {
		if idx, ok, err := h.ifindex(); err != nil {
			errs = append(errs, err)
		} else if ok {
			if err := r.RevertLink(ctx, idx); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if err := h.restore(ctx); err != nil {
		errs = append(errs, err)
	}
	links, err := h.opts.Net.Links()
	if err != nil {
		errs = append(errs, err)
	}
	for _, l := range links {
		if h.isOwn(l.Name) {
			if err := h.opts.Net.DeleteLink(l.Name); err != nil && !errors.Is(err, ErrLinkGone) {
				errs = append(errs, err)
			}
		}
	}
	nft := h.opts.NFT
	if nft == nil {
		c, err := nftables.New()
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		nft = c
	}
	if err := qemu.DeleteBridgeTable(nft, h.opts.Tag); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// WatchWSL does nothing on Linux.
func (h *HostNet) WatchWSL(context.Context, func(hostnet.WSLInfo)) {}

// DNSServers returns the user network's forwarder in resolved mode, else the
// IPv4 servers of the resolver file before the takeover.
func (h *HostNet) DNSServers(ctx context.Context) ([]netip.Addr, error) {
	if h.resolverMode(ctx) != nil {
		return []netip.Addr{netip.MustParseAddr("10.0.2.3")}, nil
	}
	if rec, ok := h.readRecord(); ok {
		return originalServers(rec.Content), nil
	}
	b, _ := h.readResolvConf()
	return originalServers(b), nil
}
