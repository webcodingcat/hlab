//go:build e2e && linux

// Package archpkg tests the Arch package of hlab inside one Arch Linux VM:
// installation, use by a group member and by a sudo user, an upgrade, the
// removal and the printed delete command. It needs no dev cloud on the
// host, only QEMU with KVM, ssh, makepkg or podman and the tools of tools/package.
package archpkg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/test/pkgvm"
)

// The two package versions the test builds: the first is installed, the
// second installed over it.
const (
	pkgOld = "0.0.1"
	pkgNew = "0.0.2"
)

// Users and deadlines of the shared harness.
const (
	userSudo    = pkgvm.UserSudo
	userMember  = pkgvm.UserMember
	cmdTimeout  = pkgvm.CmdTimeout
	stopTimeout = pkgvm.StopTimeout
)

// Deadlines of the package steps (E111).
const (
	installTimeout = 3 * time.Minute
	removeTimeout  = 3 * time.Minute
	buildTime      = 20 * time.Minute
)

// The Arch VM (E109 to E113).
var archImage = pkgvm.Image{
	Name:    "arch",
	URL:     "https://geo.mirror.pkgbuild.com/images/latest/Arch-Linux-x86_64-cloudimg.qcow2",
	SumsURL: "https://geo.mirror.pkgbuild.com/images/latest/Arch-Linux-x86_64-cloudimg.qcow2.SHA256",
	Sum:     pkgvm.SHA256,
}

const vmMemoryMiB = 6144

var logged = pkgvm.Logged

// harness holds what TestMain prepares for every row.
var harness struct {
	root string // repository root
	dir  string // the run's temp folder: VM, packages
}

// The VM of the run, prepared once by testVM.
var (
	vmOnce sync.Once
	vmVal  *vm
	vmErr  error
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "archpkg:", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func run(m *testing.M) (code int, err error) {
	root, err := pkgvm.RepoRoot()
	if err != nil {
		return 1, err
	}
	harness.root = root
	if err := pkgvm.CheckHost("task"); err != nil {
		return 1, err
	}
	if err := pkgvm.CheckHost("makepkg"); err != nil {
		if err := pkgvm.CheckHost("podman"); err != nil {
			return 1, errors.New("neither makepkg nor podman found on PATH")
		}
	}
	harness.dir, err = pkgvm.WorkDir("archpkg")
	if err != nil {
		return 1, err
	}
	defer func() {
		if vmVal != nil {
			vmVal.Kill()
		}
		if rerr := os.RemoveAll(harness.dir); rerr != nil && err == nil {
			err = rerr
		}
	}()
	return m.Run(), nil
}

// vm is the run's Arch VM with the once-steps of the package test.
type vm struct {
	*pkgvm.VM
	pkgs map[string]string // version -> package file inside the VM

	installOnce sync.Once
	installOut  string
	installErr  error
	memberOnce  sync.Once
	memberErr   error
	removeOnce  sync.Once
	removeOut   string
	removeErr   error
}

// testVM returns the run's VM, booted with both packages copied into it.
// The packages are built while the VM boots; the first caller waits for
// both, a failure fails every caller.
func testVM(t *testing.T) *vm {
	t.Helper()
	vmOnce.Do(func() { vmVal, vmErr = prepare() })
	if vmErr != nil {
		t.Fatalf("package test VM: %v", vmErr)
	}
	return vmVal
}

func prepare() (*vm, error) {
	var (
		wg       sync.WaitGroup
		built    map[string]string
		buildErr error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		built, buildErr = buildPackages()
	}()
	booted, bootErr := pkgvm.Boot(pkgvm.Config{
		Image:     archImage,
		Dir:       filepath.Join(harness.dir, "vm"),
		MemoryMiB: vmMemoryMiB,
	})
	wg.Wait()
	if booted != nil {
		vmVal = &vm{VM: booted} // killed by TestMain also when a later step fails
	}
	if err := errors.Join(buildErr, bootErr); err != nil {
		return nil, err
	}
	v := vmVal
	v.pkgs = map[string]string{}
	for version, file := range built {
		remote := "/home/" + userSudo + "/" + filepath.Base(file)
		if err := v.CopyTo(file, remote); err != nil {
			return nil, err
		}
		v.pkgs[version] = remote
	}
	return v, nil
}

// buildPackages builds the frontend and both package versions with
// tools/package and returns their files by version.
func buildPackages() (map[string]string, error) {
	if r, err := pkgvm.Command(harness.root, buildTime, "task", "frontend:build"); err != nil {
		return nil, fmt.Errorf("task frontend:build: %v\n%s", err, r)
	}
	out := filepath.Join(harness.dir, "pkg")
	files := map[string]string{}
	for _, version := range []string{pkgOld, pkgNew} {
		if r, err := pkgvm.Command(harness.root, buildTime, "go", "run", "./tools/package", "-out", out, version); err != nil {
			return nil, fmt.Errorf("go run ./tools/package %s: %v\n%s", version, err, r)
		}
		file := filepath.Join(out, "hlab-"+version+"-1-x86_64.pkg.tar.zst")
		if _, err := os.Stat(file); err != nil {
			return nil, fmt.Errorf("tools/package %s: %w", version, err)
		}
		files[version] = file
	}
	return files, nil
}

// pkg is the path inside the VM of the package of version (pkgOld, pkgNew).
func (v *vm) pkg(version string) string {
	return v.pkgs[version]
}

// installed installs the package pkgOld once, after `pacman -Syu` (E110),
// and returns the output of `pacman -U`.
func (v *vm) installed(t *testing.T) string {
	t.Helper()
	v.installOnce.Do(func() {
		r, err := v.Run(userSudo, installTimeout, "sudo pacman -Syu --noconfirm")
		if err != nil || r.ExitCode != 0 {
			v.installErr = fmt.Errorf("pacman -Syu: %v\n%s", err, r)
			return
		}
		if err := v.rebootIfKernelGone(); err != nil {
			v.installErr = err
			return
		}
		r, err = v.Run(userSudo, installTimeout, "sudo pacman -U --noconfirm "+v.pkg(pkgOld))
		if err != nil || r.ExitCode != 0 {
			v.installErr = fmt.Errorf("pacman -U %s: %v\n%s", pkgOld, err, r)
			return
		}
		v.installOut = r.Output()
	})
	if v.installErr != nil {
		t.Fatal(v.installErr)
	}
	return v.installOut
}

// rebootIfKernelGone reboots the VM when `pacman -Syu` replaced the kernel:
// the modules of the running kernel are removed, so the bridge module of the
// cloud network could not load.
func (v *vm) rebootIfKernelGone() error {
	r, err := v.Run(userSudo, cmdTimeout, "test -d /usr/lib/modules/$(uname -r) || cat /proc/sys/kernel/random/boot_id")
	if err != nil {
		return fmt.Errorf("checking the kernel modules: %v\n%s", err, r)
	}
	oldID := strings.TrimSpace(r.Stdout)
	if r.ExitCode == 0 && oldID == "" {
		return nil
	}
	_, _ = v.Run(userSudo, cmdTimeout, "sudo systemctl reboot")
	return pkgvm.WaitFor(pkgvm.BootTimeout, 3*time.Second, func() (bool, error) {
		r, err := v.Run(userSudo, 20*time.Second, "cat /proc/sys/kernel/random/boot_id")
		if err != nil || r.ExitCode != 0 {
			return false, nil
		}
		id := strings.TrimSpace(r.Stdout)
		return id != "" && id != oldID, nil
	})
}

// memberAdded installs the package and adds userMember to the group hlab
// once; every later SSH login of userMember has the group.
func (v *vm) memberAdded(t *testing.T) {
	t.Helper()
	v.installed(t)
	v.memberOnce.Do(func() {
		v.memberErr = fmt.Errorf("adding %s to hlab did not finish; see %s", userMember, t.Name())
		r, err := v.Run(userSudo, cmdTimeout, "sudo usermod -aG hlab "+userMember)
		if err != nil || r.ExitCode != 0 {
			v.memberErr = fmt.Errorf("usermod -aG hlab %s: %v\n%s", userMember, err, r)
			return
		}
		v.memberErr = nil
	})
	if v.memberErr != nil {
		t.Fatal(v.memberErr)
	}
}

// cloudRunning makes sure the package is installed, userMember is in the
// group and the cloud runs, starting it with `hlab cloud start` as
// userMember when it does not.
func (v *vm) cloudRunning(t *testing.T) {
	t.Helper()
	v.memberAdded(t)
	v.CloudRunning(t)
}

// Stand-ins for the tray's per-user folders WebKitGTK writes (E113),
// relative to the home of userMember.
var trayFolders = []string{".cache/hlab-tray", ".local/share/hlab-tray"}

// removed removes the package once with `pacman -R`, with the cloud
// running, the CA trusted by userMember and the tray's per-user folders of
// userMember created as a stand-in, and returns the output of `pacman -R`.
// Nothing after it may install the package again.
func (v *vm) removed(t *testing.T) string {
	t.Helper()
	v.removeOnce.Do(func() {
		// Stays set when a step of the preparation ends the test.
		v.removeErr = fmt.Errorf("the removal step did not finish; see %s", t.Name())
		v.cloudRunning(t)
		if r, err := v.Run(userMember, cmdTimeout, "hlab ca trust on"); err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("hlab ca trust on: %v\n%s", err, r)
			return
		}
		var mk strings.Builder
		for _, f := range trayFolders {
			fmt.Fprintf(&mk, "mkdir -p ~/%[1]s && echo stand-in > ~/%[1]s/stand-in && ", f)
		}
		mk.WriteString("true")
		if r, err := v.Run(userMember, cmdTimeout, mk.String()); err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("tray folders: %v\n%s", err, r)
			return
		}
		r, err := v.Run(userSudo, removeTimeout, "sudo pacman -R --noconfirm hlab")
		if err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("pacman -R hlab: %v\n%s", err, r)
			return
		}
		v.removeOut, v.removeErr = r.Output(), nil
	})
	if v.removeErr != nil {
		t.Fatal(v.removeErr)
	}
	return v.removeOut
}
