//go:build linux

package qemu

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/resources/volumes"
)

// values returns every value given to flag in args.
func values(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}

// props splits a QEMU option value "a,k=v,..." into its first part and its
// key=value pairs.
func props(v string) (string, map[string]string) {
	parts := strings.Split(v, ",")
	kv := map[string]string{}
	for _, p := range parts[1:] {
		k, val, _ := strings.Cut(p, "=")
		kv[k] = val
	}
	return parts[0], kv
}

func hasArg(args []string, a string) bool {
	for _, x := range args {
		if x == a {
			return true
		}
	}
	return false
}

// TestQEMU: CommandLine builds the QEMU arguments of a VM from its vm.json;
// the subtests of the other files of this package run from here.
func TestQEMU(t *testing.T) {
	t.Run("LHOST_02", testAccel)
	t.Run("LHOST_06_Rescue", testRescue)
	t.Run("LHOST_06_DVD", testDVD)
	t.Run("LHOST_06_BootOrder", testBootOrder)
	t.Run("LLIFE_04", testSaveState)
	t.Run("LHOST_11", testLegacyBIOS)
	t.Run("LHOST_01", func(t *testing.T) {
		fw := Firmware{
			Descriptor:   "/usr/share/qemu/firmware/60-edk2-ovmf-x86_64-4m.json",
			Code:         "/var/lib/hlab/firmware/0123abcd-OVMF_CODE.4m.fd",
			VarsTemplate: "/usr/share/edk2/x64/OVMF_VARS.4m.fd",
		}
		cases := []struct {
			name    string
			accel   string
			cpu     string
			userNet bool
		}{
			{name: "kvm", accel: "kvm", cpu: "host"},
			{name: "tcg with user network", accel: "tcg", cpu: "max", userNet: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				d := VMDef{
					Name: "hlabdev-srv-1", Machine: MachineType, Accel: tc.accel, CPU: tc.cpu,
					QEMUVersion: "11.1.4", CPUs: 2, MemoryMB: 2048, UserNet: tc.userNet,
				}
				args := CommandLine(d, dir, fw, false)
				t.Logf("args: %q", args)

				m := values(args, "-machine")
				if len(m) != 1 {
					t.Fatalf("-machine given %d times; want once", len(m))
				}
				typ, kv := props(m[0])
				if typ != "pc-q35-11.1" || kv["accel"] != tc.accel {
					t.Errorf("-machine %q; want pc-q35-11.1,accel=%s", m[0], tc.accel)
				}
				c := values(args, "-cpu")
				if len(c) != 1 {
					t.Fatalf("-cpu given %d times; want once", len(c))
				}
				if model, _ := props(c[0]); model != tc.cpu {
					t.Errorf("-cpu %q; want %s", c[0], tc.cpu)
				}
				for _, a := range []string{"-S", "-nodefaults"} {
					if !hasArg(args, a) {
						t.Errorf("%s missing", a)
					}
				}
				if disp := values(args, "-display"); len(disp) != 1 || disp[0] != "none" {
					t.Errorf("-display %q; want none", disp)
				}

				// QMP: -object monitor-qmp on <dir>/qmp.sock (through its chardev).
				qmp := false
				for _, o := range values(args, "-object") {
					if typ, _ := props(o); typ == "monitor-qmp" {
						qmp = true
					}
				}
				if !qmp {
					t.Errorf("no -object monitor-qmp")
				}
				sock := filepath.Join(dir, "qmp.sock")
				if !strings.Contains(strings.Join(args, " "), "path="+sock) {
					t.Errorf("QMP socket %s not on the command line", sock)
				}

				// Two pflash drives: the firmware's code read-only, the VM's own VARS.
				var flash []map[string]string
				for _, v := range values(args, "-drive") {
					if _, kv := props("x," + v); kv["if"] == "pflash" {
						flash = append(flash, kv)
					}
				}
				if len(flash) != 2 {
					t.Fatalf("%d pflash drives; want 2", len(flash))
				}
				codeRO, vmVars := false, false
				for _, kv := range flash {
					switch {
					case kv["file"] == fw.Code:
						codeRO = kv["readonly"] == "on"
					case filepath.Dir(kv["file"]) == dir:
						vmVars = kv["readonly"] != "on"
					}
				}
				if !codeRO {
					t.Errorf("no read-only pflash drive of %s: %v", fw.Code, flash)
				}
				if !vmVars {
					t.Errorf("no writable pflash drive of a VARS file in %s: %v", dir, flash)
				}
				if strings.Contains(strings.Join(args, " "), fw.VarsTemplate) {
					t.Errorf("the VARS template %s is used directly, not a copy per VM", fw.VarsTemplate)
				}

				user := false
				for _, n := range values(args, "-netdev") {
					if typ, _ := props(n); typ == "user" {
						user = true
					}
				}
				if user != tc.userNet {
					t.Errorf("-netdev user present %v; want %v", user, tc.userNet)
				}
			})
		}
	})
}

// device is one -device of a command line: its driver and its properties.
type device struct {
	driver string
	kv     map[string]string
}

func devices(args []string) []device {
	var out []device
	for _, v := range values(args, "-device") {
		drv, kv := props(v)
		out = append(out, device{drv, kv})
	}
	return out
}

// bootIndex is the boot index of a device; -1 when it has none.
func (d device) bootIndex(t *testing.T) int {
	t.Helper()
	v, ok := d.kv["bootindex"]
	if !ok {
		return -1
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		t.Fatalf("device %s %v: bootindex %q is no number", d.driver, d.kv, v)
	}
	return n
}

var testFW = Firmware{
	Descriptor:   "/usr/share/qemu/firmware/60-edk2-ovmf-x86_64-4m.json",
	Code:         "/var/lib/hlab/firmware/0123abcd-OVMF_CODE.4m.fd",
	VarsTemplate: "/usr/share/edk2/x64/OVMF_VARS.4m.fd",
}

// baseDef is a VM definition without devices.
func baseDef() VMDef {
	return VMDef{
		Name: "hlabdev-srv-1", Machine: MachineType, Accel: "kvm", CPU: "host",
		QEMUVersion: "11.1.4", CPUs: 2, MemoryMB: 2048,
	}
}

// diskDevice finds the device whose drive or blockdev node carries path.
func diskDevice(t *testing.T, args []string, path string) device {
	t.Helper()
	// The node or drive name of path: the -blockdev/-drive value naming it.
	var names []string
	for _, flag := range []string{"-blockdev", "-drive"} {
		for _, v := range values(args, flag) {
			if !strings.Contains(v, path) {
				continue
			}
			_, kv := props("x," + v)
			for _, k := range []string{"node-name", "id"} {
				if kv[k] != "" {
					names = append(names, kv[k])
				}
			}
		}
	}
	// A blockdev of format qcow2 over a file node: the device names the top node,
	// which references the file node by name.
	for _, v := range values(args, "-blockdev") {
		_, kv := props("x," + v)
		for _, n := range names {
			if kv["file"] == n && kv["node-name"] != "" {
				names = append(names, kv["node-name"])
			}
		}
	}
	for _, d := range devices(args) {
		for _, n := range names {
			if d.kv["drive"] == n {
				return d
			}
		}
	}
	t.Fatalf("no -device uses the disk %s; args %q", path, args)
	return device{}
}

func testRescue(t *testing.T) {
	const volID = 4711
	cases := []struct {
		name   string
		disk   DiskDev
		boot   []platform.BootDevice
		rescue bool
		volume bool
	}{
		{name: "rescue disk first in the order", rescue: true,
			disk: DiskDev{ID: "rescue", Path: "/data/rescue/rescue.qcow2", LUN: 63},
			boot: []platform.BootDevice{{Kind: "disk", Slot: 63}, {Kind: "disk", Slot: 0}}},
		{name: "rescue disk not in the order", rescue: true,
			disk: DiskDev{ID: "rescue", Path: "/data/rescue/rescue.qcow2", LUN: 63},
			boot: []platform.BootDevice{{Kind: "disk", Slot: 0}}},
		{name: "server disk at LUN 0",
			disk: DiskDev{ID: "d0", Path: "/data/servers/1.qcow2", LUN: 0},
			boot: []platform.BootDevice{{Kind: "disk", Slot: 0}}},
		{name: "volume disk", volume: true,
			disk: DiskDev{ID: "vol", Path: "/data/volumes/4711.qcow2", LUN: 1, Page83: volumes.Page83(volID)},
			boot: []platform.BootDevice{{Kind: "disk", Slot: 0}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDef()
			d.Disks = []DiskDev{tc.disk}
			if tc.disk.LUN != 0 {
				d.Disks = append(d.Disks, DiskDev{ID: "d0", Path: "/data/servers/1.qcow2", LUN: 0})
			}
			d.Boot = tc.boot
			args := CommandLine(d, t.TempDir(), testFW, false)
			t.Logf("args: %q", args)

			dev := diskDevice(t, args, tc.disk.Path)
			want := -1
			for i, b := range tc.boot {
				if b.Kind == "disk" && b.Slot == tc.disk.LUN {
					want = i + 1
				}
			}
			if got := dev.bootIndex(t); got != want {
				t.Errorf("bootindex %d; want %d (place in Boot %v)", got, want, tc.boot)
			}
			if tc.rescue {
				if dev.driver != "virtio-blk-pci" || dev.kv["bus"] != "rp8" {
					t.Errorf("rescue disk is %s on %q; want virtio-blk-pci on rp8", dev.driver, dev.kv["bus"])
				}
				for _, o := range devices(args) {
					if o.driver == "scsi-hd" && o.kv["lun"] == "63" {
						t.Errorf("rescue disk also as scsi-hd: %v", o.kv)
					}
				}
				return
			}
			if dev.driver != "scsi-hd" || dev.kv["bus"] != "scsi0.0" || dev.kv["lun"] != strconv.Itoa(tc.disk.LUN) {
				t.Errorf("disk is %s %v; want scsi-hd on scsi0.0 at lun %d", dev.driver, dev.kv, tc.disk.LUN)
			}
			if tc.volume {
				if dev.kv["vendor"] != "HC" || dev.kv["product"] != "Volume" || dev.kv["device_id"] != strconv.Itoa(volID) {
					t.Errorf("volume identity %v; want vendor=HC,product=Volume,device_id=%d", dev.kv, volID)
				}
				if _, ok := dev.kv["wwn"]; ok {
					t.Errorf("volume has a wwn: %v", dev.kv)
				}
			}
		})
	}
}

// dvdAt finds the scsi-cd at scsi-id/lun; ok false when there is none.
func dvdAt(args []string, scsiID, lun int) (device, bool) {
	for _, d := range devices(args) {
		if d.driver == "scsi-cd" && d.kv["scsi-id"] == strconv.Itoa(scsiID) && d.kv["lun"] == strconv.Itoa(lun) {
			return d, true
		}
	}
	return device{}, false
}

func testDVD(t *testing.T) {
	const iso = "/data/isos/ubuntu-24.04.iso"
	const cidata = "/data/vms/hlabdev-srv-1/cidata.iso"
	disk0 := platform.BootDevice{Kind: "disk", Slot: 0}
	dvd1 := platform.BootDevice{Kind: "dvd", Slot: 1}
	cases := []struct {
		name   string
		dvds   []DVDDev
		boot   []platform.BootDevice
		medium bool
	}{
		{name: "no DVD in vm.json", boot: []platform.BootDevice{disk0}},
		{name: "slot 1 empty", dvds: []DVDDev{{ID: "dvd1", Slot: 1}},
			boot: []platform.BootDevice{disk0}},
		{name: "slot 1 with medium, not in the order", medium: true,
			dvds: []DVDDev{{ID: "dvd0", Path: cidata, Slot: 0}, {ID: "dvd1", Path: iso, Slot: 1}},
			boot: []platform.BootDevice{disk0}},
		{name: "slot 1 with medium first in the order", medium: true,
			dvds: []DVDDev{{ID: "dvd0", Path: cidata, Slot: 0}, {ID: "dvd1", Path: iso, Slot: 1}},
			boot: []platform.BootDevice{dvd1, disk0}},
		{name: "empty slot 1 second in the order",
			dvds: []DVDDev{{ID: "dvd1", Slot: 1}},
			boot: []platform.BootDevice{disk0, dvd1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDef()
			d.Disks = []DiskDev{{ID: "d0", Path: "/data/servers/1.qcow2", LUN: 0}}
			d.DVDs = tc.dvds
			d.Boot = tc.boot
			args := CommandLine(d, t.TempDir(), testFW, false)
			t.Logf("args: %q", args)

			cd, ok := dvdAt(args, 1, 0)
			if !ok {
				t.Fatalf("no scsi-cd at scsi-id=1,lun=0")
			}
			if cd.kv["bus"] != "scsi0.0" {
				t.Errorf("slot 1 on bus %q; want scsi0.0", cd.kv["bus"])
			}
			if _, ok := dvdAt(args, 0, 101); ok {
				t.Errorf("a scsi-cd at LUN 101 remains")
			}
			hasDrive := cd.kv["drive"] != ""
			if hasDrive != tc.medium {
				t.Errorf("slot 1 drive= present %v; want %v: %v", hasDrive, tc.medium, cd.kv)
			}
			if onLine := strings.Contains(strings.Join(args, " "), iso); onLine != tc.medium {
				t.Errorf("ISO %s on the command line %v; want %v", iso, onLine, tc.medium)
			}
			want := -1
			for i, b := range tc.boot {
				if b == dvd1 {
					want = i + 1
				}
			}
			if got := cd.bootIndex(t); got != want {
				t.Errorf("slot 1 bootindex %d; want %d (place in Boot %v)", got, want, tc.boot)
			}
			for _, dv := range tc.dvds {
				if dv.Slot != 0 {
					continue
				}
				if _, ok := dvdAt(args, 0, 100); !ok {
					t.Errorf("slot 0 not at scsi-id=0,lun=100")
				}
			}
		})
	}
}

// testLegacyBIOS: every kind of VM boots QEMU's own SeaBIOS (no pflash, no
// -bios, no firmware or VARS file) and has COM1 on a null backend.
func testLegacyBIOS(t *testing.T) {
	const cidata = "/data/vms/hlabdev-srv-1/cidata.iso"
	disk0 := DiskDev{ID: "d0", Path: "/data/servers/1.qcow2", LUN: 0}
	cases := []struct {
		name string
		def  func(d *VMDef)
	}{
		{name: "server with disk, cidata and empty slot 1", def: func(d *VMDef) {
			d.Disks = []DiskDev{disk0}
			d.DVDs = []DVDDev{{ID: "dvd0", Path: cidata, Slot: 0}, {ID: "dvd1", Slot: 1}}
			d.Boot = []platform.BootDevice{{Kind: "disk", Slot: 0}}
		}},
		{name: "server with rescue disk", def: func(d *VMDef) {
			d.Disks = []DiskDev{disk0, {ID: "rescue", Path: "/data/rescue/rescue.qcow2", LUN: 63}}
			d.DVDs = []DVDDev{{ID: "dvd1", Slot: 1}}
			d.Boot = []platform.BootDevice{{Kind: "disk", Slot: 63}, {Kind: "disk", Slot: 0}}
		}},
		{name: "server with ISO", def: func(d *VMDef) {
			d.Disks = []DiskDev{disk0}
			d.DVDs = []DVDDev{{ID: "dvd1", Path: "/data/isos/ubuntu-24.04.iso", Slot: 1}}
			d.Boot = []platform.BootDevice{{Kind: "dvd", Slot: 1}, {Kind: "disk", Slot: 0}}
		}},
		{name: "appliance with user network", def: func(d *VMDef) {
			d.Name = "hlabdev-appliance"
			d.UserNet = true
			d.Disks = []DiskDev{{ID: "d0", Path: "/data/appliance/appliance.qcow2", LUN: 0}}
			d.Boot = []platform.BootDevice{{Kind: "disk", Slot: 0}}
		}},
		{name: "tcg", def: func(d *VMDef) {
			d.Accel, d.CPU = "tcg", "max"
			d.Disks = []DiskDev{disk0}
			d.DVDs = []DVDDev{{ID: "dvd1", Slot: 1}}
			d.Boot = []platform.BootDevice{{Kind: "disk", Slot: 0}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDef()
			tc.def(&d)
			args := CommandLine(d, t.TempDir(), false)
			t.Logf("args: %q", args)

			for _, v := range values(args, "-drive") {
				if _, kv := props("x," + v); kv["if"] == "pflash" {
					t.Errorf("pflash drive %q", v)
				}
			}
			for _, v := range values(args, "-blockdev") {
				if strings.Contains(v, "pflash") {
					t.Errorf("pflash blockdev %q", v)
				}
			}
			for _, v := range values(args, "-machine") {
				if _, kv := props(v); kv["pflash0"] != "" || kv["pflash1"] != "" {
					t.Errorf("-machine %q names a pflash node", v)
				}
			}
			if hasArg(args, "-bios") {
				t.Errorf("-bios given: %q", values(args, "-bios"))
			}
			for _, a := range args {
				l := strings.ToLower(a)
				for _, w := range []string{"ovmf", "edk2", "vars", ".fd"} {
					if strings.Contains(l, w) {
						t.Errorf("argument %q names a firmware or VARS file", a)
					}
				}
			}
			if s := values(args, "-serial"); len(s) != 1 || s[0] != "null" {
				t.Errorf("-serial %q; want once, null", s)
			}
		})
	}
}
