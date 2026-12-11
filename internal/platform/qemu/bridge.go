//go:build linux

package qemu

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"

	"github.com/webcodingcat/hlab/internal/platform"
)

const (
	vlanFirst = 2
	vlanLast  = 4092
)

// ensureBridge creates the bridge with VLAN filtering, default PVID 1 and
// no address, and brings it up. An existing bridge is reused.
func ensureBridge(name string) error {
	l, err := netlink.LinkByName(name)
	if err == nil {
		if _, ok := l.(*netlink.Bridge); !ok {
			return fmt.Errorf("%s exists and is not a bridge", name)
		}
		return netlink.LinkSetUp(l)
	}
	var nf netlink.LinkNotFoundError
	if !errors.As(err, &nf) {
		return err
	}
	on, pvid := true, uint16(1)
	br := &netlink.Bridge{LinkAttrs: netlink.NewLinkAttrs(), VlanFiltering: &on, VlanDefaultPVID: &pvid}
	br.Name = name
	if err := netlink.LinkAdd(br); err != nil && !errors.Is(err, unix.EEXIST) {
		return fmt.Errorf("create bridge %s: %w", name, err)
	}
	l, err = netlink.LinkByName(name)
	if err != nil {
		return err
	}
	return netlink.LinkSetUp(l)
}

// deleteBridge removes the bridge; a missing one is not an error.
func deleteBridge(name string) error { return deleteLink(name) }

// deleteTap removes a tap device; a missing one is not an error.
func deleteTap(name string) error { return deleteLink(name) }

func deleteLink(name string) error {
	l, err := netlink.LinkByName(name)
	if err != nil {
		var nf netlink.LinkNotFoundError
		if errors.As(err, &nf) {
			return nil
		}
		return err
	}
	if err := netlink.LinkDel(l); err != nil && !errors.Is(err, unix.ENODEV) {
		return err
	}
	return nil
}

// addTap creates a persistent tap named name (single queue, NO_PI and
// VNET_HDR, for a QEMU netdev with script=no), makes it a port of bridge
// and sets its VLANs from seg:
//   - public: VLAN 1 untagged PVID (the bridge default); isolated unless
//     promiscuous (the appliance's public port);
//   - trunk: VLAN 1 removed, VLANs 2..4092 tagged;
//   - private: VLAN seg.VLAN untagged PVID, VLAN 1 removed.
func addTap(bridge, name string, seg platform.Segment) error {
	br, err := netlink.LinkByName(bridge)
	if err != nil {
		return fmt.Errorf("bridge %s: %w", bridge, err)
	}
	t := &netlink.Tuntap{
		LinkAttrs: netlink.NewLinkAttrs(),
		Mode:      netlink.TUNTAP_MODE_TAP,
		Flags:     netlink.TUNTAP_NO_PI | netlink.TUNTAP_VNET_HDR,
	}
	t.Name = name
	if err := netlink.LinkAdd(t); err != nil {
		return fmt.Errorf("create tap %s: %w", name, err)
	}
	if err := configureTap(br, t, seg); err != nil {
		_ = netlink.LinkDel(t)
		return fmt.Errorf("tap %s: %w", name, err)
	}
	return nil
}

func configureTap(br netlink.Link, t *netlink.Tuntap, seg platform.Segment) error {
	if err := netlink.LinkSetMaster(t, br); err != nil {
		return err
	}
	switch {
	case seg.Trunk:
		if err := netlink.BridgeVlanDel(t, 1, true, true, false, true); err != nil {
			return err
		}
		if err := netlink.BridgeVlanAddRange(t, vlanFirst, vlanLast, false, false, false, true); err != nil {
			return err
		}
	case seg.PublicPVLAN:
		// VLAN 1 untagged PVID comes from the bridge default.
	default:
		if err := netlink.BridgeVlanDel(t, 1, true, true, false, true); err != nil {
			return err
		}
		if err := netlink.BridgeVlanAdd(t, uint16(seg.VLAN), true, true, false, true); err != nil {
			return err
		}
	}
	if seg.PublicPVLAN && !seg.Promiscuous {
		if err := netlink.LinkSetIsolated(t, true); err != nil {
			return err
		}
	}
	return netlink.LinkSetUp(t)
}

// deleteLinks removes every link named <bridge>-t<N>.
func deleteLinks(bridge string) error {
	re := regexp.MustCompile(`^` + regexp.QuoteMeta(bridge) + `-t[0-9]+$`)
	links, err := netlink.LinkList()
	if err != nil {
		return err
	}
	var first error
	for _, l := range links {
		if re.MatchString(l.Attrs().Name) {
			if err := netlink.LinkDel(l); err != nil && !errors.Is(err, unix.ENODEV) && first == nil {
				first = err
			}
		}
	}
	return first
}
