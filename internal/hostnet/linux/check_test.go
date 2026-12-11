//go:build linux

package linux_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/hostnet/linux"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
	"github.com/webcodingcat/hlab/internal/profile"
)

func config() hostnet.Config {
	return hostnet.Config{
		PublicRange:   netip.MustParsePrefix("198.19.0.0/16"),
		HostAddr:      netip.MustParsePrefix("198.19.0.2/30"),
		ApplianceAddr: netip.MustParseAddr("198.19.0.1"),
		SwitchName:    profile.Current().Tag,
		BaseZones:     []string{"hetzner.internal", "19.198.in-addr.arpa"},
	}
}

// descriptor is a QEMU firmware descriptor (docs/interop/firmware.json).
type descriptor struct {
	arch      string   // target architecture; "" = x86_64
	machines  []string // nil = pc-q35-*
	iface     string   // interface type; "" = uefi
	features  []string
	noFiles   bool // the executable and nvram-template files are not created
	codeName  string
	varsName  string
	shortName string // file name of the descriptor
}

// writeDescriptor writes d into dir (and its firmware files into fwDir
// unless d.noFiles) and returns the descriptor's path.
func writeDescriptor(t *testing.T, dir, fwDir string, d descriptor) string {
	t.Helper()
	if d.arch == "" {
		d.arch = "x86_64"
	}
	if d.machines == nil {
		d.machines = []string{"pc-q35-*"}
	}
	if d.iface == "" {
		d.iface = "uefi"
	}
	code := filepath.Join(fwDir, d.codeName)
	vars := filepath.Join(fwDir, d.varsName)
	var mapping map[string]any
	if d.iface == "bios" {
		mapping = map[string]any{"device": "memory", "filename": code}
	} else {
		mapping = map[string]any{
			"device":         "flash",
			"mode":           "split",
			"executable":     map[string]any{"filename": code, "format": "raw"},
			"nvram-template": map[string]any{"filename": vars, "format": "raw"},
		}
	}
	features := d.features
	if features == nil {
		features = []string{}
	}
	doc := map[string]any{
		"description":     "test firmware " + d.shortName,
		"interface-types": []string{d.iface},
		"mapping":         mapping,
		"targets":         []any{map[string]any{"architecture": d.arch, "machines": d.machines}},
		"features":        features,
		"tags":            []string{},
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, d.shortName)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if !d.noFiles {
		for _, f := range []string{code, vars} {
			if err := os.WriteFile(f, []byte("firmware"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return path
}

// firmwareDir returns a temporary descriptor folder with one valid q35
// x86_64 UEFI descriptor.
func firmwareDir(t *testing.T) string {
	t.Helper()
	dir, fw := t.TempDir(), t.TempDir()
	writeDescriptor(t, dir, fw, descriptor{shortName: "60-ovmf.json", codeName: "OVMF_CODE.fd", varsName: "OVMF_VARS.fd"})
	return dir
}

func versionOutput(v string) []byte {
	return []byte("QEMU emulator version " + v + " (test build)\nCopyright (c) 2003-2024 Fabrice Bellard and the QEMU Project developers\n")
}

// options returns host facts with nothing wrong apart from the KVM device,
// a temporary regular file (the tests look only at their own codes).
func options(t *testing.T) linux.Options {
	t.Helper()
	kvm := filepath.Join(t.TempDir(), "kvm")
	if err := os.WriteFile(kvm, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	return linux.Options{
		StateDir:  t.TempDir(),
		KVMDevice: kvm,
		LookPath:  func(file string) (string, error) { return "/usr/bin/" + file, nil },
		Run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
			if filepath.Base(name) == "qemu-system-x86_64" {
				return versionOutput("8.2.2"), nil
			}
			return nil, nil
		},
		FirmwareDirs: []string{firmwareDir(t)},
		ResolvedDNS: func(context.Context) ([]linux.DNSServer, error) {
			return []linux.DNSServer{{IfIndex: 2, Addr: netip.MustParseAddr("192.168.1.1")}}, nil
		},
		OtherProfileRunning: func(context.Context) (bool, error) { return false, nil },
		HostPrefixes: func(context.Context) ([]linux.NamedPrefix, error) {
			return []linux.NamedPrefix{{Interface: "eth0", Prefix: netip.MustParsePrefix("192.168.1.20/24")}}, nil
		},
	}
}

// problems runs Check with o and returns the problems with one of codes.
func problems(t *testing.T, o linux.Options, codes ...string) []hostnet.Problem {
	t.Helper()
	var out []hostnet.Problem
	for _, p := range linux.New(o).Check(t.Context(), config()) {
		for _, c := range codes {
			if p.Code == c {
				out = append(out, p)
			}
		}
	}
	return out
}

// wantOne fails unless got is exactly one fatal problem of code whose
// message names every one of names.
func wantOne(t *testing.T, got []hostnet.Problem, code string, names ...string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("problems = %+v, want one fatal %s", got, code)
	}
	p := got[0]
	if p.Code != code || !p.Fatal {
		t.Errorf("problem %+v, want fatal %s", p, code)
	}
	for _, n := range names {
		if !strings.Contains(p.Message, n) {
			t.Errorf("message %q does not name %q", p.Message, n)
		}
	}
}

func TestHostNet(t *testing.T) {
	t.Run("LNX-07", func(t *testing.T) {
		t.Run("kvm", func(t *testing.T) {
			cases := []struct {
				name   string
				device func(o linux.Options) string
			}{
				{name: "device path missing", device: func(linux.Options) string {
					return filepath.Join(t.TempDir(), "no-kvm")
				}},
				{name: "file not answering as KVM", device: func(o linux.Options) string { return o.KVMDevice }},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					o := options(t)
					o.KVMDevice = tc.device(o)
					wantOne(t, problems(t, o, hostnet.ProblemKVMMissing), hostnet.ProblemKVMMissing, o.KVMDevice)
				})
			}
		})

		t.Run("qemu", func(t *testing.T) {
			cases := []struct {
				name    string
				missing string // program not on PATH
				version string // output of qemu-system-x86_64 --version
				code    string // "": no QEMU problem
				names   []string
			}{
				{name: "qemu-system-x86_64 not found", missing: "qemu-system-x86_64", version: "8.2.2",
					code: hostnet.ProblemQEMUMissing, names: []string{"qemu-system-x86_64"}},
				{name: "qemu-img not found", missing: "qemu-img", version: "8.2.2",
					code: hostnet.ProblemQEMUMissing, names: []string{"qemu-img"}},
				{name: "6.1.0", version: "6.1.0",
					code: hostnet.ProblemQEMUTooOld, names: []string{"6.1.0", "6.2"}},
				{name: "6.2.0", version: "6.2.0"},
				{name: "11.1.4", version: "11.1.4"},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					o := options(t)
					o.LookPath = func(file string) (string, error) {
						if file == tc.missing {
							return "", &exec.Error{Name: file, Err: exec.ErrNotFound}
						}
						return "/usr/bin/" + file, nil
					}
					o.Run = func(_ context.Context, name string, _ ...string) ([]byte, error) {
						if filepath.Base(name) == tc.missing {
							return nil, errors.New("executable file not found in $PATH")
						}
						if filepath.Base(name) == "qemu-system-x86_64" {
							return versionOutput(tc.version), nil
						}
						return nil, nil
					}
					got := problems(t, o, hostnet.ProblemQEMUMissing, hostnet.ProblemQEMUTooOld)
					if tc.code == "" {
						if len(got) != 0 {
							t.Fatalf("problems = %+v, want no QEMU problem", got)
						}
						return
					}
					wantOne(t, got, tc.code, tc.names...)
				})
			}
		})

		t.Run("firmware", func(t *testing.T) {
			cases := []struct {
				name        string
				descriptors []descriptor
				missing     bool
			}{
				{name: "empty folder", missing: true},
				{name: "only a BIOS descriptor", missing: true, descriptors: []descriptor{
					{shortName: "50-seabios.json", iface: "bios", codeName: "bios.bin", varsName: "unused", machines: []string{"pc-i440fx-*", "pc-q35-*"}},
				}},
				{name: "only an aarch64 UEFI descriptor", missing: true, descriptors: []descriptor{
					{shortName: "60-edk2-aarch64.json", arch: "aarch64", machines: []string{"virt-*"}, codeName: "AAVMF_CODE.fd", varsName: "AAVMF_VARS.fd"},
				}},
				{name: "q35 x86_64 UEFI descriptor with missing files", missing: true, descriptors: []descriptor{
					{shortName: "60-ovmf.json", noFiles: true, codeName: "OVMF_CODE.fd", varsName: "OVMF_VARS.fd"},
				}},
				{name: "valid q35 x86_64 UEFI descriptor", descriptors: []descriptor{
					{shortName: "60-ovmf.json", codeName: "OVMF_CODE.fd", varsName: "OVMF_VARS.fd"},
				}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir, fw := t.TempDir(), t.TempDir()
					for _, d := range tc.descriptors {
						writeDescriptor(t, dir, fw, d)
					}
					o := options(t)
					o.FirmwareDirs = []string{dir}
					got := problems(t, o, hostnet.ProblemFirmwareMissing)
					if !tc.missing {
						if len(got) != 0 {
							t.Fatalf("problems = %+v, want none", got)
						}
						return
					}
					wantOne(t, got, hostnet.ProblemFirmwareMissing, "OVMF")
				})
			}

			t.Run("enrolled keys first", func(t *testing.T) {
				dir, fw := t.TempDir(), t.TempDir()
				writeDescriptor(t, dir, fw, descriptor{shortName: "10-ovmf.json",
					codeName: "OVMF_CODE.fd", varsName: "OVMF_VARS.fd"})
				writeDescriptor(t, dir, fw, descriptor{shortName: "20-ovmf-secboot.json",
					features: []string{"secure-boot", "requires-smm"},
					codeName: "OVMF_CODE.secboot.fd", varsName: "OVMF_VARS.secboot.fd"})
				enrolled := writeDescriptor(t, dir, fw, descriptor{shortName: "30-ovmf-secboot-enrolled.json",
					features: []string{"secure-boot", "requires-smm", "enrolled-keys"},
					codeName: "OVMF_CODE.secboot.fd", varsName: "OVMF_VARS.enrolled.fd"})
				got, err := qemu.FindFirmware([]string{dir})
				if err != nil {
					t.Fatalf("FindFirmware: %v", err)
				}
				if got.Descriptor != enrolled || !got.EnrolledKeys || !got.SecureBoot {
					t.Errorf("FindFirmware = %+v, want the enrolled-keys descriptor %s", got, enrolled)
				}
			})
		})

		t.Run("name_server", func(t *testing.T) {
			cases := []struct {
				name    string
				servers []linux.DNSServer
				fatal   bool
			}{
				{name: "no server", fatal: true},
				{name: "only loopback and link-local", fatal: true, servers: []linux.DNSServer{
					{Addr: netip.MustParseAddr("127.0.0.53")},
					{Addr: netip.MustParseAddr("::1")},
					{IfIndex: 2, Addr: netip.MustParseAddr("fe80::1")},
				}},
				{name: "one usable server", servers: []linux.DNSServer{
					{Addr: netip.MustParseAddr("127.0.0.53")},
					{IfIndex: 2, Addr: netip.MustParseAddr("192.168.1.1")},
				}},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					o := options(t)
					o.ResolvedDNS = func(context.Context) ([]linux.DNSServer, error) { return tc.servers, nil }
					got := problems(t, o, hostnet.ProblemDNSNoUpstream)
					if !tc.fatal {
						if len(got) != 0 {
							t.Fatalf("problems = %+v, want none", got)
						}
						return
					}
					wantOne(t, got, hostnet.ProblemDNSNoUpstream)
				})
			}
		})
	})

	t.Run("HOST-02", func(t *testing.T) {
		cases := []struct {
			name   string
			prefix linux.NamedPrefix
			names  []string // what the message names; nil: no collision
		}{
			{name: "address inside the range",
				prefix: linux.NamedPrefix{Interface: "eth1", Prefix: netip.MustParsePrefix("198.19.5.10/24")},
				names:  []string{"eth1"}},
			{name: "address network containing the range",
				prefix: linux.NamedPrefix{Interface: "tun0", Prefix: netip.MustParsePrefix("198.18.0.1/15")},
				names:  []string{"tun0"}},
			{name: "route into the range",
				prefix: linux.NamedPrefix{Interface: "wg0", Route: true, Prefix: netip.MustParsePrefix("198.19.128.0/17")},
				names:  []string{"wg0"}},
			{name: "default route",
				prefix: linux.NamedPrefix{Interface: "eth0", Route: true, Prefix: netip.MustParsePrefix("0.0.0.0/0")}},
			{name: "non-overlapping prefix",
				prefix: linux.NamedPrefix{Interface: "eth0", Prefix: netip.MustParsePrefix("198.20.0.0/16")}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				o := options(t)
				o.HostPrefixes = func(context.Context) ([]linux.NamedPrefix, error) {
					return []linux.NamedPrefix{tc.prefix}, nil
				}
				got := problems(t, o, hostnet.ProblemRangeCollision)
				if tc.names == nil {
					if len(got) != 0 {
						t.Fatalf("problems = %+v, want none", got)
					}
					return
				}
				wantOne(t, got, hostnet.ProblemRangeCollision, tc.names...)
			})
		}
	})

	t.Run("LIFE-10", func(t *testing.T) {
		unit := profile.Other().ServiceName + ".service"
		for _, running := range []bool{true, false} {
			o := options(t)
			o.OtherProfileRunning = func(context.Context) (bool, error) { return running, nil }
			got := problems(t, o, hostnet.ProblemOtherInstanceRunning)
			if !running {
				if len(got) != 0 {
					t.Errorf("other profile stopped: got problems %+v", got)
				}
				continue
			}
			wantOne(t, got, hostnet.ProblemOtherInstanceRunning, unit)
		}
	})
}
