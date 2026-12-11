//go:build linux

package qemu

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

const (
	diskDetachWait = 30 * time.Second
	nicDetachWait  = 120 * time.Second
	nicDetachRetry = 5 * time.Second
)

func (pr *proc) exec(ctx context.Context, command string, args, reply any) error {
	return pr.qmp.Load().Execute(ctx, command, args, reply)
}

type obj = map[string]any

// hotAttachDisk adds the block nodes and the scsi-hd of def to the running VM.
func (p *Platform) hotAttachDisk(ctx context.Context, pr *proc, d *VMDef, def DiskDef) error {
	n := fmt.Sprintf("disk%d", def.LUN)
	if err := pr.exec(ctx, "blockdev-add", obj{"driver": "file", "node-name": n + "-f", "filename": def.Path}, nil); err != nil {
		return err
	}
	if err := pr.exec(ctx, "blockdev-add", obj{"driver": "qcow2", "node-name": n, "file": n + "-f"}, nil); err != nil {
		_ = pr.exec(ctx, "blockdev-del", obj{"node-name": n + "-f"}, nil)
		return err
	}
	target, unit := scsiAddr(def.LUN)
	dev := obj{"driver": "scsi-hd", "bus": "scsi0.0", "scsi-id": target, "lun": unit, "drive": n, "id": n}
	if w := wwn(def.Page83); w != 0 {
		dev["wwn"] = w
	}
	for i, b := range d.BootOrder {
		if b.Kind == "disk" && b.Slot == def.LUN {
			dev["bootindex"] = i
		}
	}
	if err := pr.exec(ctx, "device_add", dev, nil); err != nil {
		_ = pr.exec(ctx, "blockdev-del", obj{"node-name": n}, nil)
		_ = pr.exec(ctx, "blockdev-del", obj{"node-name": n + "-f"}, nil)
		return err
	}
	return nil
}

// hotDetachDisk removes the device of the disk, waits for the guest to let
// go of it, then deletes the block nodes.
func (p *Platform) hotDetachDisk(ctx context.Context, pr *proc, lun int) error {
	n := fmt.Sprintf("disk%d", lun)
	ev, cancel := pr.subscribe("DEVICE_DELETED", n)
	defer cancel()
	if err := pr.exec(ctx, "device_del", obj{"id": n}, nil); err != nil {
		return err
	}
	select {
	case <-ev:
	case <-time.After(diskDetachWait):
		return fmt.Errorf("the guest did not release %s in %s", n, diskDetachWait)
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-pr.done:
		return nil
	default:
	}
	if err := pr.exec(ctx, "blockdev-del", obj{"node-name": n}, nil); err != nil {
		return err
	}
	return pr.exec(ctx, "blockdev-del", obj{"node-name": n + "-f"}, nil)
}

// hotAttachNIC adds a tap and the virtio-net device on root port <port>.
func (p *Platform) hotAttachNIC(ctx context.Context, pr *proc, mac string, seg platform.Segment, port int) error {
	tap, err := p.allocTap()
	if err != nil {
		return err
	}
	if err := addTap(p.o.Bridge, tap, seg); err != nil {
		return err
	}
	id := strconv.Itoa(port)
	undo := func() {
		_ = pr.exec(ctx, "netdev_del", obj{"id": "n" + id}, nil)
		_ = deleteTap(tap)
	}
	if err := pr.exec(ctx, "netdev_add", obj{"type": "tap", "id": "n" + id, "ifname": tap, "script": "no", "downscript": "no"}, nil); err != nil {
		_ = deleteTap(tap)
		return err
	}
	dev := obj{"driver": "virtio-net-pci", "netdev": "n" + id, "bus": "rp" + id, "id": "nic" + id, "mac": mac}
	if err := pr.exec(ctx, "device_add", dev, nil); err != nil {
		undo()
		return err
	}
	pr.setTap(mac, tap)
	return nil
}

// hotDetachNIC resends device_del every 5 s until the guest has let go of
// the adapter (E66: a request during firmware or early boot is lost), then
// deletes the netdev and the tap.
func (p *Platform) hotDetachNIC(ctx context.Context, pr *proc, mac string, port int) error {
	id := "nic" + strconv.Itoa(port)
	ev, cancel := pr.subscribe("DEVICE_DELETED", id)
	defer cancel()
	deadline := time.After(nicDetachWait)
	released := func() error {
		select {
		case <-pr.done: // reap deletes the tap
			return nil
		default:
		}
		_ = pr.exec(ctx, "netdev_del", obj{"id": "n" + strconv.Itoa(port)}, nil)
		if t := pr.takeTap(mac); t != "" {
			_ = deleteTap(t)
		}
		return nil
	}
	for {
		// An error reply is like a lost request: the next try follows, except
		// DeviceNotFound, which means the adapter is already gone.
		var qe *QMPError
		if err := pr.exec(ctx, "device_del", obj{"id": id}, nil); errors.As(err, &qe) && qe.Class == "DeviceNotFound" {
			return released()
		}
		select {
		case <-ev:
			return released()
		case <-time.After(nicDetachRetry):
		case <-deadline:
			return fmt.Errorf("the guest did not release %s in %s", id, nicDetachWait)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// hotSetDVD changes the medium of the scsi-cd of slot.
func (p *Platform) hotSetDVD(ctx context.Context, pr *proc, slot int, iso string) error {
	id := fmt.Sprintf("cd%d", slot)
	// A guest may have locked the tray; eject force also when a medium is inserted.
	if err := pr.exec(ctx, "eject", obj{"id": id, "force": true}, nil); err != nil || iso == "" {
		return err
	}
	return pr.exec(ctx, "blockdev-change-medium",
		obj{"id": id, "filename": iso, "format": "raw", "read-only-mode": "read-only"}, nil)
}

// hotSetBootOrder sets the boot indexes of the running devices. Devices
// whose index moves are set to -1 first, so no index is used twice.
func (p *Platform) hotSetBootOrder(ctx context.Context, pr *proc, d *VMDef, order []platform.BootDevice) error {
	present := map[string]bool{}
	for _, x := range d.Disks {
		present[fmt.Sprintf("disk%d", x.LUN)] = true
	}
	present["cd0"], present["cd1"] = true, true
	index := func(list []platform.BootDevice) map[string]int {
		m := map[string]int{}
		for i, b := range list {
			id := fmt.Sprintf("disk%d", b.Slot)
			if b.Kind == "dvd" {
				id = fmt.Sprintf("cd%d", b.Slot)
			}
			if present[id] {
				m[id] = i
			}
		}
		return m
	}
	oldIdx, newIdx := index(d.BootOrder), index(order)
	set := func(id string, v int) error {
		return pr.exec(ctx, "qom-set", obj{"path": "/machine/peripheral/" + id, "property": "bootindex", "value": v}, nil)
	}
	for id, o := range oldIdx {
		if n, ok := newIdx[id]; !ok || n != o {
			if err := set(id, -1); err != nil {
				return err
			}
		}
	}
	for id, n := range newIdx {
		if o, ok := oldIdx[id]; !ok || o != n {
			if err := set(id, n); err != nil {
				return err
			}
		}
	}
	return nil
}
