//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/vishvananda/netlink"

	"github.com/webcodingcat/hlab/internal/hostnet"
)

var _ hostnet.HostNet = (*HostNet)(nil)

// deleteVeth removes the veth pair of tag (deleting one end removes the
// other); a missing one is not an error.
func deleteVeth(tag string) error {
	l, err := netlink.LinkByName(tag + "-host")
	var nf netlink.LinkNotFoundError
	if errors.As(err, &nf) {
		return nil
	}
	if err != nil {
		return err
	}
	return netlink.LinkDel(l)
}

// Up creates the veth pair <tag>-host (isolated port of the bridge) and
// <tag>0 with the host address, the route of the public range via the
// appliance, the firewall entries and the resolved link.
func (h *HostNet) Up(ctx context.Context, cfg hostnet.Config) error {
	tag := cfg.SwitchName
	if err := cleanup(ctx, h, tag, h.RevertLink); err != nil {
		return err
	}
	h.mu.Lock()
	h.tag = tag
	h.mu.Unlock()
	br, err := netlink.LinkByName(tag)
	if err != nil {
		return fmt.Errorf("bridge %s: %w", tag, err)
	}
	v := &netlink.Veth{LinkAttrs: netlink.NewLinkAttrs(), PeerName: tag + "0"}
	v.Name = tag + "-host"
	v.MasterIndex = br.Attrs().Index
	if err := netlink.LinkAdd(v); err != nil {
		return fmt.Errorf("create veth %s: %w", v.Name, err)
	}
	if err := h.configure(ctx, cfg, v); err != nil {
		_ = h.Down(ctx)
		return err
	}
	return nil
}

func (h *HostNet) configure(ctx context.Context, cfg hostnet.Config, v *netlink.Veth) error {
	tag := cfg.SwitchName
	port, err := netlink.LinkByName(v.Name)
	if err != nil {
		return err
	}
	if err := netlink.LinkSetIsolated(port, true); err != nil {
		return fmt.Errorf("isolate %s: %w", v.Name, err)
	}
	peer, err := netlink.LinkByName(v.PeerName)
	if err != nil {
		return err
	}
	for _, l := range []netlink.Link{port, peer} {
		if err := netlink.LinkSetUp(l); err != nil {
			return fmt.Errorf("bring %s up: %w", l.Attrs().Name, err)
		}
	}
	addr, err := netlink.ParseAddr(cfg.HostAddr.String())
	if err != nil {
		return err
	}
	if err := netlink.AddrReplace(peer, addr); err != nil {
		return fmt.Errorf("address of %s: %w", v.PeerName, err)
	}
	dst := &net.IPNet{IP: net.IP(cfg.PublicRange.Masked().Addr().AsSlice()), Mask: net.CIDRMask(cfg.PublicRange.Bits(), cfg.PublicRange.Addr().BitLen())}
	err = netlink.RouteReplace(&netlink.Route{LinkIndex: peer.Attrs().Index, Dst: dst, Gw: net.IP(cfg.ApplianceAddr.AsSlice())})
	if err != nil {
		return fmt.Errorf("route of %s: %w", cfg.PublicRange, err)
	}
	if err := h.addFirewall(ctx, tag, cfg.HostAddr.Addr()); err != nil {
		return err
	}
	return h.SetupLink(peer.Attrs().Index, cfg.ApplianceAddr, cfg.BaseZones, nil)
}

// Down reverts the resolved link, removes the firewall entries and deletes
// the veth pair.
func (h *HostNet) Down(ctx context.Context) error {
	h.mu.Lock()
	tag := h.tag
	h.mu.Unlock()
	return cleanup(ctx, h, tag, h.RevertLink)
}
