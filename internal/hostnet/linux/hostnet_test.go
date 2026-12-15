//go:build linux

package linux_test

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/google/nftables"

	"github.com/webcodingcat/hlab/internal/hostnet"
	hlinux "github.com/webcodingcat/hlab/internal/hostnet/linux"
)

// tag is the profile tag of these tests; "hlabdev" (the dev profile) shares
// its prefix and must stay untouched.
const tag = "hlab"

func config() hostnet.Config {
	return hostnet.Config{
		PublicRange:   netip.MustParsePrefix("198.19.0.0/16"),
		HostAddr:      netip.MustParsePrefix("198.19.0.2/30"),
		ApplianceAddr: netip.MustParseAddr("198.19.0.1"),
		SwitchName:    tag,
		BaseZones:     []string{"hetzner.internal", "19.198.in-addr.arpa"},
	}
}

// stubResolvConf makes /etc/resolv.conf as systemd-resolved leaves it: a
// symlink to its stub file, which names only 127.0.0.53.
func stubResolvConf(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	stub := filepath.Join(dir, "stub-resolv.conf")
	if err := os.WriteFile(stub, []byte("nameserver 127.0.0.53\noptions edns0 trust-ad\nsearch .\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "resolv.conf")
	if err := os.Symlink(stub, conf); err != nil {
		t.Fatal(err)
	}
	return conf
}

// fakeNet is the netlink fake: links and routes of the host.
type fakeNet struct {
	mu     sync.Mutex
	links  []hlinux.Link
	routes []hlinux.Route
	addrs  map[string][]netip.Prefix
}

func (f *fakeNet) Links() ([]hlinux.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.links), nil
}

func (f *fakeNet) DeleteLink(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.links, func(l hlinux.Link) bool { return l.Name == name })
	if i < 0 {
		return fmt.Errorf("link %s not found", name)
	}
	f.links = slices.Delete(f.links, i, i+1)
	return nil
}

func (f *fakeNet) SetAddr(link string, p netip.Prefix) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.links, func(l hlinux.Link) bool { return l.Name == link }) {
		return fmt.Errorf("link %s not found", link)
	}
	if f.addrs == nil {
		f.addrs = map[string][]netip.Prefix{}
	}
	f.addrs[link] = append(f.addrs[link], p)
	return nil
}

// Routes returns the routes of protocol; 0 returns all, as netlink does.
func (f *fakeNet) Routes(protocol int) ([]hlinux.Route, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []hlinux.Route
	for _, r := range f.routes {
		if protocol == 0 || r.Protocol == protocol {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeNet) AddRoute(r hlinux.Route) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes = append(f.routes, r)
	return nil
}

func (f *fakeNet) DeleteRoute(r hlinux.Route) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := slices.IndexFunc(f.routes, func(x hlinux.Route) bool {
		return x.Dst == r.Dst && x.Protocol == r.Protocol && (r.Link == "" || x.Link == r.Link)
	})
	if i < 0 {
		return fmt.Errorf("route %v not found", r.Dst)
	}
	f.routes = slices.Delete(f.routes, i, i+1)
	return nil
}

func (f *fakeNet) linkNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, l := range f.links {
		out = append(out, l.Name)
	}
	slices.Sort(out)
	return out
}

// resolverCall is one call to the resolve1 fake.
type resolverCall struct {
	method  string
	ifindex int32
	servers []netip.Addr
	domains []string
	on      bool
}

// fakeResolver records the calls to org.freedesktop.resolve1; a send on
// restart is a restart of systemd-resolved.
type fakeResolver struct {
	mu      sync.Mutex
	calls   []resolverCall
	changed chan struct{}
	restart chan struct{}
}

func newFakeResolver() *fakeResolver {
	return &fakeResolver{changed: make(chan struct{}, 1), restart: make(chan struct{})}
}

func (f *fakeResolver) record(c resolverCall) error {
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	select {
	case f.changed <- struct{}{}:
	default:
	}
	return nil
}

func (f *fakeResolver) SetLinkDNS(_ context.Context, ifindex int32, servers []netip.Addr) error {
	return f.record(resolverCall{method: "SetLinkDNS", ifindex: ifindex, servers: slices.Clone(servers)})
}

func (f *fakeResolver) SetLinkDomains(_ context.Context, ifindex int32, routingOnly []string) error {
	return f.record(resolverCall{method: "SetLinkDomains", ifindex: ifindex, domains: slices.Clone(routingOnly)})
}

func (f *fakeResolver) SetLinkDefaultRoute(_ context.Context, ifindex int32, on bool) error {
	return f.record(resolverCall{method: "SetLinkDefaultRoute", ifindex: ifindex, on: on})
}

func (f *fakeResolver) RevertLink(_ context.Context, ifindex int32) error {
	return f.record(resolverCall{method: "RevertLink", ifindex: ifindex})
}

func (f *fakeResolver) Restarts(context.Context) <-chan struct{} { return f.restart }

func (f *fakeResolver) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeResolver) since(n int) []resolverCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls[n:])
}

// fakeNFT holds the host's nftables tables; deletions take effect at Flush,
// and deleting a missing table fails the flush as the kernel does.
type fakeNFT struct {
	mu      sync.Mutex
	tables  []nftables.Table
	pending []nftables.Table
	added   []string
}

func (f *fakeNFT) ListTablesOfFamily(fam nftables.TableFamily) ([]*nftables.Table, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*nftables.Table
	for _, t := range f.tables {
		if t.Family == fam {
			out = append(out, &nftables.Table{Name: t.Name, Family: t.Family})
		}
	}
	return out, nil
}

func (f *fakeNFT) AddTable(t *nftables.Table) *nftables.Table {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, "table "+t.Name)
	return t
}

func (f *fakeNFT) DelTable(t *nftables.Table) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pending = append(f.pending, nftables.Table{Name: t.Name, Family: t.Family})
}

func (f *fakeNFT) AddChain(c *nftables.Chain) *nftables.Chain {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, "chain "+c.Name)
	return c
}

func (f *fakeNFT) AddRule(r *nftables.Rule) *nftables.Rule {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.added = append(f.added, "rule")
	return r
}

func (f *fakeNFT) Flush() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	pending := f.pending
	f.pending = nil
	for _, d := range pending {
		i := slices.IndexFunc(f.tables, func(t nftables.Table) bool { return t.Name == d.Name && t.Family == d.Family })
		if i < 0 {
			return fmt.Errorf("delete table %s: no such file or directory", d.Name)
		}
		f.tables = slices.Delete(f.tables, i, i+1)
	}
	return nil
}

func (f *fakeNFT) names() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, t := range f.tables {
		out = append(out, fmt.Sprintf("%d %s", t.Family, t.Name))
	}
	slices.Sort(out)
	return out
}

func TestHostNet(t *testing.T) {
	t.Run("LLIFE_07", func(t *testing.T) {
		ctx := t.Context()
		const hostIndex = 12
		others := []hlinux.Link{
			{Name: "lo", Index: 1}, {Name: "eth0", Index: 2}, {Name: "docker0", Index: 3},
			{Name: "hlabdev", Index: 4}, {Name: "hlabdev-host", Index: 5}, {Name: "hlabdev-t0", Index: 6},
		}
		net := &fakeNet{
			links: append(slices.Clone(others),
				hlinux.Link{Name: tag, Index: 10},
				hlinux.Link{Name: tag + "-hp", Index: 11},
				hlinux.Link{Name: tag + "-host", Index: hostIndex},
				hlinux.Link{Name: tag + "-t0", Index: 13},
				hlinux.Link{Name: tag + "-t1", Index: 14},
			),
		}
		otherRoutes := []hlinux.Route{
			{Dst: netip.MustParsePrefix("0.0.0.0/0"), Via: netip.MustParseAddr("192.168.1.1"), Link: "eth0", Protocol: 16},
			{Dst: netip.MustParsePrefix("172.17.0.0/16"), Link: "docker0", Protocol: 2},
			{Dst: netip.MustParsePrefix("10.20.0.0/16"), Via: netip.MustParseAddr("192.168.1.2"), Link: "eth0", Protocol: 4},
			// the dev profile's route: protocol 98 too, but on its own link
			{Dst: netip.MustParsePrefix("198.18.0.0/16"), Via: netip.MustParseAddr("198.18.0.1"), Link: "hlabdev-host", Protocol: 98},
		}
		net.routes = append(slices.Clone(otherRoutes),
			hlinux.Route{Dst: netip.MustParsePrefix("198.19.0.0/16"), Via: netip.MustParseAddr("198.19.0.1"), Link: tag + "-host", Protocol: 98},
		)
		res := newFakeResolver()
		nft := &fakeNFT{tables: []nftables.Table{
			{Name: tag, Family: nftables.TableFamilyBridge},
			{Name: "hlabdev", Family: nftables.TableFamilyBridge},
			{Name: "other", Family: nftables.TableFamilyBridge},
			{Name: "ufw", Family: nftables.TableFamilyINet},
			{Name: "filter", Family: nftables.TableFamilyIPv4},
		}}
		wantTables := []string{}
		for _, tb := range nft.tables[1:] {
			wantTables = append(wantTables, fmt.Sprintf("%d %s", tb.Family, tb.Name))
		}
		slices.Sort(wantTables)

		h := hlinux.New(hlinux.Options{
			Tag:        tag,
			StateDir:   t.TempDir(),
			Net:        net,
			Resolver:   res,
			NFT:        nft,
			ResolvConf: stubResolvConf(t),
		})
		if err := h.Down(ctx); err != nil {
			t.Fatalf("Down: %v", err)
		}

		var wantLinks []string
		for _, l := range others {
			wantLinks = append(wantLinks, l.Name)
		}
		slices.Sort(wantLinks)
		if got := net.linkNames(); !slices.Equal(got, wantLinks) {
			t.Errorf("links after Down = %v, want %v", got, wantLinks)
		}
		if got, _ := net.Routes(0); !slices.Equal(got, otherRoutes) {
			t.Errorf("routes after Down = %v, want %v", got, otherRoutes)
		}
		reverted := slices.ContainsFunc(res.since(0), func(c resolverCall) bool {
			return c.method == "RevertLink" && c.ifindex == hostIndex
		})
		if !reverted {
			t.Errorf("no RevertLink(%d) in %+v", hostIndex, res.since(0))
		}
		if got := nft.names(); !slices.Equal(got, wantTables) {
			t.Errorf("nftables tables after Down = %v, want %v", got, wantTables)
		}
		if len(nft.added) != 0 {
			t.Errorf("Down added to nftables: %v", nft.added)
		}

		if err := h.Down(ctx); err != nil {
			t.Errorf("second Down: %v", err)
		}
		if got := net.linkNames(); !slices.Equal(got, wantLinks) {
			t.Errorf("links after second Down = %v, want %v", got, wantLinks)
		}
		if got := nft.names(); !slices.Equal(got, wantTables) {
			t.Errorf("nftables tables after second Down = %v, want %v", got, wantTables)
		}
	})
}
