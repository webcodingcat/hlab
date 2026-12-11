//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/godbus/dbus/v5"
	"github.com/vishvananda/netlink"

	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	syslinux "github.com/webcodingcat/hlab/internal/sysint/linux"
)

const (
	resolveName  = "org.freedesktop.resolve1"
	resolvePath  = dbus.ObjectPath("/org/freedesktop/resolve1")
	resolveIface = "org.freedesktop.resolve1.Manager"
)

// errNoResolved is the error of a host without a running systemd-resolved.
var errNoResolved = errors.New("name resolution without systemd-resolved follows in a later version")

func resolveObject() (*dbus.Conn, dbus.BusObject, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, nil, fmt.Errorf("connect to the system bus: %w", err)
	}
	return conn, conn.Object(resolveName, resolvePath), nil
}

// readResolvedDNS reads Manager.DNSEx (a(iiayqs)): every configured server.
func readResolvedDNS(context.Context) ([]DNSServer, error) {
	conn, obj, err := resolveObject()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	v, err := obj.GetProperty(resolveIface + ".DNSEx")
	if err != nil {
		return nil, fmt.Errorf("read the name servers of systemd-resolved: %w", err)
	}
	var raw []struct {
		IfIndex int32
		Family  int32
		Addr    []byte
		Port    uint16
		Name    string
	}
	if err := v.Store(&raw); err != nil {
		return nil, fmt.Errorf("read the name servers of systemd-resolved: %w", err)
	}
	var out []DNSServer
	for _, r := range raw {
		if a, ok := netip.AddrFromSlice(r.Addr); ok {
			out = append(out, DNSServer{IfIndex: int(r.IfIndex), Addr: a.Unmap(), Port: r.Port})
		}
	}
	return out, nil
}

// upstreams returns the addresses of servers usable as upstream of the
// appliance: not on the hlab link, not loopback, link-local or unspecified,
// and (with port53Only) on port 53.
func upstreams(servers []DNSServer, hlabLink int, port53Only bool) []netip.Addr {
	var out []netip.Addr
	for _, s := range servers {
		a := s.Addr
		if (hlabLink != 0 && s.IfIndex == hlabLink) || !a.IsValid() || a.IsLoopback() ||
			a.IsLinkLocalUnicast() || a.IsUnspecified() {
			continue
		}
		if port53Only && s.Port != 0 && s.Port != 53 {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (h *HostNet) linkIndex() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.link
}

// DNSServers returns the servers of systemd-resolved without those of the
// hlab link, loopback, link-local and non-53 ports.
func (h *HostNet) DNSServers(ctx context.Context) ([]netip.Addr, error) {
	servers, err := h.o.ResolvedDNS(ctx)
	if err != nil {
		return nil, err
	}
	return upstreams(servers, h.linkIndex(), true), nil
}

// SetupLink points the resolved link at the appliance for the base zones
// and zones, routing only, and remembers it for SetZones.
func (h *HostNet) SetupLink(ifindex int, appliance netip.Addr, base, zones []string) error {
	conn, obj, err := resolveObject()
	if err != nil {
		return errNoResolved
	}
	defer func() { _ = conn.Close() }()
	if _, err := obj.GetProperty(resolveIface + ".DNSEx"); err != nil {
		return errNoResolved
	}
	h.mu.Lock()
	h.link, h.appl, h.domains, h.zones = ifindex, appliance, base, zones
	h.mu.Unlock()
	return applyLink(obj, ifindex, appliance, base, zones)
}

func applyLink(obj dbus.BusObject, ifindex int, appliance netip.Addr, base, zones []string) error {
	family := int32(2)
	if appliance.Is6() {
		family = 10
	}
	type addr struct {
		Family int32
		Addr   []byte
	}
	type domain struct {
		Name    string
		Routing bool
	}
	var domains []domain
	for _, d := range append(append([]string{}, base...), zones...) {
		domains = append(domains, domain{d, true})
	}
	idx := int32(ifindex)
	calls := []struct {
		method string
		args   []any
	}{
		{"SetLinkDNS", []any{idx, []addr{{family, appliance.AsSlice()}}}},
		{"SetLinkDomains", []any{idx, domains}},
		{"SetLinkDefaultRoute", []any{idx, false}},
		{"SetLinkLLMNR", []any{idx, "no"}},
		{"SetLinkMulticastDNS", []any{idx, "no"}},
	}
	for _, c := range calls {
		if err := obj.Call(resolveIface+"."+c.method, 0, c.args...).Err; err != nil {
			return fmt.Errorf("systemd-resolved %s: %w", c.method, err)
		}
	}
	return nil
}

// RevertLink gives the link back to resolved's defaults and forgets it.
func (h *HostNet) RevertLink() error {
	h.mu.Lock()
	idx := h.link
	h.link, h.zones = 0, nil
	h.mu.Unlock()
	if idx == 0 {
		return nil
	}
	conn, obj, err := resolveObject()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if err := obj.Call(resolveIface+".RevertLink", 0, int32(idx)).Err; err != nil {
		return fmt.Errorf("systemd-resolved RevertLink: %w", err)
	}
	return nil
}

// SetZones re-sends the domains of the link when it is up.
func (h *HostNet) SetZones(_ context.Context, zones []string) error {
	h.mu.Lock()
	idx, appl, base := h.link, h.appl, h.domains
	h.zones = append([]string(nil), zones...)
	h.mu.Unlock()
	if idx == 0 {
		return nil
	}
	conn, obj, err := resolveObject()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	return applyLink(obj, idx, appl, base, zones)
}

// otherProfileRunning reads the state of the other profile's unit; a unit
// that is not installed is not running.
func otherProfileRunning(ctx context.Context) (bool, error) {
	st, err := syslinux.NewServiceControl(profile.Other().ServiceName+".service", "").State(ctx)
	if errors.Is(err, syslinux.ErrNotInstalled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return st != sysint.StateStopped, nil
}

// hostPrefixes lists every address and every non-default route with the
// name of its interface.
func hostPrefixes(context.Context) ([]NamedPrefix, error) {
	links, err := netlink.LinkList()
	if err != nil {
		return nil, err
	}
	names := map[int]string{}
	var out []NamedPrefix
	for _, l := range links {
		a := l.Attrs()
		names[a.Index] = a.Name
		addrs, err := netlink.AddrList(l, netlink.FAMILY_V4)
		if err != nil {
			return nil, err
		}
		for _, ad := range addrs {
			if ad.IPNet == nil {
				continue
			}
			if p, ok := netip.AddrFromSlice(ad.IP); ok {
				ones, _ := ad.Mask.Size()
				out = append(out, NamedPrefix{Interface: a.Name, Prefix: netip.PrefixFrom(p.Unmap(), ones)})
			}
		}
	}
	routes, err := netlink.RouteList(nil, netlink.FAMILY_V4)
	if err != nil {
		return nil, err
	}
	for _, r := range routes {
		if r.Dst == nil {
			continue
		}
		if p, ok := netip.AddrFromSlice(r.Dst.IP); ok {
			ones, _ := r.Dst.Mask.Size()
			out = append(out, NamedPrefix{Interface: names[r.LinkIndex], Route: true, Prefix: netip.PrefixFrom(p.Unmap(), ones)})
		}
	}
	return out, nil
}
