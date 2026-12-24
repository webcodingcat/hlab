//go:build linux

package qemu

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/nftables"
	"github.com/vishvananda/netlink"
	"github.com/webcodingcat/hlab/internal/platform"
)

// EnsureSwitch creates the VLAN-aware bridge <Tag> (default PVID 1) and the
// veth pair <Tag>-host / <Tag>-hp, whose <Tag>-hp end is an isolated port.
// Existing parts are kept.
func (p *Platform) EnsureSwitch(ctx context.Context, spec platform.SwitchSpec) error {
	tag := p.opts.Tag
	if _, err := netlink.LinkByName(tag); err != nil {
		on, pvid := true, uint16(1)
		br := &netlink.Bridge{LinkAttrs: netlink.LinkAttrs{Name: tag}, VlanFiltering: &on, VlanDefaultPVID: &pvid}
		if err := netlink.LinkAdd(br); err != nil {
			return fmt.Errorf("create bridge %s: %w", tag, err)
		}
	}
	br, err := netlink.LinkByName(tag)
	if err != nil {
		return err
	}
	// A kernel without VLAN filtering ignores the attribute: read it back.
	if b, ok := br.(*netlink.Bridge); !ok || b.VlanFiltering == nil || !*b.VlanFiltering {
		_ = netlink.LinkDel(br)
		return fmt.Errorf("bridge %s has no VLAN filtering (kernel option CONFIG_BRIDGE_VLAN_FILTERING)", tag)
	}
	if err := netlink.LinkSetUp(br); err != nil {
		return err
	}
	host, hp := tag+"-host", tag+"-hp"
	if _, err := netlink.LinkByName(host); err != nil {
		veth := &netlink.Veth{LinkAttrs: netlink.LinkAttrs{Name: host}, PeerName: hp}
		if err := netlink.LinkAdd(veth); err != nil {
			return fmt.Errorf("create %s: %w", host, err)
		}
	}
	if err := setupPort(hp, br, platform.Segment{PublicPVLAN: true}); err != nil {
		return fmt.Errorf("set up %s: %w", hp, err)
	}
	h, err := netlink.LinkByName(host)
	if err != nil {
		return err
	}
	return netlink.LinkSetUp(h)
}

// DeleteSwitch removes the bridge, the veth pair, the TAPs <name>-t* and the
// table bridge <name>; missing parts are no error.
func (p *Platform) DeleteSwitch(ctx context.Context, name string) error {
	links, err := netlink.LinkList()
	if err != nil {
		return err
	}
	for _, l := range links {
		n := l.Attrs().Name
		if n == name+"-host" || (strings.HasPrefix(n, name+"-t") && l.Type() == "tuntap") {
			if err := deleteLink(n); err != nil {
				return err
			}
		}
	}
	// Deleting one veth end deletes the peer.
	if err := deleteLink(name); err != nil {
		return err
	}
	c, err := nftables.New()
	if err != nil {
		return err
	}
	return DeleteBridgeTable(c, name)
}
