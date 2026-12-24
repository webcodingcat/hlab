//go:build linux

package linux

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"

	"github.com/vishvananda/netlink"
)

// Link is a network interface of the host.
type Link struct {
	Name  string
	Index int
}

// Route is an IPv4 route; Link is the interface's name.
type Route struct {
	Dst      netip.Prefix
	Via      netip.Addr
	Link     string
	Protocol int
}

// ErrLinkGone is what DeleteLink answers for a link that no longer exists,
// for example the other end of a veth pair deleted before.
var ErrLinkGone = errors.New("link gone")

// NetOps is the part of netlink used here; tests pass a fake.
type NetOps interface {
	Links() ([]Link, error)
	DeleteLink(name string) error
	SetAddr(link string, p netip.Prefix) error
	// Routes returns the routes of protocol.
	Routes(protocol int) ([]Route, error)
	AddRoute(r Route) error
	// DeleteRoute deletes the route with r's destination and protocol on r.Link.
	DeleteRoute(r Route) error
}

type netlinkOps struct{}

func (netlinkOps) Links() ([]Link, error) {
	ls, err := netlink.LinkList()
	if err != nil {
		return nil, err
	}
	out := make([]Link, 0, len(ls))
	for _, l := range ls {
		out = append(out, Link{Name: l.Attrs().Name, Index: l.Attrs().Index})
	}
	return out, nil
}

func (netlinkOps) DeleteLink(name string) error {
	l, err := netlink.LinkByName(name)
	if err != nil {
		var nf netlink.LinkNotFoundError
		if errors.As(err, &nf) {
			return fmt.Errorf("delete link %s: %w", name, ErrLinkGone)
		}
		return err
	}
	if err := netlink.LinkDel(l); err != nil {
		if errors.Is(err, syscall.ENODEV) {
			return fmt.Errorf("delete link %s: %w", name, ErrLinkGone)
		}
		return err
	}
	return nil
}

func (netlinkOps) SetAddr(link string, p netip.Prefix) error {
	l, err := netlink.LinkByName(link)
	if err != nil {
		return err
	}
	a, err := netlink.ParseAddr(p.String())
	if err != nil {
		return err
	}
	if err := netlink.AddrReplace(l, a); err != nil {
		return err
	}
	return netlink.LinkSetUp(l)
}

func (netlinkOps) Routes(protocol int) ([]Route, error) {
	names := map[int]string{}
	ls, err := netlink.LinkList()
	if err != nil {
		return nil, err
	}
	for _, l := range ls {
		names[l.Attrs().Index] = l.Attrs().Name
	}
	var rs []netlink.Route
	for range 3 { // a dump can be interrupted
		rs, err = netlink.RouteListFiltered(netlink.FAMILY_V4,
			&netlink.Route{Protocol: netlink.RouteProtocol(protocol), Table: 0},
			netlink.RT_FILTER_PROTOCOL|netlink.RT_FILTER_TABLE)
		if !errors.Is(err, netlink.ErrDumpInterrupted) {
			break
		}
	}
	if err != nil && !errors.Is(err, netlink.ErrDumpInterrupted) {
		return nil, err
	}
	var out []Route
	for _, r := range rs {
		dst := netip.PrefixFrom(netip.IPv4Unspecified(), 0)
		if r.Dst != nil {
			p, err := netip.ParsePrefix(r.Dst.String())
			if err != nil {
				continue
			}
			dst = p
		}
		var via netip.Addr
		if a, ok := netip.AddrFromSlice(r.Gw); ok {
			via = a.Unmap()
		}
		out = append(out, Route{Dst: dst, Via: via, Link: names[r.LinkIndex], Protocol: int(r.Protocol)})
	}
	return out, nil
}

func (netlinkOps) AddRoute(r Route) error {
	l, err := netlink.LinkByName(r.Link)
	if err != nil {
		return err
	}
	nr := &netlink.Route{Dst: ipNet(r.Dst), LinkIndex: l.Attrs().Index, Protocol: netlink.RouteProtocol(r.Protocol)}
	if r.Via.IsValid() {
		nr.Gw = net.IP(r.Via.AsSlice())
	}
	return netlink.RouteReplace(nr)
}

func (netlinkOps) DeleteRoute(r Route) error {
	l, err := netlink.LinkByName(r.Link)
	if err != nil {
		return err
	}
	err = netlink.RouteDel(&netlink.Route{Dst: ipNet(r.Dst), LinkIndex: l.Attrs().Index, Protocol: netlink.RouteProtocol(r.Protocol)})
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("delete route %s: %w", r.Dst, err)
	}
	return nil
}

func ipNet(p netip.Prefix) *net.IPNet {
	return &net.IPNet{IP: net.IP(p.Masked().Addr().AsSlice()), Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen())}
}
