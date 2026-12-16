//go:build linux

package qemu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/nftables"
	"github.com/webcodingcat/hlab/internal/disks"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu/qmp"
)

// nicPorts are the root ports guest NICs use (rp7 is the user-network NIC).
var nicPorts = []string{"rp2", "rp3", "rp4", "rp5", "rp6"}

func nicID(mac net.HardwareAddr) string { return "n" + strings.ReplaceAll(mac.String(), ":", "") }

// applyTable rewrites the table bridge <tag> from the NICs of every VM that
// has a TAP.
func (p *Platform) applyTable() error {
	p.tableMu.Lock()
	defer p.tableMu.Unlock()
	vms, err := p.VMs(context.Background(), "")
	if err != nil {
		return err
	}
	var guests []PortMAC
	for _, v := range vms {
		d, err := ReadVMDef(p.vmDir(v))
		if err != nil {
			continue
		}
		for _, n := range d.NICs {
			mac, err := net.ParseMAC(n.MAC)
			if err != nil || n.TAP == "" {
				continue
			}
			guests = append(guests, PortMAC{Port: n.TAP, MAC: mac})
		}
	}
	c, err := nftables.New()
	if err != nil {
		return err
	}
	return ApplyBridgeTable(c, p.opts.Tag, guests)
}

// AttachNIC adds a NIC to vm.json; on a running VM it also creates the TAP
// and plugs the NIC in. A NIC with the MAC already present is kept.
func (p *Platform) AttachNIC(ctx context.Context, vm string, nic platform.NICSpec) error {
	d, err := p.readDef("AttachNIC", vm)
	if err != nil {
		return err
	}
	mac := strings.ToLower(nic.MAC.String())
	used := map[string]bool{}
	for _, n := range d.NICs {
		if n.MAC == mac {
			return nil
		}
		used[n.Port] = true
	}
	port := ""
	for _, c := range nicPorts {
		if !used[c] {
			port = c
			break
		}
	}
	if port == "" {
		return perr(platform.NoResources, "AttachNIC", errors.New("no free PCIe root port"))
	}
	n := NICDev{ID: nicID(nic.MAC), MAC: mac, Port: port, Segment: nic.Segment}
	r := p.running(vm)
	if r != nil {
		if n.TAP, err = createTAP(p.opts.Tag, "", nic.Segment, p.recordedTAPs()); err != nil {
			return perr(platform.Failed, "AttachNIC", err)
		}
	}
	d.NICs = append(d.NICs, n)
	if err := WriteVMDef(p.vmDir(vm), d); err != nil {
		if r != nil {
			_ = deleteLink(n.TAP)
		}
		return perr(platform.Failed, "AttachNIC", err)
	}
	if r == nil {
		return nil
	}
	fail := func(err error) error {
		d.NICs = d.NICs[:len(d.NICs)-1]
		_ = WriteVMDef(p.vmDir(vm), d)
		_ = deleteLink(n.TAP)
		return perr(platform.Failed, "AttachNIC", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	nd := map[string]any{"type": "tap", "id": n.ID, "ifname": n.TAP, "script": "no", "downscript": "no"}
	if _, err := os.Stat("/dev/vhost-net"); err == nil {
		nd["vhost"] = true
	}
	if err := r.conn.Execute(cctx, "netdev_add", nd, nil); err != nil {
		return fail(err)
	}
	dev := map[string]any{"driver": "virtio-net-pci", "id": "dev-" + n.ID, "netdev": n.ID, "mac": n.MAC, "bus": n.Port}
	if err := r.conn.Execute(cctx, "device_add", dev, nil); err != nil {
		_ = r.conn.Execute(cctx, "netdev_del", map[string]any{"id": n.ID}, nil)
		return fail(err)
	}
	if err := p.applyTable(); err != nil {
		return perr(platform.Failed, "AttachNIC", err)
	}
	return nil
}

// DetachNIC removes the NIC with MAC mac; on a running VM it is unplugged
// first. A missing NIC is no error.
func (p *Platform) DetachNIC(ctx context.Context, vm, mac string) error {
	d, err := p.readDef("DetachNIC", vm)
	if err != nil {
		return err
	}
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return perr(platform.Failed, "DetachNIC", err)
	}
	mac = strings.ToLower(hw.String())
	idx := -1
	for i, n := range d.NICs {
		if n.MAC == mac {
			idx = i
		}
	}
	if idx < 0 {
		return nil
	}
	n := d.NICs[idx]
	hot := false
	if r := p.running(vm); r != nil {
		hot = true
		if err := p.unplug(ctx, r, n); err != nil {
			return perr(platform.Failed, "DetachNIC", err)
		}
	}
	if n.TAP != "" {
		if err := deleteLink(n.TAP); err != nil {
			return perr(platform.Failed, "DetachNIC", err)
		}
	}
	d.NICs = append(d.NICs[:idx], d.NICs[idx+1:]...)
	if err := WriteVMDef(p.vmDir(vm), d); err != nil {
		return perr(platform.Failed, "DetachNIC", err)
	}
	if hot {
		if err := p.applyTable(); err != nil {
			return perr(platform.Failed, "DetachNIC", err)
		}
	}
	return nil
}

// unplug does device_del, waits for the DEVICE_DELETED event naming the
// device (a first one for its backend carries no device) and deletes the netdev.
func (p *Platform) unplug(ctx context.Context, r *vmRun, n NICDev) error {
	id := "dev-" + n.ID
	w := r.conn.Watch("DEVICE_DELETED", func(e qmp.Event) bool {
		var data struct {
			Device string `json:"device"`
		}
		return json.Unmarshal(e.Data, &data) == nil && data.Device == id
	})
	defer w.Cancel()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, "device_del", map[string]any{"id": id}, nil); err != nil {
		return err
	}
	if _, err := w.Wait(cctx); err != nil {
		return fmt.Errorf("waiting for %s to be unplugged: %w", id, err)
	}
	return r.conn.Execute(cctx, "netdev_del", map[string]any{"id": n.ID}, nil)
}

// SetNICDeny does nothing: the bridge isolates guests already.
func (p *Platform) SetNICDeny(ctx context.Context, vm, mac string, deny []net.HardwareAddr) error {
	return nil
}

// AttachDisk adds a disk to vm.json; on a running VM it is plugged in first.
// A disk of a volume (volume-<id>.<ext>) gets the volume identity.
func (p *Platform) AttachDisk(ctx context.Context, vm, path string, lun int) error {
	d, err := p.readDef("AttachDisk", vm)
	if err != nil {
		return err
	}
	for _, k := range d.Disks {
		if k.Path == path {
			return nil
		}
		if k.LUN == lun {
			return perr(platform.Failed, "AttachDisk", fmt.Errorf("LUN %d is in use", lun))
		}
	}
	k := DiskDev{ID: fmt.Sprintf("disk%d", lun), Path: path, LUN: lun}
	if id, ok := disks.VolumeID(path); ok {
		k.Page83 = page83(id)
	}
	if r := p.running(vm); r != nil {
		if err := p.plugDisk(ctx, r, k, d.Boot); err != nil {
			return perr(platform.Failed, "AttachDisk", err)
		}
		if err := p.applyThrottles(ctx, vm, r, []DiskDev{k}); err != nil {
			_ = p.unplugDisk(ctx, r, k)
			return perr(platform.Failed, "AttachDisk", err)
		}
	}
	d.Disks = append(d.Disks, k)
	if err := WriteVMDef(p.vmDir(vm), d); err != nil {
		if r := p.running(vm); r != nil {
			_ = p.unplugDisk(ctx, r, k)
		}
		return perr(platform.Failed, "AttachDisk", err)
	}
	return nil
}

// plugDisk adds the blockdevs and the device of k to a running VM; a failure
// removes what was added.
func (p *Platform) plugDisk(ctx context.Context, r *vmRun, k DiskDev, order []platform.BootDevice) error {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, "blockdev-add", map[string]any{
		"driver": "file", "node-name": "f-" + k.ID, "filename": k.Path, "discard": "unmap"}, nil); err != nil {
		return err
	}
	delNodes := func() {
		_ = r.conn.Execute(cctx, "blockdev-del", map[string]any{"node-name": k.ID}, nil)
		_ = r.conn.Execute(cctx, "blockdev-del", map[string]any{"node-name": "f-" + k.ID}, nil)
	}
	if err := r.conn.Execute(cctx, "blockdev-add", map[string]any{
		"driver": "qcow2", "node-name": k.ID, "file": "f-" + k.ID, "discard": "unmap"}, nil); err != nil {
		delNodes()
		return err
	}
	dev := map[string]any{"id": "dev-" + k.ID, "drive": k.ID}
	if k.LUN == RescueLUN {
		dev["driver"], dev["bus"] = "virtio-blk-pci", "rp8"
	} else {
		dev["driver"], dev["bus"], dev["scsi-id"], dev["lun"] = "scsi-hd", "scsi0.0", 0, k.LUN
		if k.Page83 != [16]byte{} {
			dev["vendor"], dev["product"], dev["device_id"] = "HC", "Volume", strconv.FormatUint(volumeID(k.Page83), 10)
		}
	}
	for i, b := range order {
		if b.Kind == "disk" && b.Slot == k.LUN {
			dev["bootindex"] = i + 1
		}
	}
	if err := r.conn.Execute(cctx, "device_add", dev, nil); err != nil {
		delNodes()
		return err
	}
	return nil
}

// unplugDisk does device_del, waits for DEVICE_DELETED and deletes the blockdevs.
func (p *Platform) unplugDisk(ctx context.Context, r *vmRun, k DiskDev) error {
	id := "dev-" + k.ID
	w := r.conn.Watch("DEVICE_DELETED", func(e qmp.Event) bool {
		var data struct {
			Device string `json:"device"`
		}
		return json.Unmarshal(e.Data, &data) == nil && data.Device == id
	})
	defer w.Cancel()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, "device_del", map[string]any{"id": id}, nil); err != nil {
		return err
	}
	if _, err := w.Wait(cctx); err != nil {
		return fmt.Errorf("waiting for %s to be unplugged: %w", id, err)
	}
	if err := r.conn.Execute(cctx, "blockdev-del", map[string]any{"node-name": k.ID}, nil); err != nil {
		return err
	}
	return r.conn.Execute(cctx, "blockdev-del", map[string]any{"node-name": "f-" + k.ID}, nil)
}

// DetachDisk removes a disk from vm.json, on a running VM after unplugging
// it; a missing disk is no error.
func (p *Platform) DetachDisk(ctx context.Context, vm, path string) error {
	d, err := p.readDef("DetachDisk", vm)
	if err != nil {
		return err
	}
	for i, k := range d.Disks {
		if k.Path == path {
			if r := p.running(vm); r != nil {
				if err := p.unplugDisk(ctx, r, k); err != nil {
					return perr(platform.Failed, "DetachDisk", err)
				}
			}
			d.Disks = append(d.Disks[:i], d.Disks[i+1:]...)
			if err := WriteVMDef(p.vmDir(vm), d); err != nil {
				return perr(platform.Failed, "DetachDisk", err)
			}
			return nil
		}
	}
	return nil
}

// SetDVD sets the DVD of slot 0 or 1 ("" ejects); on a running VM the medium
// is changed in place.
func (p *Platform) SetDVD(ctx context.Context, vm string, slot int, iso string) error {
	if slot != 0 && slot != 1 {
		return perr(platform.Failed, "SetDVD", fmt.Errorf("a DVD in slot %d is %w", slot, errNotSupported))
	}
	d, err := p.readDef("SetDVD", vm)
	if err != nil {
		return err
	}
	old, idx := "", -1
	for i, v := range d.DVDs {
		if v.Slot == slot {
			old, idx = v.Path, i
		}
	}
	added := idx < 0 && slot == 0 // slot 1 is on the command line from the start
	if idx < 0 {
		d.DVDs = append(d.DVDs, DVDDev{ID: fmt.Sprintf("dvd%d", slot), Slot: slot})
		idx = len(d.DVDs) - 1
	}
	if r := p.running(vm); r != nil {
		if err := p.changeMedium(ctx, r, d.DVDs[idx], old, iso, added); err != nil {
			return perr(platform.Failed, "SetDVD", err)
		}
	}
	d.DVDs[idx].Path = iso
	if err := WriteVMDef(p.vmDir(vm), d); err != nil {
		return perr(platform.Failed, "SetDVD", err)
	}
	return nil
}

// changeMedium ejects the old medium and inserts iso in the drive of dv; a
// drive that does not exist yet (added) is plugged in empty first.
func (p *Platform) changeMedium(ctx context.Context, r *vmRun, dv DVDDev, old, iso string, added bool) error {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	dev := "dev-" + dv.ID
	if added {
		err := r.conn.Execute(cctx, "device_add", map[string]any{
			"driver": "scsi-cd", "id": dev, "bus": "scsi0.0", "scsi-id": 0, "lun": 100 + dv.Slot}, nil)
		if err != nil {
			return err
		}
	}
	if old != "" {
		_ = r.conn.Execute(cctx, "eject", map[string]any{"id": dev, "force": true}, nil)
		_ = r.conn.Execute(cctx, "blockdev-del", map[string]any{"node-name": dv.ID}, nil)
		_ = r.conn.Execute(cctx, "blockdev-del", map[string]any{"node-name": "f-" + dv.ID}, nil)
	}
	if iso == "" {
		return nil
	}
	if err := r.conn.Execute(cctx, "blockdev-add", map[string]any{
		"driver": "file", "node-name": "f-" + dv.ID, "filename": iso, "read-only": true}, nil); err != nil {
		return err
	}
	if err := r.conn.Execute(cctx, "blockdev-add", map[string]any{
		"driver": "raw", "node-name": dv.ID, "file": "f-" + dv.ID, "read-only": true}, nil); err != nil {
		return err
	}
	if err := r.conn.Execute(cctx, "blockdev-open-tray", map[string]any{"id": dev, "force": true}, nil); err != nil {
		return err
	}
	if err := r.conn.Execute(cctx, "blockdev-insert-medium", map[string]any{"id": dev, "node-name": dv.ID}, nil); err != nil {
		return err
	}
	return r.conn.Execute(cctx, "blockdev-close-tray", map[string]any{"id": dev}, nil)
}

// SetBootOrder records the order in vm.json; on a running VM the boot
// indexes are changed too, so the order holds at the next reset.
func (p *Platform) SetBootOrder(ctx context.Context, vm string, order []platform.BootDevice) error {
	d, err := p.readDef("SetBootOrder", vm)
	if err != nil {
		return err
	}
	if r := p.running(vm); r != nil {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		for _, s := range BootIndexSteps(d, d.Boot, order) {
			if err := r.conn.Execute(cctx, "qom-set", map[string]any{
				"path": "/machine/peripheral/" + s.Device, "property": "bootindex", "value": s.Index}, nil); err != nil {
				return perr(platform.Failed, "SetBootOrder", err)
			}
		}
	}
	d.Boot = order
	if err := WriteVMDef(p.vmDir(vm), d); err != nil {
		return perr(platform.Failed, "SetBootOrder", err)
	}
	return nil
}
