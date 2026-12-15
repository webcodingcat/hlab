//go:build linux

package qemu

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

// fakeQEMU writes a stand-in for qemu-system-x86_64 that answers --version
// and otherwise records its arguments, one per line, in argsFile and exits.
func fakeQEMU(t *testing.T, argsFile string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "qemu-system-x86_64")
	script := `#!/bin/sh
case "$1" in
--version|-version) echo "QEMU emulator version 11.1.4"; exit 0 ;;
esac
printf '%s\n' "$@" > '` + argsFile + `'
exit 1
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func testAccel(t *testing.T) {
	t.Run("ChooseAccel", func(t *testing.T) {
		cases := []struct {
			name             string
			usable, on       bool
			wantAcc, wantCPU string
		}{
			{name: "KVM usable, setting on", usable: true, on: true, wantAcc: "kvm", wantCPU: "host"},
			{name: "KVM usable, setting off", usable: true, on: false, wantAcc: "tcg", wantCPU: "max"},
			{name: "KVM not usable, setting on", usable: false, on: true, wantAcc: "tcg", wantCPU: "max"},
			{name: "KVM not usable, setting off", usable: false, on: false, wantAcc: "tcg", wantCPU: "max"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				acc, cpu := ChooseAccel(tc.usable, tc.on)
				if acc != tc.wantAcc || cpu != tc.wantCPU {
					t.Errorf("ChooseAccel(%v, %v) = %q, %q; want %q, %q", tc.usable, tc.on, acc, cpu, tc.wantAcc, tc.wantCPU)
				}
			})
		}
	})

	t.Run("start of a kvm VM with UseKVM(false)", func(t *testing.T) {
		fwDir := t.TempDir()
		code, vars := filepath.Join(fwDir, "OVMF_CODE.4m.fd"), filepath.Join(fwDir, "OVMF_VARS.4m.fd")
		for _, f := range []string{code, vars} {
			if err := os.WriteFile(f, []byte(filepath.Base(f)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		writeDescriptor(t, fwDir, descriptor{file: "60-edk2-ovmf-x86_64-4m.json", device: "flash", code: code, vars: vars,
			machines: []string{"pc-q35-*"}, features: []string{"acpi-s3"}})

		data := t.TempDir()
		argsFile := filepath.Join(t.TempDir(), "args")
		p, err := New(Options{DataDir: data, Tag: "hlabdev", FirmwareDir: fwDir, QEMU: fakeQEMU(t, argsFile)})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		var acc platform.Accelerator = p
		acc.UseKVM(false)

		d := baseDef() // vm.json says kvm/host
		vmDir := filepath.Join(data, "vms", d.Name)
		if err := os.MkdirAll(vmDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := WriteVMDef(vmDir, d); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(VarsPath(vmDir), []byte("vars"), 0o644); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// The stand-in exits at once, so the start itself fails; what counts
		// is the command line it was given and vm.json.
		_ = p.Power(ctx, d.Name, platform.PowerStart)

		b, err := os.ReadFile(argsFile)
		if err != nil {
			t.Fatalf("QEMU was not started: %v", err)
		}
		args := strings.Split(strings.TrimSpace(string(b)), "\n")
		if m := values(args, "-machine"); len(m) != 1 {
			t.Errorf("-machine %q; want once", m)
		} else if _, kv := props(m[0]); kv["accel"] != "tcg" {
			t.Errorf("-machine %q; want accel=tcg", m[0])
		}
		if c := values(args, "-cpu"); len(c) != 1 {
			t.Errorf("-cpu %q; want once", c)
		} else if model, _ := props(c[0]); model != "max" {
			t.Errorf("-cpu %q; want max", c[0])
		}

		got, err := ReadVMDef(vmDir)
		if err != nil {
			t.Fatal(err)
		}
		if got.Accel != "tcg" || got.CPU != "max" {
			t.Errorf("vm.json has %q/%q; want tcg/max", got.Accel, got.CPU)
		}
	})
}
