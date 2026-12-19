//go:build e2e && linux

// Package debpkg tests the Debian package of hlab inside one VM per image
// of SPEC "Debian family" (Debian 13 and Ubuntu 26.04): installation, the
// trust switch, the cloud with a server, an upgrade, the removal and the
// purge. It needs no dev
// cloud on the host, only QEMU with KVM, ssh, podman and the tools of
// tools/package.
package debpkg

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

// Deadlines of the package steps (E142).
const (
	updateTimeout = 2 * time.Minute
	removeTimeout = 3 * time.Minute
	buildTime     = 20 * time.Minute
)

// vmMemoryMiB is the memory of one VM (ARCHITECTURE "Package");
// memoryMarginMiB is what the host keeps beyond both VMs before they run
// at the same time.
const (
	vmMemoryMiB     = 8192
	memoryMarginMiB = 2048
)

// vmDiskSize is the overlay of one VM: the server of DEB-02 needs its disk
// beyond the default disk reserve of 50 GB (E150).
const vmDiskSize = "80G"

// image is one test image with the deadline of its first `apt install`
// (E142: Debian 190 s, Ubuntu 97 s).
type image struct {
	pkgvm.Image
	installTimeout time.Duration
}

// The images of SPEC "Debian family", in the order of the test.
var images = []image{
	{
		Image: pkgvm.Image{
			Name:    "debian-13",
			URL:     "https://cloud.debian.org/images/cloud/trixie/latest/debian-13-genericcloud-amd64.qcow2",
			SumsURL: "https://cloud.debian.org/images/cloud/trixie/latest/SHA512SUMS",
			Sum:     pkgvm.SHA512,
		},
		installTimeout: 6 * time.Minute,
	},
	{
		Image: pkgvm.Image{
			Name:    "ubuntu-26.04",
			URL:     "https://cloud-images.ubuntu.com/resolute/current/resolute-server-cloudimg-amd64.img",
			SumsURL: "https://cloud-images.ubuntu.com/resolute/current/SHA256SUMS",
			Sum:     pkgvm.SHA256,
		},
		installTimeout: 3 * time.Minute,
	},
}

var logged = pkgvm.Logged

// harness holds what TestMain prepares for every row.
var harness struct {
	root string // repository root
	dir  string // the run's temp folder: VMs, packages
}

// The VMs of the run by image name, prepared once each by testVM; TestMain
// kills every booted one.
var (
	vmsMu sync.Mutex
	vms   = map[string]*vmSlot{}
)

type vmSlot struct {
	once sync.Once
	vm   *vm
	err  error
}

// The packages of the run, built once while the first VM boots.
var (
	buildOnce sync.Once
	buildDone = make(chan struct{})
	built     map[string]string // version -> .deb on the host
	buildErr  error
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "debpkg:", err)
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
	if err := pkgvm.CheckHost("podman", "task"); err != nil {
		return 1, err
	}
	harness.dir, err = pkgvm.WorkDir("debpkg")
	if err != nil {
		return 1, err
	}
	defer func() {
		vmsMu.Lock()
		for _, s := range vms {
			if s.vm != nil {
				s.vm.Kill()
			}
		}
		vmsMu.Unlock()
		if rerr := os.RemoveAll(harness.dir); rerr != nil && err == nil {
			err = rerr
		}
	}()
	return m.Run(), nil
}

// bothFit reports whether the host has the memory to run both VMs at once
// (MemAvailable of /proc/meminfo), with the amounts for the log.
func bothFit() (bool, string) {
	need := int64(len(images)*vmMemoryMiB + memoryMarginMiB)
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return false, fmt.Sprintf("reading /proc/meminfo: %v", err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemAvailable:" {
			kib, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return false, fmt.Sprintf("MemAvailable %q: %v", fields[1], err)
			}
			avail := kib / 1024
			return avail >= need, fmt.Sprintf("%d MiB available, %d MiB needed for both VMs", avail, need)
		}
	}
	return false, "/proc/meminfo names no MemAvailable"
}

// vm is the VM of one image with the once-steps of the package test.
type vm struct {
	*pkgvm.VM
	img  image
	pkgs map[string]string // version -> package file inside the VM

	installOnce sync.Once
	installOut  string
	installErr  error
	memberOnce  sync.Once
	memberErr   error
	removeOnce  sync.Once
	removeErr   error
}

// testVM returns the VM of img, booted with both packages copied into it.
// The packages are built while the VM boots; a failure fails every caller.
func testVM(t *testing.T, img image) *vm {
	t.Helper()
	vmsMu.Lock()
	s, ok := vms[img.Name]
	if !ok {
		s = &vmSlot{}
		vms[img.Name] = s
	}
	vmsMu.Unlock()
	s.once.Do(func() { s.err = prepare(img, s) })
	if s.err != nil {
		t.Fatalf("package test VM %s: %v", img.Name, s.err)
	}
	return s.vm
}

func prepare(img image, s *vmSlot) error {
	buildOnce.Do(func() {
		go func() {
			defer close(buildDone)
			built, buildErr = buildPackages()
		}()
	})
	booted, bootErr := pkgvm.Boot(pkgvm.Config{
		Image:     img.Image,
		Dir:       filepath.Join(harness.dir, img.Name),
		MemoryMiB: vmMemoryMiB,
		DiskSize:  vmDiskSize,
	})
	if booted != nil {
		vmsMu.Lock()
		s.vm = &vm{VM: booted, img: img} // killed by TestMain also when a later step fails
		vmsMu.Unlock()
	}
	<-buildDone
	if err := errors.Join(buildErr, bootErr); err != nil {
		return err
	}
	v := s.vm
	v.pkgs = map[string]string{}
	for version, file := range built {
		remote := "/home/" + userSudo + "/" + filepath.Base(file)
		if err := v.CopyTo(file, remote); err != nil {
			return err
		}
		v.pkgs[version] = remote
	}
	return nil
}

// buildPackages builds the frontend and both package versions with
// `tools/package -format deb` and returns their files by version.
func buildPackages() (map[string]string, error) {
	if r, err := pkgvm.Command(harness.root, buildTime, "task", "frontend:build"); err != nil {
		return nil, fmt.Errorf("task frontend:build: %v\n%s", err, r)
	}
	out := filepath.Join(harness.dir, "pkg")
	files := map[string]string{}
	for _, version := range []string{pkgOld, pkgNew} {
		if r, err := pkgvm.Command(harness.root, buildTime, "go", "run", "./tools/package", "-format", "deb", "-out", out, version); err != nil {
			return nil, fmt.Errorf("go run ./tools/package -format deb %s: %v\n%s", version, err, r)
		}
		file := filepath.Join(out, "hlab_"+version+"-1_amd64.deb")
		if _, err := os.Stat(file); err != nil {
			return nil, fmt.Errorf("tools/package -format deb %s: %w", version, err)
		}
		files[version] = file
	}
	return files, nil
}

// pkg is the path inside the VM of the package of version (pkgOld, pkgNew).
func (v *vm) pkg(version string) string {
	return v.pkgs[version]
}

// aptInstall installs the package of version with `apt install -y
// ./<file>` from the home of userSudo, without a terminal (E142).
func (v *vm) aptInstall(version string) (pkgvm.Result, error) {
	file := filepath.Base(v.pkg(version))
	r, err := v.Run(userSudo, v.img.installTimeout,
		"cd && sudo DEBIAN_FRONTEND=noninteractive apt install -y ./"+file)
	if err == nil && r.ExitCode != 0 {
		err = fmt.Errorf("exit %d", r.ExitCode)
	}
	if err != nil {
		return r, fmt.Errorf("apt install ./%s: %v\n%s", file, err, r)
	}
	return r, nil
}

// installed installs the package pkgOld once, after `apt-get update`, and
// returns the stdout of `apt install`, where the maintainer scripts'
// messages arrive (E145).
func (v *vm) installed(t *testing.T) string {
	t.Helper()
	v.installOnce.Do(func() {
		r, err := v.Run(userSudo, updateTimeout, "sudo DEBIAN_FRONTEND=noninteractive apt-get update")
		if err != nil || r.ExitCode != 0 {
			v.installErr = fmt.Errorf("apt-get update: %v\n%s", err, r)
			return
		}
		r, err = v.aptInstall(pkgOld)
		if err != nil {
			v.installErr = err
			return
		}
		v.installOut = r.Stdout
	})
	if v.installErr != nil {
		t.Fatal(v.installErr)
	}
	return v.installOut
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
// group and the cloud runs.
func (v *vm) cloudRunning(t *testing.T) {
	t.Helper()
	v.memberAdded(t)
	v.CloudRunning(t)
}

// caFile is where the test keeps the exported hlab CA inside the VM; the
// name avoids "hlab" so the purge check does not find it.
const caFile = "/tmp/cloud-ca.pem"

// exportCA writes the CA of the running cloud to caFile, readable by
// every user.
func (v *vm) exportCA(t *testing.T) {
	t.Helper()
	v.Must(t, userMember, cmdTimeout, "rm -f "+caFile+" && hlab ca export "+caFile+" && chmod 644 "+caFile)
}

// bundle is the system's CA bundle of the Debian family.
const bundle = "/etc/ssl/certs/ca-certificates.crt"

// inBundle reports whether the certificate in caFile is one of the
// certificates of the bundle, compared by SHA-256 fingerprint.
func (v *vm) inBundle(t *testing.T) bool {
	t.Helper()
	r := v.Must(t, userSudo, cmdTimeout, `want=$(openssl x509 -noout -fingerprint -sha256 -in `+caFile+` | cut -d= -f2) && `+
		`d=$(mktemp -d) && `+
		`awk -v d="$d" '/-----BEGIN CERTIFICATE-----/{n++} n{print > (d "/" n ".pem")}' `+bundle+` && `+
		`for f in "$d"/*.pem; do openssl x509 -noout -fingerprint -sha256 -in "$f" | cut -d= -f2; done | grep -cxF "$want"; `+
		`rm -rf "$d"; true`)
	n, _ := strconv.Atoi(strings.TrimSpace(r.Stdout))
	return n > 0
}

// Stand-ins for the tray's per-user folders WebKitGTK writes (E113),
// relative to a home.
var trayFolders = []string{".cache/hlab-tray", ".local/share/hlab-tray"}

// removed removes the package once with `apt remove -y hlab`, with the
// cloud running, the CA trusted by userMember and exported to caFile, and
// the tray's per-user folders of userSudo and userMember created as
// stand-ins. Nothing after it may install the package again.
func (v *vm) removed(t *testing.T) {
	t.Helper()
	v.removeOnce.Do(func() {
		// Stays set when a step of the preparation ends the test.
		v.removeErr = fmt.Errorf("the removal step did not finish; see %s", t.Name())
		v.cloudRunning(t)
		if r, err := v.Run(userMember, cmdTimeout, "hlab ca trust on"); err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("hlab ca trust on: %v\n%s", err, r)
			return
		}
		v.exportCA(t)
		var mk strings.Builder
		for _, f := range trayFolders {
			fmt.Fprintf(&mk, "mkdir -p ~/%[1]s && echo stand-in > ~/%[1]s/stand-in && ", f)
		}
		mk.WriteString("true")
		for _, user := range []string{userSudo, userMember} {
			if r, err := v.Run(user, cmdTimeout, mk.String()); err != nil || r.ExitCode != 0 {
				v.removeErr = fmt.Errorf("tray folders of %s: %v\n%s", user, err, r)
				return
			}
		}
		r, err := v.Run(userSudo, removeTimeout, "sudo DEBIAN_FRONTEND=noninteractive apt remove -y hlab")
		if err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("apt remove hlab: %v\n%s", err, r)
			return
		}
		v.removeErr = nil
	})
	if v.removeErr != nil {
		t.Fatal(v.removeErr)
	}
}
