//go:build linux

package qemu

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

// testPlatform is a Platform on temporary folders; nothing runs.
func testPlatform(t *testing.T) *Platform {
	t.Helper()
	dir := t.TempDir()
	o := Options{
		DataDir:    filepath.Join(dir, "data"),
		StateDir:   filepath.Join(dir, "state"),
		RuntimeDir: filepath.Join(dir, "run"),
		Bridge:     "hlab-test",
	}
	for _, d := range []string{o.DataDir, o.StateDir, filepath.Join(o.RuntimeDir, "qmp")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &Platform{o: o, procs: map[string]*proc{}}
}

// testVM is a stopped VM definition with the firmware set by hand.
func testVM(p *Platform, name string) *VMDef {
	return &VMDef{
		Name:     name,
		CPUs:     2,
		MemoryMB: 2048,
		Firmware: Firmware{
			Descriptor: "/fw/50-test.json",
			Code:       "/fw/OVMF_CODE.fd", CodeFormat: "raw",
			Vars: "/fw/OVMF_VARS.fd", VarsFormat: "raw",
		},
		VarsFile: filepath.Join(p.vmDir(name), "vars.fd"),
		DVDs:     map[int]string{},
	}
}

// writeVM stores d as vm.json, the way a previous version left it.
func writeVM(t *testing.T, p *Platform, d *VMDef) {
	t.Helper()
	if err := os.MkdirAll(p.vmDir(d.Name), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.vmDir(d.Name), "vm.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// opts splits a "driver,key=value,…" option string; the first bare word
// is returned under "".
func opts(s string) map[string]string {
	m := map[string]string{}
	for i, f := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(f, "=")
		if !ok && i == 0 {
			m[""] = f
			continue
		}
		m[k] = v
	}
	return m
}

// values returns the parsed values of every occurrence of flag.
func values(args []string, flag string) []map[string]string {
	var out []map[string]string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, opts(args[i+1]))
		}
	}
	return out
}

// find returns the value of flag whose key equals val, or nil.
func find(args []string, flag, key, val string) map[string]string {
	for _, m := range values(args, flag) {
		if m[key] == val {
			return m
		}
	}
	return nil
}

func argValue(args []string, flag string) (string, bool) {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1], true
		}
	}
	return "", false
}

func TestCmdline(t *testing.T) {
	t.Run("LNX-02", func(t *testing.T) {
		p := testPlatform(t)

		// Disks at LUN 0, 3 and the rescue LUN; three NICs, the first removed.
		d := testVM(p, "srv-1")
		d.Disks = []DiskDef{
			{LUN: 0, Path: filepath.Join(p.o.DataDir, "server-1.vhdx")},
			{LUN: 3, Path: filepath.Join(p.o.DataDir, "volume-7.vhdx")},
			{LUN: RescueLUN, Path: filepath.Join(p.o.DataDir, "rescue-1.vhdx")},
		}
		d.NICs = []NICDef{
			{MAC: "52:54:00:00:00:01", Port: 3},
			{MAC: "52:54:00:00:00:02", Port: 4, Segment: platform.Segment{VLAN: 12}},
			{MAC: "52:54:00:00:00:03", Port: 5, Segment: platform.Segment{VLAN: 13}},
		}
		iso := filepath.Join(p.o.DataDir, "isos", "debian 13.iso")
		d.DVDs = map[int]string{1: iso}
		d.Machine = "pc-q35-10.0"
		writeVM(t, p, d)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := p.DetachNIC(ctx, d.Name, "52:54:00:00:00:01"); err != nil {
			t.Fatalf("DetachNIC on a stopped VM: %v", err)
		}
		d, err := p.load("test", d.Name)
		if err != nil {
			t.Fatal(err)
		}
		taps := []string{"tapA", "tapB"}
		args, err := p.cmdline(d, taps, "")
		if err != nil {
			t.Fatalf("cmdline: %v", err)
		}

		for _, c := range []struct {
			lun        int
			target, lu string
		}{{0, "0", "0"}, {3, "0", "3"}, {RescueLUN, "1", "0"}} {
			id := "disk" + strconv.Itoa(c.lun)
			dev := find(args, "-device", "id", id)
			if dev == nil {
				t.Errorf("no -device id=%s in %q", id, args)
				continue
			}
			if dev[""] != "scsi-hd" || dev["scsi-id"] != c.target || dev["lun"] != c.lu || dev["drive"] != id {
				t.Errorf("disk at LUN %d: device %v, want scsi-hd scsi-id=%s lun=%s drive=%s", c.lun, dev, c.target, c.lu, id)
			}
			if n := find(args, "-blockdev", "node-name", id); n == nil || n["driver"] != "qcow2" || n["file"] != id+"-f" {
				t.Errorf("disk at LUN %d: qcow2 node %v", c.lun, n)
			}
		}

		if dev := find(args, "-device", "id", "nic3"); dev != nil {
			t.Errorf("removed NIC still on the command line: %v", dev)
		}
		if len(values(args, "-netdev")) != 2 {
			t.Errorf("netdevs %v, want 2", values(args, "-netdev"))
		}
		for i, c := range []struct{ port, mac string }{{"4", "52:54:00:00:00:02"}, {"5", "52:54:00:00:00:03"}} {
			dev := find(args, "-device", "id", "nic"+c.port)
			if dev == nil || dev[""] != "virtio-net-pci" || dev["netdev"] != "n"+c.port || dev["bus"] != "rp"+c.port || dev["mac"] != c.mac {
				t.Errorf("NIC %s: device %v, want virtio-net-pci netdev=n%s bus=rp%s mac=%s", c.mac, dev, c.port, c.port, c.mac)
			}
			nd := find(args, "-netdev", "id", "n"+c.port)
			if nd == nil || nd["ifname"] != taps[i] {
				t.Errorf("NIC %s: netdev %v, want ifname=%s", c.mac, nd, taps[i])
			}
		}

		cd := find(args, "-device", "id", "cd1")
		if cd == nil || cd[""] != "scsi-cd" || cd["drive"] != "cd1-m" {
			t.Errorf("DVD slot 1: device %v, want scsi-cd drive=cd1-m", cd)
		}
		if f := find(args, "-blockdev", "node-name", "cd1-f"); f == nil || f["filename"] != iso {
			t.Errorf("DVD slot 1: file node %v, want filename=%s", f, iso)
		}

		m, _ := argValue(args, "-machine")
		if opts(m)[""] != "pc-q35-10.0" {
			t.Errorf("-machine %q, want pc-q35-10.0,…", m)
		}
		d.Machine = ""
		args, err = p.cmdline(d, taps, "")
		if err != nil {
			t.Fatalf("cmdline without machine: %v", err)
		}
		if m, _ := argValue(args, "-machine"); opts(m)[""] != "q35" {
			t.Errorf("-machine %q without a recorded machine, want q35,…", m)
		}

		// A phase 31 vm.json: NICs without Port get ports in list order.
		old := testVM(p, "appliance")
		old.NICs = []NICDef{{MAC: "52:54:00:00:01:01"}, {MAC: "52:54:00:00:01:02", Segment: platform.Segment{Trunk: true}}}
		writeVM(t, p, old)
		old, err = p.load("test", old.Name)
		if err != nil {
			t.Fatal(err)
		}
		args, err = p.cmdline(old, []string{"tapX", "tapY"}, "")
		if err != nil {
			t.Fatalf("cmdline of a phase 31 VM: %v", err)
		}
		for _, c := range []struct{ port, mac, tap string }{{"3", "52:54:00:00:01:01", "tapX"}, {"4", "52:54:00:00:01:02", "tapY"}} {
			dev := find(args, "-device", "id", "nic"+c.port)
			if dev == nil || dev["bus"] != "rp"+c.port || dev["netdev"] != "n"+c.port || dev["mac"] != c.mac {
				t.Errorf("phase 31 NIC %s: device %v, want port %s", c.mac, dev, c.port)
			}
			if nd := find(args, "-netdev", "id", "n"+c.port); nd == nil || nd["ifname"] != c.tap {
				t.Errorf("phase 31 NIC %s: netdev %v, want ifname=%s", c.mac, nd, c.tap)
			}
		}
	})

	t.Run("LLIFE-04", func(t *testing.T) {
		p := testPlatform(t)
		d := testVM(p, "srv-2")
		d.Machine = "pc-q35-11.1"
		d.Disks = []DiskDef{
			{LUN: 0, Path: filepath.Join(p.o.DataDir, "server-2.vhdx")},
			{LUN: 3, Path: filepath.Join(p.o.DataDir, "volume-9.vhdx"), IOPS: 200},
		}
		d.NICs = []NICDef{{MAC: "52:54:00:00:02:01", Port: 3}, {MAC: "52:54:00:00:02:02", Port: 6}}
		d.DVDs = map[int]string{0: filepath.Join(p.o.DataDir, "isos", "x.iso")}
		taps := []string{"tapA", "tapB"}

		cold, err := p.cmdline(d, taps, "")
		if err != nil {
			t.Fatalf("cmdline: %v", err)
		}
		if _, ok := argValue(cold, "-incoming"); ok {
			t.Errorf("-incoming without a saved state: %q", cold)
		}

		state := filepath.Join(t.TempDir(), "it's a state", "saved.state")
		resume, err := p.cmdline(d, taps, state)
		if err != nil {
			t.Fatalf("cmdline with incoming: %v", err)
		}
		in, ok := argValue(resume, "-incoming")
		if !ok {
			t.Fatalf("no -incoming in %q", resume)
		}
		quoted, ok := strings.CutPrefix(in, "exec:cat ")
		if !ok {
			t.Fatalf("-incoming %q, want exec:cat <path>", in)
		}
		// The shell must see the path as exactly one word.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "/bin/sh", "-c", `set -- `+quoted+`; printf '%s|%s' "$#" "$1"`).Output()
		if err != nil {
			t.Fatalf("sh with %q: %v", quoted, err)
		}
		if got, want := string(out), "1|"+state; got != want {
			t.Errorf("shell reads %q as %q, want %q", quoted, got, want)
		}

		// Every device, node and netdev is the same as on a cold start.
		for _, flag := range []string{"-device", "-blockdev", "-netdev", "-machine"} {
			a, b := strings.Join(rawValues(cold, flag), "\n"), strings.Join(rawValues(resume, flag), "\n")
			if a != b {
				t.Errorf("%s differs with -incoming:\ncold:\n%s\nresume:\n%s", flag, a, b)
			}
		}
		for _, id := range []string{"disk0", "disk3", "nic3", "nic6", "cd0"} {
			if find(resume, "-device", "id", id) == nil {
				t.Errorf("resume command line lacks device %s", id)
			}
		}
	})
}

func rawValues(args []string, flag string) []string {
	var out []string
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			out = append(out, args[i+1])
		}
	}
	return out
}
