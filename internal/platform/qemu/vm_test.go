//go:build linux

package qemu

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

func TestVM(t *testing.T) {
	t.Run("LNX-09", func(t *testing.T) {
		p := testPlatform(t)
		var bm platform.BootModer = p

		// A server made by an earlier build: UEFI, a variable store and a
		// state saved under that firmware.
		d := testVM(p, "srv-uefi")
		d.Disks = []DiskDef{{LUN: 0, Path: filepath.Join(p.o.DataDir, "server-1.qcow2")}}
		writeVM(t, p, d)
		for _, f := range []string{d.VarsFile, p.statePath(d.Name)} {
			if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		legacy, err := bm.LegacyBIOS(ctx, d.Name)
		if err != nil {
			t.Fatalf("LegacyBIOS of the UEFI VM: %v", err)
		}
		if legacy {
			t.Errorf("LegacyBIOS of a VM recorded with UEFI: true, want false")
		}

		if err := p.Power(ctx, d.Name, platform.PowerStop); err != nil {
			t.Fatalf("Power stop of the saved VM: %v", err)
		}
		if _, err := os.Stat(p.statePath(d.Name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("state file after Power stop: %v, want it removed", err)
		}

		spec := platform.VMSpec{Name: d.Name, CPUs: d.CPUs, MemoryMB: d.MemoryMB, LegacyBIOS: true}
		if err := p.SetVM(ctx, d.Name, spec); err != nil {
			t.Fatalf("SetVM with LegacyBIOS: %v", err)
		}
		if _, err := os.Stat(d.VarsFile); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("vars.fd after the switch to BIOS: %v, want it removed", err)
		}
		legacy, err = bm.LegacyBIOS(ctx, d.Name)
		if err != nil {
			t.Fatalf("LegacyBIOS after the switch: %v", err)
		}
		if !legacy {
			t.Errorf("LegacyBIOS after SetVM with LegacyBIOS: false, want true")
		}

		got, err := p.load("test", d.Name)
		if err != nil {
			t.Fatal(err)
		}
		if got.Firmware != (Firmware{}) || got.VarsFile != "" {
			t.Errorf("after the switch: firmware %+v, vars file %q; want both cleared", got.Firmware, got.VarsFile)
		}
		args, err := p.cmdline(got, nil, "")
		if err != nil {
			t.Fatalf("cmdline after the switch: %v", err)
		}
		for _, a := range args {
			if strings.Contains(a, "pflash") {
				t.Errorf("command line of the BIOS VM holds pflash: %q", a)
			}
		}
		if find(args, "-device", "", "VGA") == nil {
			t.Errorf("command line of the BIOS VM has no VGA device: %q", args)
		}
	})
}
