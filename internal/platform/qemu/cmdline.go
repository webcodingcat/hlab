//go:build linux

package qemu

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strconv"
)

const (
	rootPorts = 8
	// scsiPort carries the virtio-scsi controller; NICs use rp2..rp6, the user-network NIC rp7 and the
	// last port, rp8, is kept for the rescue disk.
	scsiPort = "rp1"
	// UserNetMAC is the MAC of the NIC on QEMU's user-mode network; the
	// agent finds the NIC by it.
	UserNetMAC = "02:48:4c:00:00:03"
)

// volumeID is the volume ID in the last 6 bytes of a page83 identity.
func volumeID(p [16]byte) uint64 {
	return binary.BigEndian.Uint64(append([]byte{0, 0}, p[10:]...))
}

// RescueLUN is the LUN of the rescue disk; it is a virtio-blk disk on rp8.
const RescueLUN = 63

// diskDeviceArg is the -device value of disk k without a boot index.
func diskDeviceArg(k DiskDev) string {
	if k.LUN == RescueLUN {
		return fmt.Sprintf("virtio-blk-pci,id=dev-%s,drive=%s,bus=rp8", k.ID, k.ID)
	}
	dev := fmt.Sprintf("scsi-hd,id=dev-%s,drive=%s,bus=scsi0.0,scsi-id=0,lun=%d", k.ID, k.ID, k.LUN)
	if k.Page83 != [16]byte{} {
		dev += fmt.Sprintf(",vendor=HC,product=Volume,device_id=%d", volumeID(k.Page83))
	}
	return dev
}

// page83 is the identity of volume id (the layout of volumes.Page83).
func page83(id int64) [16]byte {
	b := [16]byte{0x48, 0x4C, 0x41, 0x42, 0x00, 0x00, 0x40, 0x00, 0x80, 0x00}
	for i := range 6 {
		b[15-i] = byte(id >> (8 * i))
	}
	return b
}

// CommandLine builds the QEMU arguments (without the binary) from d: -machine
// <Machine>,accel=<Accel> -cpu <CPU> -nodefaults -display none -S, COM1 on a
// null backend, no firmware drive (q35 without pflash boots QEMU's SeaBIOS), QMP over -mon
// mode=control on <dir>/qmp.sock, root ports, virtio-scsi, devices of d,
// -netdev user for UserNet, pid file.
func CommandLine(d VMDef, dir string, vhost bool) []string {
	a := []string{
		"-name", d.Name,
		"-machine", d.Machine + ",accel=" + d.Accel + ",smm=off",
		"-cpu", d.CPU,
		"-m", strconv.FormatInt(d.MemoryMB, 10),
		"-smp", strconv.Itoa(d.CPUs),
		"-nodefaults", "-display", "none", "-S",
		// COM1, output discarded: without a serial port Debian 12 hangs at
		// 100% CPU before it mounts its root file system (on Hyper-V every VM
		// has COM1 for the same reason).
		"-serial", "null",
		"-pidfile", filepath.Join(dir, "qemu.pid"),
		"-chardev", "socket,id=qmp0,path=" + filepath.Join(dir, "qmp.sock") + ",server=on,wait=off",
		// -mon rather than -object monitor-qmp: the object type is new in
		// QEMU 11, -mon works on every supported version (>= MinVersion).
		"-mon", "chardev=qmp0,mode=control",
	}
	for i := 1; i <= rootPorts; i++ {
		p := fmt.Sprintf("pcie-root-port,id=rp%d,chassis=%d,slot=%d,bus=pcie.0,addr=0x10.%d", i, i+1, i+1, i-1)
		if i == 1 {
			p += ",multifunction=on"
		}
		a = append(a, "-device", p)
	}
	a = append(a, "-device", "virtio-scsi-pci,id=scsi0,bus="+scsiPort)

	boot := func(kind string, slot int) string {
		for i, b := range d.Boot {
			if b.Kind == kind && b.Slot == slot {
				return ",bootindex=" + strconv.Itoa(i+1)
			}
		}
		return ""
	}
	for _, k := range d.Disks {
		a = append(a,
			"-blockdev", "driver=file,node-name=f-"+k.ID+",filename="+k.Path+",discard=unmap",
			"-blockdev", "driver=qcow2,node-name="+k.ID+",file=f-"+k.ID+",discard=unmap")
		a = append(a, "-device", diskDeviceArg(k)+boot("disk", k.LUN))
	}
	for _, v := range dvdDrives(d) {
		dev := fmt.Sprintf("scsi-cd,id=dev-%s,bus=scsi0.0,scsi-id=0,lun=%d", v.ID, 100+v.Slot)
		if v.Slot == 1 {
			dev = "scsi-cd,id=dev-" + v.ID + ",bus=scsi0.0,scsi-id=1,lun=0"
		}
		if v.Path != "" {
			a = append(a,
				"-blockdev", "driver=file,node-name=f-"+v.ID+",filename="+v.Path+",read-only=on",
				"-blockdev", "driver=raw,node-name="+v.ID+",file=f-"+v.ID+",read-only=on")
			dev += ",drive=" + v.ID
		}
		a = append(a, "-device", dev+boot("dvd", v.Slot))
	}
	for _, n := range d.NICs {
		nd := "tap,id=" + n.ID + ",ifname=" + n.TAP + ",script=no,downscript=no"
		if vhost {
			nd += ",vhost=on"
		}
		a = append(a, "-netdev", nd,
			"-device", "virtio-net-pci,id=dev-"+n.ID+",netdev="+n.ID+",mac="+n.MAC+",bus="+n.Port)
	}
	a = append(a,
		"-device", "VGA,id=video0,bus=pcie.0,addr=0x1",
		"-device", "qemu-xhci,id=xhci,bus=pcie.0,addr=0x2",
		"-device", "usb-tablet,id=tablet0,bus=xhci.0",
		"-vnc", "unix:"+filepath.Join(dir, "vnc.sock")+",password=on")
	if d.UserNet {
		a = append(a, "-netdev", "user,id=up",
			"-device", "virtio-net-pci,id=dev-up,netdev=up,mac="+UserNetMAC+",bus=rp7")
	}
	return a
}

// dvdDrives are the DVDs of d plus the slot 1 drive, which is always present
// (empty when vm.json holds no medium for it).
func dvdDrives(d VMDef) []DVDDev {
	out := append([]DVDDev(nil), d.DVDs...)
	for _, v := range out {
		if v.Slot == 1 {
			return out
		}
	}
	return append(out, DVDDev{ID: "dvd1", Slot: 1})
}
