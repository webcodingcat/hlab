//go:build linux

package linux

import (
	"bufio"
	"bytes"
	"context"
	"net/netip"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Resolver is org.freedesktop.resolve1; tests pass a fake.
type Resolver interface {
	SetLinkDNS(ctx context.Context, ifindex int32, servers []netip.Addr) error
	SetLinkDomains(ctx context.Context, ifindex int32, routingOnly []string) error
	SetLinkDefaultRoute(ctx context.Context, ifindex int32, on bool) error
	RevertLink(ctx context.Context, ifindex int32) error
	// Restarts sends after org.freedesktop.resolve1 got a new owner.
	Restarts(ctx context.Context) <-chan struct{}
}

// IsResolvedStub: /etc/resolv.conf is resolved's stub when its symlink target
// is .../stub-resolv.conf or /usr/lib/systemd/resolv.conf, or its only
// nameservers are 127.0.0.53/127.0.0.54.
func IsResolvedStub(resolvConf []byte, linkTarget string) bool {
	if linkTarget != "" {
		return filepath.Base(linkTarget) == "stub-resolv.conf" || linkTarget == "/usr/lib/systemd/resolv.conf"
	}
	servers := nameservers(resolvConf)
	if len(servers) == 0 {
		return false
	}
	for _, s := range servers {
		if s != netip.MustParseAddr("127.0.0.53") && s != netip.MustParseAddr("127.0.0.54") {
			return false
		}
	}
	return true
}

// nameservers returns the nameserver lines of a resolv.conf.
func nameservers(conf []byte) []netip.Addr {
	var out []netip.Addr
	sc := bufio.NewScanner(bytes.NewReader(conf))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 2 && f[0] == "nameserver" {
			if a, err := netip.ParseAddr(f[1]); err == nil {
				out = append(out, a)
			}
		}
	}
	return out
}

const (
	resolveName = "org.freedesktop.resolve1"
	resolvePath = "/org/freedesktop/resolve1"
	resolveMgr  = "org.freedesktop.resolve1.Manager"
)

type dbusResolver struct{ conn *dbus.Conn }

// newDBusResolver returns the resolver when resolve1 is on the system bus.
func newDBusResolver() (Resolver, bool) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, false
	}
	var has bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, resolveName).Store(&has); err != nil || !has {
		return nil, false
	}
	return dbusResolver{conn}, true
}

func (r dbusResolver) call(ctx context.Context, method string, args ...any) error {
	return r.conn.Object(resolveName, resolvePath).CallWithContext(ctx, resolveMgr+"."+method, 0, args...).Err
}

func (r dbusResolver) SetLinkDNS(ctx context.Context, ifindex int32, servers []netip.Addr) error {
	type addr struct {
		Family  int32
		Address []byte
	}
	var as []addr
	for _, s := range servers {
		fam := int32(2) // AF_INET
		if s.Is6() {
			fam = 10
		}
		as = append(as, addr{fam, s.AsSlice()})
	}
	return r.call(ctx, "SetLinkDNS", ifindex, as)
}

func (r dbusResolver) SetLinkDomains(ctx context.Context, ifindex int32, routingOnly []string) error {
	type dom struct {
		Domain      string
		RoutingOnly bool
	}
	ds := make([]dom, 0, len(routingOnly))
	for _, d := range routingOnly {
		ds = append(ds, dom{d, true})
	}
	return r.call(ctx, "SetLinkDomains", ifindex, ds)
}

func (r dbusResolver) SetLinkDefaultRoute(ctx context.Context, ifindex int32, on bool) error {
	return r.call(ctx, "SetLinkDefaultRoute", ifindex, on)
}

func (r dbusResolver) RevertLink(ctx context.Context, ifindex int32) error {
	return r.call(ctx, "RevertLink", ifindex)
}

func (r dbusResolver) Restarts(ctx context.Context) <-chan struct{} {
	out := make(chan struct{}, 1)
	conn, err := dbus.SystemBus()
	if err != nil {
		return out
	}
	if err := conn.AddMatchSignalContext(ctx,
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchOption("arg0", resolveName)); err != nil {
		return out
	}
	sigs := make(chan *dbus.Signal, 16)
	conn.Signal(sigs)
	go func() {
		defer conn.RemoveSignal(sigs)
		for {
			select {
			case <-ctx.Done():
				return
			case s := <-sigs:
				if s == nil || s.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(s.Body) < 3 {
					continue
				}
				if owner, _ := s.Body[2].(string); owner != "" {
					select {
					case out <- struct{}{}:
					default:
					}
				}
			}
		}
	}()
	return out
}
