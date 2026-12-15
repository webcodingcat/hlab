//go:build linux

package qemu

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// descriptor is one firmware descriptor file as edk2-ovmf ships it in
// /usr/share/qemu/firmware/, with its firmware files in the test's folder.
type descriptor struct {
	file     string
	device   string // "flash" or "memory"
	code     string // executable (flash) or filename (memory)
	vars     string // nvram-template (flash only)
	machines []string
	features []string
}

func writeDescriptor(t *testing.T, dir string, d descriptor) {
	t.Helper()
	mapping := map[string]any{"device": d.device}
	if d.device == "flash" {
		mapping["executable"] = map[string]any{"filename": d.code, "format": "raw"}
		mapping["nvram-template"] = map[string]any{"filename": d.vars, "format": "raw"}
	} else {
		mapping["filename"] = d.code
	}
	features := d.features
	if features == nil {
		features = []string{}
	}
	doc := map[string]any{
		"description":     d.file,
		"interface-types": []string{"uefi"},
		"mapping":         mapping,
		"targets":         []any{map[string]any{"architecture": "x86_64", "machines": d.machines}},
		"features":        features,
		"tags":            []string{},
	}
	b, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, d.file), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFirmware: FindFirmware picks the plain x86_64 q35 UEFI flash firmware
// from the descriptors and refuses Secure Boot, ia32 and microvm builds.
func TestFirmware(t *testing.T) {
	t.Run("LHOST_03", func(t *testing.T) {
		// The firmware files live in one folder; every descriptor points there.
		fwDir := t.TempDir()
		file := func(name string) string {
			p := filepath.Join(fwDir, name)
			if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
				t.Fatal(err)
			}
			return p
		}
		code, vars := file("OVMF_CODE.4m.fd"), file("OVMF_VARS.4m.fd")
		secCode := file("OVMF_CODE.secboot.4m.fd")
		code70 := file("OVMF_CODE.other.4m.fd")
		ia32Code, ia32SecCode, ia32Vars := file("IA32_CODE.4m.fd"), file("IA32_CODE.secboot.4m.fd"), file("IA32_VARS.4m.fd")
		microvm := file("MICROVM.4m.fd")
		smm := []string{"acpi-s3", "acpi-s4", "amd-sev", "requires-smm", "secure-boot", "verbose-dynamic"}

		secure := descriptor{file: "50-edk2-ovmf-x86_64-secure-4m.json", device: "flash", code: secCode, vars: vars,
			machines: []string{"pc-q35-*"}, features: smm}
		micro := descriptor{file: "60-edk2-ovmf-microvm-4m.json", device: "memory", code: microvm,
			machines: []string{"microvm"}}
		plain := descriptor{file: "60-edk2-ovmf-x86_64-4m.json", device: "flash", code: code, vars: vars,
			machines: []string{"pc-i440fx-*", "pc-q35-*"}, features: []string{"acpi-s3", "acpi-s4", "amd-sev", "verbose-dynamic"}}
		later := descriptor{file: "70-other-x86_64.json", device: "flash", code: code70, vars: vars,
			machines: []string{"pc-q35-*"}, features: []string{"acpi-s3"}}
		ia32Secure := descriptor{file: "80-edk2-ovmf-ia32-on-x86_64-secure-4m.json", device: "flash", code: ia32SecCode, vars: ia32Vars,
			machines: []string{"pc-q35-*"}, features: []string{"acpi-s3", "acpi-s4", "requires-smm", "secure-boot", "verbose-dynamic"}}
		ia32 := descriptor{file: "81-edk2-ovmf-ia32-on-x86_64-4m.json", device: "flash", code: ia32Code, vars: ia32Vars,
			machines: []string{"pc-i440fx-*", "pc-q35-*"}, features: []string{"acpi-s3", "acpi-s4", "verbose-dynamic"}}

		cases := []struct {
			name    string
			files   []descriptor
			missing bool // the folder does not exist
			want    *Firmware
		}{
			{name: "edk2-ovmf folder", files: []descriptor{secure, micro, plain, later, ia32Secure, ia32},
				want: &Firmware{Descriptor: plain.file, Code: code, VarsTemplate: vars}},
			{name: "only Secure Boot", files: []descriptor{secure}},
			{name: "only ia32", files: []descriptor{ia32Secure, ia32}},
			{name: "only microvm", files: []descriptor{micro}},
			{name: "empty folder"},
			{name: "missing folder", missing: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "firmware")
				if !tc.missing {
					if err := os.Mkdir(dir, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				for _, d := range tc.files {
					writeDescriptor(t, dir, d)
				}
				fw, err := FindFirmware(dir)
				if tc.want == nil {
					if !errors.Is(err, ErrNoFirmware) {
						t.Fatalf("FindFirmware = %+v, %v; want ErrNoFirmware", fw, err)
					}
					if !strings.Contains(err.Error(), "edk2-ovmf") {
						t.Fatalf("FindFirmware error %q does not name edk2-ovmf", err)
					}
					return
				}
				if err != nil {
					t.Fatalf("FindFirmware: %v", err)
				}
				if filepath.Base(fw.Descriptor) != tc.want.Descriptor || fw.Code != tc.want.Code || fw.VarsTemplate != tc.want.VarsTemplate {
					t.Fatalf("FindFirmware = %+v; want descriptor %s, code %s, vars %s",
						fw, tc.want.Descriptor, tc.want.Code, tc.want.VarsTemplate)
				}
			})
		}
	})
}
