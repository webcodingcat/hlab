//go:build e2e && linux

package e2e

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
)

// initTools finds the binaries and tools of the Linux host and refuses to
// run as root.
func initTools() error {
	if os.Geteuid() == 0 {
		return errors.New("the end-to-end tests must run without elevated rights; start them as your user")
	}
	harness.hlab = filepath.Join(harness.root, "bin", "hlab")
	var err error
	if harness.ssh, err = exec.LookPath("ssh"); err != nil {
		return fmt.Errorf("ssh not found on PATH: %w", err)
	}
	if harness.sshKeygen, err = exec.LookPath("ssh-keygen"); err != nil {
		return fmt.Errorf("ssh-keygen not found on PATH: %w", err)
	}
	return nil
}

// systemctlShow returns one property of a unit; "" when systemd has no
// such unit loaded.
func systemctlShow(unit, property string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", property, "--value", unit).Output()
	if err != nil {
		return "", fmt.Errorf("systemctl show %s: %w", unit, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// guardProfiles refuses to run while the release cloud is active and
// unless the dev unit is the one of this working copy.
func guardProfiles() error {
	active, err := systemctlShow(releaseService+".service", "ActiveState")
	if err != nil {
		return err
	}
	if active == "active" || active == "activating" {
		return fmt.Errorf("the release cloud (unit %s.service) is %s; stop it before running the end-to-end tests", releaseService, active)
	}
	load, err := systemctlShow(devService+".service", "LoadState")
	if err != nil {
		return err
	}
	if load != "loaded" {
		return fmt.Errorf("unit %s.service is not installed; run sudo scripts/dev-setup.sh once", devService)
	}
	execStart, err := systemctlShow(devService+".service", "ExecStart")
	if err != nil {
		return err
	}
	want := filepath.Join(harness.root, "bin", "hlabd")
	if !strings.Contains(execStart, "path="+want+" ;") && !strings.Contains(execStart, "path="+want+";") {
		return fmt.Errorf("unit %s.service runs %q, not %q of this working copy; run sudo scripts/dev-setup.sh from this working copy", devService, execStart, want)
	}
	return nil
}

// platformTeardown has nothing to remove on Linux (no WSL folder).
func platformTeardown() error { return nil }

// linuxStateDir is the state folder of the dev profile; each VM has its
// definition in vms/<name>/vm.json there.
const linuxStateDir = "/var/lib/" + devService

// linuxSettingsPath is settings.toml of the dev profile.
const linuxSettingsPath = "/etc/" + devService + "/settings.toml"

// linuxSettings is what the tests read of the dev settings.
type linuxSettings struct {
	Cloud struct {
		StopBehaviour string `toml:"stop_behaviour"`
	} `toml:"cloud"`
	Storage struct {
		DataFolder string `toml:"data_folder"`
	} `toml:"storage"`
}

// readLinuxSettings decodes the dev settings; a missing file gives the
// zero value (every setting at its default).
func readLinuxSettings() (linuxSettings, error) {
	var s linuxSettings
	b, err := os.ReadFile(linuxSettingsPath)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if _, err := toml.Decode(string(b), &s); err != nil {
		return s, fmt.Errorf("%s: %w", linuxSettingsPath, err)
	}
	return s, nil
}

// vmName is the QEMU VM name of a server in the dev profile.
func vmName(id int64) string {
	return fmt.Sprintf("%s-server-%d", vmPrefix, id)
}

// vmJSON is what the tests read of a VM definition.
type vmJSON struct {
	Disks []struct {
		LUN  int
		Path string
	}
	DVDs      map[int]string
	BootOrder []struct {
		Kind string
		Slot int
	}
}

func vmJSONPath(name string) string {
	return filepath.Join(linuxStateDir, "vms", name, "vm.json")
}

func readVMJSON(name string) (vmJSON, error) {
	var d vmJSON
	b, err := os.ReadFile(vmJSONPath(name))
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return d, fmt.Errorf("%s: %w", vmJSONPath(name), err)
	}
	return d, nil
}

// vhd is a disk of a VM. VhdType is "Dynamic" for a qcow2 file whose
// allocated size is below its virtual size, "Fixed" for a fully allocated
// qcow2 file and "not qcow2" otherwise.
type vhd struct {
	Path    string
	VhdType string
}

func vmDisks(name string) ([]vhd, error) {
	d, err := readVMJSON(name)
	if err != nil {
		return nil, err
	}
	var disks []vhd
	for _, dd := range d.Disks {
		typ, err := qcow2Type(dd.Path)
		if err != nil {
			return nil, err
		}
		disks = append(disks, vhd{Path: dd.Path, VhdType: typ})
	}
	return disks, nil
}

// qcow2Type recognises a qcow2 file by its magic and compares the virtual
// size of its header with the blocks the file takes on disk.
func qcow2Type(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 32)
	if _, err := f.ReadAt(head, 0); err != nil {
		return "", fmt.Errorf("header of %s: %w", path, err)
	}
	if string(head[:4]) != "QFI\xfb" {
		return "not qcow2", nil
	}
	virtual := binary.BigEndian.Uint64(head[24:32])
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("no block count for %s", path)
	}
	if uint64(st.Blocks)*512 < virtual {
		return "Dynamic", nil
	}
	return "Fixed", nil
}

// vmExists reports whether the VM's definition exists or a QEMU process of
// exactly this name runs in the dev unit's control group.
func vmExists(name string) (bool, error) {
	_, err := os.Stat(vmJSONPath(name))
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	pids, err := unitPIDs()
	if err != nil {
		return false, err
	}
	procs, err := qemuProcesses(pids)
	if err != nil {
		return false, err
	}
	for _, args := range procs {
		if i := slices.Index(args, "-name"); i >= 0 && i+1 < len(args) && args[i+1] == name {
			return true, nil
		}
	}
	return false, nil
}

// dataFolder is storage.data_folder of the dev settings, or its default.
func dataFolder() string {
	if s, err := readLinuxSettings(); err == nil && s.Storage.DataFolder != "" {
		return s.Storage.DataFolder
	}
	return filepath.Join(linuxStateDir, "data")
}

// within reports whether path lies inside dir.
func within(path, dir string) bool {
	return strings.HasPrefix(filepath.Clean(path), filepath.Clean(dir)+string(filepath.Separator))
}

// bootDevice is the first boot device of a VM.
type bootDevice struct {
	DVD  bool
	Slot int // LUN or DVD slot
	Path string
}

// firstBootDevice reads the first entry of the boot order of the VM's
// definition and the file in that slot.
func firstBootDevice(vm string) (bootDevice, error) {
	d, err := readVMJSON(vm)
	if err != nil {
		return bootDevice{}, err
	}
	if len(d.BootOrder) == 0 {
		return bootDevice{}, fmt.Errorf("%s has no boot order", vmJSONPath(vm))
	}
	first := d.BootOrder[0]
	b := bootDevice{DVD: first.Kind == "dvd", Slot: first.Slot}
	if b.DVD {
		b.Path = d.DVDs[first.Slot]
		return b, nil
	}
	for _, dd := range d.Disks {
		if dd.LUN == first.Slot {
			b.Path = dd.Path
		}
	}
	return b, nil
}

// askpassScript is the name and content of the script that prints the
// password from the environment of the one ssh process.
func askpassScript() (string, string) {
	return "askpass.sh", "#!/bin/sh\nprintf '%s\\n' \"$HLAB_E2E_PASSWORD\"\n"
}
