package uninstall_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/uninstall"
)

// linuxRig is the host of the Linux cleanup: folders, unit, host network
// and hypervisor, every call recorded in order.
type linuxRig struct {
	mu    sync.Mutex
	calls []string

	paths      sysint.Paths
	runDir     string
	dataFolder string
	caPEM      []byte

	state        string // unit state
	override     string // content of the stop override when Stop was called; "-" when missing
	downErr      error
	trustPEM     []byte
	trustOn      bool
	vms          []string
	failingVM    string
	hvDataFolder string // data folder NewHypervisor got
}

func (r *linuxRig) add(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
}

func (r *linuxRig) Start(context.Context, ...string) error {
	r.add("Start")
	return nil
}

func (r *linuxRig) Stop(context.Context) error {
	b, err := os.ReadFile(filepath.Join(r.paths.State, "uninstall-stop"))
	r.mu.Lock()
	r.override = "-"
	if err == nil {
		r.override = strings.TrimSpace(string(b))
	}
	r.state = sysint.StateStopped
	r.mu.Unlock()
	r.add("Stop")
	return nil
}

func (r *linuxRig) State(context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state, nil
}

func (r *linuxRig) Down(context.Context) error {
	r.add("Down")
	return r.downErr
}

func (r *linuxRig) TrustCA(_ context.Context, pem []byte, on bool) error {
	r.add("TrustCA")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trustPEM, r.trustOn = slices.Clone(pem), on
	return nil
}

func (r *linuxRig) VMs(_ context.Context, prefix string) ([]string, error) {
	r.add("VMs")
	var out []string
	for _, v := range r.vms {
		if strings.HasPrefix(v, prefix) {
			out = append(out, v)
		}
	}
	return out, nil
}

func (r *linuxRig) DeleteVM(_ context.Context, name string) error {
	r.add("DeleteVM " + name)
	if name == r.failingVM {
		return fmt.Errorf("delete VM %s: QEMU does not end", name)
	}
	return nil
}

func (r *linuxRig) DeleteSwitch(_ context.Context, name string) error {
	r.add("DeleteSwitch " + name)
	return nil
}

func (r *linuxRig) index(call string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Index(r.calls, call)
}

// newLinuxRig creates config, state, logs, CA, run and data folders
// (the data folder outside the state folder) with a file each, and a
// unit in state.
func newLinuxRig(t *testing.T, state string) *linuxRig {
	t.Helper()
	root := t.TempDir()
	r := &linuxRig{
		paths: sysint.Paths{
			Config: filepath.Join(root, "etc", "hlab"),
			State:  filepath.Join(root, "var", "lib", "hlab"),
			Logs:   filepath.Join(root, "var", "log", "hlab"),
			CA:     filepath.Join(root, "var", "lib", "hlab", "ca"),
		},
		runDir:     filepath.Join(root, "run", "hlab"),
		dataFolder: filepath.Join(root, "srv", "hlab-data"),
		caPEM:      []byte("-----BEGIN CERTIFICATE-----\nZmFrZQ==\n-----END CERTIFICATE-----\n"),
		state:      state,
		vms:        []string{"hlab-appliance", "hlab-storage", "hlab-server-1", "hlabdev-server-1", "hlab-server-x", "ubuntu-desktop"},
	}
	toml := fmt.Sprintf("[storage]\ndata_folder = '%s'\n", r.dataFolder)
	mkLinuxFile(t, filepath.Join(r.paths.Config, "settings.toml"), toml)
	mkLinuxFile(t, filepath.Join(r.paths.State, "state.db"), "db")
	mkLinuxFile(t, filepath.Join(r.paths.Logs, "hlabd.log"), "log")
	mkLinuxFile(t, filepath.Join(r.paths.CA, "ca.pem"), string(r.caPEM))
	mkLinuxFile(t, filepath.Join(r.runDir, "hlab.sock"), "")
	mkLinuxFile(t, filepath.Join(r.dataFolder, "disks", "hlab-server-1.qcow2"), "disk")
	return r
}

func mkLinuxFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (r *linuxRig) options() uninstall.LinuxOptions {
	return uninstall.LinuxOptions{
		Paths:   r.paths,
		RunDir:  r.runDir,
		Tag:     "hlab",
		Service: r,
		Host:    r,
		NewHypervisor: func(dataFolder string) (uninstall.Hypervisor, error) {
			r.mu.Lock()
			r.hvDataFolder = dataFolder
			r.mu.Unlock()
			return r, nil
		},
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestUninstallLinux(t *testing.T) {
	ctx := context.Background()

	t.Run("LPKG_03", func(t *testing.T) {
		r := newLinuxRig(t, sysint.StateRunning)
		dataFolder, err := uninstall.RunLinux(ctx, r.options())
		if err != nil {
			t.Fatalf("RunLinux: %v", err)
		}
		if dataFolder != r.dataFolder || r.hvDataFolder != r.dataFolder {
			t.Errorf("data folder returned %q, given to NewHypervisor %q, want the one of settings.toml %q", dataFolder, r.hvDataFolder, r.dataFolder)
		}
		if r.override != "shutdown" {
			t.Errorf("stop override when the unit was stopped: %q, want \"shutdown\" (\"-\": no file)", r.override)
		}
		stop := r.index("Stop")
		if stop < 0 {
			t.Fatalf("the unit was not stopped (calls %q)", r.calls)
		}
		for _, call := range []string{"Down", "TrustCA", "DeleteVM hlab-appliance", "DeleteVM hlab-storage", "DeleteVM hlab-server-1", "DeleteSwitch hlab"} {
			if i := r.index(call); i < stop {
				t.Errorf("%s did not run after the unit was stopped (calls %q)", call, r.calls)
			}
		}
		if r.trustOn || !bytes.Equal(r.trustPEM, r.caPEM) {
			t.Errorf("TrustCA got on=%v with %q, want off with ca.pem %q", r.trustOn, r.trustPEM, r.caPEM)
		}
		for _, call := range r.calls {
			name, ok := strings.CutPrefix(call, "DeleteVM ")
			if ok && !slices.Contains([]string{"hlab-appliance", "hlab-storage", "hlab-server-1"}, name) {
				t.Errorf("VM %q of another profile or not of hlab was deleted", name)
			}
			if sw, ok := strings.CutPrefix(call, "DeleteSwitch "); ok && sw != "hlab" {
				t.Errorf("bridge %q deleted, want only %q", sw, "hlab")
			}
		}
		if pathExists(r.runDir) {
			t.Errorf("run folder %s still there", r.runDir)
		}
		for _, kept := range []string{
			filepath.Join(r.paths.Config, "settings.toml"),
			filepath.Join(r.paths.State, "state.db"),
			filepath.Join(r.paths.Logs, "hlabd.log"),
			filepath.Join(r.dataFolder, "disks", "hlab-server-1.qcow2"),
		} {
			if !pathExists(kept) {
				t.Errorf("%s was removed, want it kept", kept)
			}
		}

		t.Run("unit stopped", func(t *testing.T) {
			r := newLinuxRig(t, sysint.StateStopped)
			if _, err := uninstall.RunLinux(ctx, r.options()); err != nil {
				t.Fatalf("RunLinux: %v", err)
			}
			if pathExists(filepath.Join(r.paths.State, "uninstall-stop")) {
				t.Error("stop override written while the unit was stopped; the next start would read it")
			}
			if r.index("DeleteSwitch hlab") < 0 || pathExists(r.runDir) {
				t.Errorf("with the unit stopped the cleanup did not run (calls %q)", r.calls)
			}
		})

		t.Run("failing steps", func(t *testing.T) {
			r := newLinuxRig(t, sysint.StateRunning)
			r.downErr = errors.New("restore the resolver: link busy")
			r.failingVM = "hlab-server-1"
			_, err := uninstall.RunLinux(ctx, r.options())
			if err == nil {
				t.Fatal("RunLinux with a failing Down and an undeletable VM: no error")
			}
			for _, want := range []string{"link busy", "hlab-server-1"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not name %q", err, want)
				}
			}
			for _, call := range []string{"TrustCA", "DeleteVM hlab-appliance", "DeleteVM hlab-storage", "DeleteSwitch hlab"} {
				if r.index(call) < 0 {
					t.Errorf("after the failures %s did not run (calls %q)", call, r.calls)
				}
			}
			if pathExists(r.runDir) {
				t.Errorf("after the failures the run folder %s is still there", r.runDir)
			}
		})
	})

	t.Run("LPKG_04", func(t *testing.T) {
		t.Run("quoted data folder", func(t *testing.T) {
			p := sysint.Paths{Config: "/etc/hlab", State: "/var/lib/hlab", Logs: "/var/log/hlab"}
			got := uninstall.DeleteCommand(p, "/home/u/hlab data's;x")
			want := `sudo rm -rf /etc/hlab /var/lib/hlab /var/log/hlab ~/.cache/hlab-tray ~/.local/share/hlab-tray '/home/u/hlab data'\''s;x'`
			if got != want {
				t.Errorf("DeleteCommand = %q, want %q", got, want)
			}
		})
		p := sysint.Paths{Config: "/etc/hlab", State: "/var/lib/hlab", Logs: "/var/log/hlab"}
		for _, c := range []struct {
			name       string
			dataFolder string
			named      bool
		}{
			{"default", "/var/lib/hlab/data", false},
			{"data folder outside", "/var/lib/hlab-data", true},
			{"data folder inside", "/var/lib/hlab/vms/data", false},
		} {
			t.Run(c.name, func(t *testing.T) {
				cmd := uninstall.DeleteCommand(p, c.dataFolder)
				rest, ok := strings.CutPrefix(cmd, "sudo rm -rf ")
				if !ok || strings.Contains(cmd, "\n") {
					t.Fatalf("DeleteCommand = %q, want one line \"sudo rm -rf <paths>\"", cmd)
				}
				fields := strings.Fields(rest)
				for _, want := range []string{p.Config, p.State, p.Logs, "~/.cache/hlab-tray", "~/.local/share/hlab-tray"} {
					if !slices.Contains(fields, want) {
						t.Errorf("DeleteCommand = %q does not name %s", cmd, want)
					}
				}
				if got := slices.Contains(fields, c.dataFolder); got != c.named {
					t.Errorf("DeleteCommand = %q names the data folder %s: %v, want %v", cmd, c.dataFolder, got, c.named)
				}
				want := 5
				if c.named {
					want = 6
				}
				if len(fields) != want {
					t.Errorf("DeleteCommand = %q names %d paths, want %d", cmd, len(fields), want)
				}
			})
		}
	})

	t.Run("DEB_05", func(t *testing.T) {
		p := sysint.Paths{Config: "/etc/hlab", State: "/var/lib/hlab", Logs: "/var/log/hlab"}
		homes := []string{"/home/a", "/root", "/home/a", "relative/home", ""}
		base := []uninstall.PurgeEntry{
			{Op: "rm-rf", Path: p.Config},
			{Op: "rm-rf", Path: p.State},
			{Op: "rm-rf", Path: p.Logs},
			{Op: "rm-rf", Path: "/home/a/.cache/hlab-tray"},
			{Op: "rm-rf", Path: "/home/a/.local/share/hlab-tray"},
			{Op: "rm-rf", Path: "/root/.cache/hlab-tray"},
			{Op: "rm-rf", Path: "/root/.local/share/hlab-tray"},
		}
		outside := slices.Clone(base)
		for _, d := range []string{"disks", "volumes", "images", "isos", "cache", "appliance", "vms", "storage"} {
			outside = append(outside, uninstall.PurgeEntry{Op: "rm-rf", Path: "/srv/hlab-data/" + d})
		}
		outside = append(outside, uninstall.PurgeEntry{Op: "rmdir", Path: "/srv/hlab-data"})
		for _, c := range []struct {
			name       string
			dataFolder string
			want       []uninstall.PurgeEntry // nil: only checked for "/" and relative paths
		}{
			{"default", "/var/lib/hlab/data", base},
			{"data folder inside", "/var/lib/hlab/vms/data", base},
			{"data folder outside", "/srv/hlab-data", outside},
			{"relative data folder", "hlab-data", base},
			{"root data folder", "/", nil},
		} {
			t.Run(c.name, func(t *testing.T) {
				got := uninstall.PurgeList(p, c.dataFolder, homes)
				for _, e := range got {
					if e.Path == "/" || !path.IsAbs(e.Path) {
						t.Errorf("PurgeList(%q) has the entry %+v", c.dataFolder, e)
					}
				}
				if c.want != nil {
					key := func(e uninstall.PurgeEntry) string { return e.Op + " " + e.Path }
					gotKeys := make([]string, 0, len(got))
					for _, e := range got {
						gotKeys = append(gotKeys, key(e))
					}
					wantKeys := make([]string, 0, len(c.want))
					for _, e := range c.want {
						wantKeys = append(wantKeys, key(e))
					}
					slices.Sort(gotKeys)
					slices.Sort(wantKeys)
					if !slices.Equal(gotKeys, wantKeys) {
						t.Errorf("PurgeList(%q) =\n%s\nwant\n%s", c.dataFolder, strings.Join(gotKeys, "\n"), strings.Join(wantKeys, "\n"))
					}
				}

				file := filepath.Join(t.TempDir(), "purge-paths")
				if err := uninstall.WritePurgeList(file, got); err != nil {
					t.Fatalf("WritePurgeList: %v", err)
				}
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				var want strings.Builder
				for _, e := range got {
					fmt.Fprintf(&want, "%s %s\n", e.Op, e.Path)
				}
				if string(b) != want.String() {
					t.Errorf("purge list file =\n%s\nwant\n%s", b, want.String())
				}
			})
		}
	})
}
