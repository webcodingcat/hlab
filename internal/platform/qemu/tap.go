//go:build linux

package qemu

import (
	"errors"
	"fmt"

	"github.com/vishvananda/netlink"
	"github.com/webcodingcat/hlab/internal/platform"
)

// createTAP creates a persistent TAP, enslaves it to the bridge <tag> and
// sets its port for seg. A non-empty name is used as it is; otherwise it is
// the lowest <tag>-t<n> that no link carries and no VM records (taken).
func createTAP(tag, name string, seg platform.Segment, taken map[string]bool) (string, error) {
	br, err := netlink.LinkByName(tag)
	if err != nil {
		return "", fmt.Errorf("bridge %s: %w", tag, err)
	}
	links, err := netlink.LinkList()
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	for _, l := range links {
		used[l.Attrs().Name] = true
	}
	for n := 0; name == ""; n++ {
		if c := fmt.Sprintf("%s-t%d", tag, n); !used[c] && !taken[c] {
			name = c
		}
	}
	tap := &netlink.Tuntap{
		LinkAttrs: netlink.LinkAttrs{Name: name},
		Mode:      netlink.TUNTAP_MODE_TAP,
		Flags:     netlink.TUNTAP_VNET_HDR | netlink.TUNTAP_NO_PI,
	}
	if err := netlink.LinkAdd(tap); err != nil {
		return "", fmt.Errorf("create TAP %s: %w", name, err)
	}
	if err := setupPort(name, br, seg); err != nil {
		_ = deleteLink(name)
		return "", fmt.Errorf("set up TAP %s: %w", name, err)
	}
	return name, nil
}

// setupPort enslaves the link to br and sets the port for seg.
func setupPort(name string, br netlink.Link, seg platform.Segment) error {
	l, err := netlink.LinkByName(name)
	if err != nil {
		return err
	}
	if err := netlink.LinkSetMaster(l, br); err != nil {
		return err
	}
	// Isolation holds per port across VLANs: every port but the appliance's
	// is isolated.
	isolated := !seg.Trunk && (!seg.PublicPVLAN || !seg.Promiscuous)
	if err := netlink.LinkSetIsolated(l, isolated); err != nil {
		return err
	}
	switch {
	case seg.Trunk:
		if err := netlink.BridgeVlanDel(l, 1, false, false, false, true); err != nil {
			return err
		}
		if err := netlink.BridgeVlanAddRange(l, 2, 4092, false, false, false, true); err != nil {
			return err
		}
	case seg.VLAN >= 2:
		if err := netlink.BridgeVlanDel(l, 1, true, true, false, true); err != nil {
			return err
		}
		if err := netlink.BridgeVlanAdd(l, uint16(seg.VLAN), true, true, false, true); err != nil {
			return err
		}
	}
	return netlink.LinkSetUp(l)
}

// deleteLink deletes a link; a missing one is no error.
func deleteLink(name string) error {
	l, err := netlink.LinkByName(name)
	var nf netlink.LinkNotFoundError
	if errors.As(err, &nf) {
		return nil
	}
	if err != nil {
		return err
	}
	return netlink.LinkDel(l)
}
