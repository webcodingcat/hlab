//go:build linux

package qemu

import (
	"path/filepath"
	"strings"
	"testing"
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

// TestQEMU: CommandLine builds the QEMU arguments of a VM from its vm.json.
func TestQEMU(t *testing.T) {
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
