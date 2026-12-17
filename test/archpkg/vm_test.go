//go:build e2e && linux

// Package archpkg tests the Arch package of hlab inside one Arch Linux VM:
// installation, use by a group member and by a sudo user, an upgrade, the
// removal and the printed delete command. It needs no dev cloud on the
// host, only QEMU with KVM, ssh, makepkg and the tools of tools/package.
package archpkg

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/cidata"
)

// The two package versions the test builds: the first is installed, the
// second installed over it.
const (
	pkgOld = "0.0.1"
	pkgNew = "0.0.2"
)

// Users of the VM: userSudo may use sudo without a password and is not in
// the group hlab; userMember is added to hlab by memberAdded and has no sudo.
const (
	userSudo   = "t"
	userMember = "u"
)

// Deadlines of the steps (E111); each SSH command has one of its own.
const (
	bootTimeout       = 3 * time.Minute
	installTimeout    = 3 * time.Minute
	firstStartTimeout = 10 * time.Minute
	startTimeout      = 5 * time.Minute
	stopTimeout       = time.Minute
	removeTimeout     = 3 * time.Minute
	cmdTimeout        = time.Minute
)

// The VM (E109 to E113).
const (
	imageName    = "Arch-Linux-x86_64-cloudimg.qcow2"
	imageURL     = "https://geo.mirror.pkgbuild.com/images/latest/" + imageName
	imageMaxAge  = 7 * 24 * time.Hour
	overlaySize  = "20G"
	vmCPUs       = "4"
	vmMemoryMiB  = "6144"
	vmMAC        = "52:54:00:4c:50:4b"
	downloadTime = 20 * time.Minute
	buildTime    = 20 * time.Minute
)

// readyMarker is what cloud-init's runcmd writes to the serial console when
// the guest is configured; user-data computes it, so the echo of the
// command itself never matches.
const readyMarker = "HLAB-ARCHPKG-READY-42"

// harness holds what TestMain prepares for every row.
var harness struct {
	root string // repository root
	dir  string // the run's temp folder: key, seed, overlay, packages, logs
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
	root, err := repoRoot()
	if err != nil {
		return 1, err
	}
	harness.root = root
	for _, tool := range []string{"qemu-system-x86_64", "qemu-img", "ssh", "scp", "ssh-keygen", "makepkg", "task"} {
		if _, err := exec.LookPath(tool); err != nil {
			return 1, fmt.Errorf("%s is needed on the host: %w", tool, err)
		}
	}
	if _, err := os.Stat("/dev/kvm"); err != nil {
		return 1, fmt.Errorf("KVM is needed on the host: %w", err)
	}
	// The overlay grows to several GiB; /tmp is often tmpfs, so it lives
	// in the user cache folder next to the cached image.
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		return 1, err
	}
	if err = os.MkdirAll(filepath.Join(cacheRoot, "hlab-e2e"), 0o755); err != nil {
		return 1, err
	}
	harness.dir, err = os.MkdirTemp(filepath.Join(cacheRoot, "hlab-e2e"), "archpkg-")
	if err != nil {
		return 1, err
	}
	defer func() {
		if vmVal != nil {
			vmVal.kill()
		}
		if rerr := os.RemoveAll(harness.dir); rerr != nil && err == nil {
			err = rerr
		}
	}()
	return m.Run(), nil
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repository root (go.mod) not found")
		}
		dir = parent
	}
}

// logged logs a row's start, end and elapsed time.
func logged(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		start := time.Now()
		t.Logf("%s start %s", t.Name(), start.Format(time.RFC3339))
		t.Cleanup(func() {
			end := time.Now()
			t.Logf("%s end %s after %s", t.Name(), end.Format(time.RFC3339), end.Sub(start).Round(time.Second))
		})
		f(t)
	}
}

// result is the outcome of one external command.
type result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

func (r result) String() string {
	return fmt.Sprintf("exit %d\nstdout: %s\nstderr: %s", r.ExitCode, r.Stdout, r.Stderr)
}

// Output is stdout and stderr together, as a user sees them.
func (r result) Output() string {
	return r.Stdout + r.Stderr
}

// command runs a program on the host with no input; the deadline ends a
// hanging command.
func command(timeout time.Duration, name string, args ...string) (result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = harness.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	r := result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: -1}
	if cmd.ProcessState != nil {
		r.ExitCode = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		return r, fmt.Errorf("%s did not finish within %s", filepath.Base(name), timeout)
	}
	return r, err
}

// waitFor polls cond until it is true, it fails, or the deadline passes.
func waitFor(timeout, interval time.Duration, cond func() (bool, error)) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		ok, err := cond()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("condition not met within %s", timeout)
		}
		<-ticker.C
	}
}

// vm is the run's Arch VM.
type vm struct {
	proc    *exec.Cmd
	port    int
	key     string
	serial  string
	pkgs    map[string]string // version -> package file inside the VM
	mu      sync.Mutex
	running bool // the cloud was seen running at least once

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
	v, bootErr := boot()
	wg.Wait()
	if v != nil {
		vmVal = v // killed by TestMain also when a later step fails
	}
	if err := errors.Join(buildErr, bootErr); err != nil {
		return nil, err
	}
	v.pkgs = map[string]string{}
	for version, file := range built {
		remote := "/home/" + userSudo + "/" + filepath.Base(file)
		if err := v.copyTo(file, remote); err != nil {
			return nil, err
		}
		v.pkgs[version] = remote
	}
	return v, nil
}

// buildPackages builds the frontend and both package versions with
// tools/package and returns their files by version.
func buildPackages() (map[string]string, error) {
	if r, err := command(buildTime, "task", "frontend:build"); err != nil {
		return nil, fmt.Errorf("task frontend:build: %v\n%s", err, r)
	}
	out := filepath.Join(harness.dir, "pkg")
	files := map[string]string{}
	for _, version := range []string{pkgOld, pkgNew} {
		if r, err := command(buildTime, "go", "run", "./tools/package", "-out", out, version); err != nil {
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

// boot starts the VM on an overlay of the cached image with a cidata seed
// and waits until cloud-init has finished and SSH answers. A VM that was
// started is returned also on error, so it can be killed.
func boot() (*vm, error) {
	image, err := cachedImage()
	if err != nil {
		return nil, err
	}
	v := &vm{
		key:    filepath.Join(harness.dir, "id_ed25519"),
		serial: filepath.Join(harness.dir, "serial.log"),
	}
	if r, err := command(cmdTimeout, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "hlab-archpkg", "-f", v.key); err != nil {
		return nil, fmt.Errorf("ssh-keygen: %v\n%s", err, r)
	}
	pub, err := os.ReadFile(v.key + ".pub")
	if err != nil {
		return nil, err
	}
	seed := filepath.Join(harness.dir, "seed.iso")
	if err := cidata.BuildFile(cidata.Seed{
		InstanceID: "archpkg-vm",
		UserData:   userData(strings.TrimSpace(string(pub))),
		Interfaces: []cidata.Interface{{MAC: vmMAC, DHCP4: true}},
		NoOnLink:   true,
	}, seed); err != nil {
		return nil, err
	}
	overlay := filepath.Join(harness.dir, "overlay.qcow2")
	if r, err := command(cmdTimeout, "qemu-img", "create", "-q", "-f", "qcow2", "-b", image, "-F", "qcow2", overlay, overlaySize); err != nil {
		return nil, fmt.Errorf("qemu-img create: %v\n%s", err, r)
	}
	v.port, err = freePort()
	if err != nil {
		return nil, err
	}
	qemuLog, err := os.Create(filepath.Join(harness.dir, "qemu.log"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = qemuLog.Close() }()
	// SeaBIOS (no firmware drive), as hlab boots its own VMs (E109).
	v.proc = exec.Command("qemu-system-x86_64",
		"-machine", "q35", "-accel", "kvm", "-cpu", "host",
		"-smp", vmCPUs, "-m", vmMemoryMiB,
		"-display", "none", "-monitor", "none",
		"-drive", "file="+overlay+",if=virtio,discard=unmap",
		"-drive", "file="+seed+",if=virtio,format=raw,readonly=on",
		"-netdev", fmt.Sprintf("user,id=n0,hostfwd=tcp:127.0.0.1:%d-:22", v.port),
		"-device", "virtio-net-pci,netdev=n0,mac="+vmMAC,
		"-serial", "file:"+v.serial)
	v.proc.Stdout = qemuLog
	v.proc.Stderr = qemuLog
	// The VM dies with the test binary, also when a timeout panics.
	v.proc.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := v.proc.Start(); err != nil {
		return nil, fmt.Errorf("qemu-system-x86_64: %w", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = v.proc.Wait()
		close(exited)
	}()

	start := time.Now()
	err = waitFor(bootTimeout, 2*time.Second, func() (bool, error) {
		select {
		case <-exited:
			b, _ := os.ReadFile(filepath.Join(harness.dir, "qemu.log"))
			return false, fmt.Errorf("qemu exited: %s", b)
		default:
		}
		b, err := os.ReadFile(v.serial)
		if err != nil {
			return false, nil
		}
		return bytes.Contains(b, []byte(readyMarker)), nil
	})
	if err != nil {
		return v, fmt.Errorf("VM boot: %w\nserial console:\n%s", err, v.serialTail())
	}
	left := bootTimeout - time.Since(start)
	if left < 30*time.Second {
		left = 30 * time.Second
	}
	var last result
	err = waitFor(left, 2*time.Second, func() (bool, error) {
		r, err := v.run(userSudo, 30*time.Second, "true")
		last = r
		return err == nil && r.ExitCode == 0, nil
	})
	if err != nil {
		return v, fmt.Errorf("SSH into the VM: %w\n%s", err, last)
	}
	return v, nil
}

// userData creates the users of the VM and writes readyMarker to the
// serial console at the end of cloud-init.
func userData(pub string) string {
	return fmt.Sprintf(`#cloud-config
hostname: pkgvm
users:
  - name: %[1]s
    shell: /bin/bash
    lock_passwd: true
    sudo: "ALL=(ALL) NOPASSWD:ALL"
    ssh_authorized_keys: [%[3]q]
  - name: %[2]s
    shell: /bin/bash
    lock_passwd: true
    ssh_authorized_keys: [%[3]q]
runcmd:
  - [sh, -c, 'echo "HLAB-ARCHPKG-READY-$((40+2))" > /dev/ttyS0']
`, userSudo, userMember, pub)
}

// serialTail is the end of the serial console log.
func (v *vm) serialTail() string {
	b, _ := os.ReadFile(v.serial)
	const n = 4000
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return string(b)
}

// kill ends the VM; the overlay goes with the run's temp folder.
func (v *vm) kill() {
	if v.proc != nil && v.proc.Process != nil {
		_ = v.proc.Process.Kill()
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (v *vm) sshOptions() []string {
	return []string{
		"-i", v.key,
		"-o", "IdentitiesOnly=yes",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "ConnectTimeout=10",
		"-o", "LogLevel=ERROR",
	}
}

// run runs a shell command line in the VM as user over a new SSH login
// (so a group change of an earlier command applies), with no input and
// its own deadline. Exit code 255 is an SSH failure.
func (v *vm) run(user string, timeout time.Duration, remote string) (result, error) {
	args := append(v.sshOptions(), "-p", fmt.Sprint(v.port), user+"@127.0.0.1", remote)
	return command(timeout, "ssh", args...)
}

// must runs remote like run and fails the test unless it exits with 0.
func (v *vm) must(t *testing.T, user string, timeout time.Duration, remote string) result {
	t.Helper()
	r, err := v.run(user, timeout, remote)
	if err != nil || r.ExitCode != 0 {
		t.Fatalf("%s as %s: %v\n%s", remote, user, err, r)
	}
	return r
}

// copyTo copies a host file into the VM as userSudo.
func (v *vm) copyTo(local, remote string) error {
	args := append(v.sshOptions(), "-P", fmt.Sprint(v.port), local, userSudo+"@127.0.0.1:"+remote)
	if r, err := command(5*time.Minute, "scp", args...); err != nil {
		return fmt.Errorf("scp %s: %v\n%s", filepath.Base(local), err, r)
	}
	return nil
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
		start := time.Now()
		r, err := v.run(userSudo, installTimeout, "sudo pacman -Syu --noconfirm")
		if err != nil || r.ExitCode != 0 {
			v.installErr = fmt.Errorf("pacman -Syu: %v\n%s", err, r)
			return
		}
		if err := v.rebootIfKernelGone(); err != nil {
			v.installErr = err
			return
		}
		start = time.Now() // a reboot does not use up the budget of the install
		left := installTimeout - time.Since(start)
		r, err = v.run(userSudo, left, "sudo pacman -U --noconfirm "+v.pkg(pkgOld))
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
	r, err := v.run(userSudo, cmdTimeout, "test -d /usr/lib/modules/$(uname -r) || cat /proc/sys/kernel/random/boot_id")
	if err != nil {
		return fmt.Errorf("checking the kernel modules: %v\n%s", err, r)
	}
	oldID := strings.TrimSpace(r.Stdout)
	if r.ExitCode == 0 && oldID == "" {
		return nil
	}
	_, _ = v.run(userSudo, cmdTimeout, "sudo systemctl reboot")
	return waitFor(bootTimeout, 3*time.Second, func() (bool, error) {
		r, err := v.run(userSudo, 20*time.Second, "cat /proc/sys/kernel/random/boot_id")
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
		r, err := v.run(userSudo, cmdTimeout, "sudo usermod -aG hlab "+userMember)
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

// cloudState is the state `hlab cloud status --output json` reports to
// userMember. Seeing "running" once switches startDeadline to later starts.
func (v *vm) cloudState() (string, error) {
	r, err := v.run(userMember, cmdTimeout, "hlab cloud status --output json")
	var st struct {
		State string `json:"state"`
	}
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(r.Stdout)), &st); jerr != nil || st.State == "" {
		return "", fmt.Errorf("hlab cloud status --output json gave no state (%v): %s", err, r)
	}
	if st.State == "running" {
		v.mu.Lock()
		v.running = true
		v.mu.Unlock()
	}
	return st.State, nil
}

// waitCloudState waits until the cloud reports want; a refused start fails
// at once.
func (v *vm) waitCloudState(want string, timeout time.Duration) error {
	var last string
	err := waitFor(timeout, 2*time.Second, func() (bool, error) {
		s, err := v.cloudState()
		if err != nil {
			return false, nil
		}
		last = s
		if s == "refused" && want != "stopped" {
			return false, errors.New("the cloud refused to start; see hlab cloud status")
		}
		return s == want || (s == "refused" && want == "stopped"), nil
	})
	if err != nil {
		return fmt.Errorf("cloud did not reach %q (last %q): %w", want, last, err)
	}
	return nil
}

// startDeadline is the deadline of a cloud start: firstStartTimeout until
// the cloud was seen running once (the appliance is downloaded and created
// then), startTimeout afterwards.
func (v *vm) startDeadline() time.Duration {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.running {
		return startTimeout
	}
	return firstStartTimeout
}

// cloudRunning makes sure the package is installed, userMember is in the
// group and the cloud runs, starting it with `hlab cloud start` as
// userMember when it does not.
func (v *vm) cloudRunning(t *testing.T) {
	t.Helper()
	v.memberAdded(t)
	if s, err := v.cloudState(); err == nil && s == "running" {
		return
	}
	deadline := v.startDeadline()
	start := time.Now()
	v.must(t, userMember, deadline, "hlab cloud start")
	if err := v.waitCloudState("running", max(deadline-time.Since(start), cmdTimeout)); err != nil {
		t.Fatal(err)
	}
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
		if r, err := v.run(userMember, cmdTimeout, "hlab ca trust on"); err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("hlab ca trust on: %v\n%s", err, r)
			return
		}
		var mk strings.Builder
		for _, f := range trayFolders {
			fmt.Fprintf(&mk, "mkdir -p ~/%[1]s && echo stand-in > ~/%[1]s/stand-in && ", f)
		}
		mk.WriteString("true")
		if r, err := v.run(userMember, cmdTimeout, mk.String()); err != nil || r.ExitCode != 0 {
			v.removeErr = fmt.Errorf("tray folders: %v\n%s", err, r)
			return
		}
		r, err := v.run(userSudo, removeTimeout, "sudo pacman -R --noconfirm hlab")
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

// cachedImage returns the Arch cloud image in the user's cache, downloaded
// and checked against its .SHA256 when missing or older than imageMaxAge.
// A failed refresh keeps a cached image.
func cachedImage() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "hlab-e2e", "arch")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, imageName)
	fi, statErr := os.Stat(path)
	if statErr == nil && time.Since(fi.ModTime()) < imageMaxAge {
		return path, nil
	}
	if err := downloadImage(path); err != nil {
		if statErr == nil {
			fmt.Fprintf(os.Stderr, "archpkg: refreshing the Arch image failed, using the cached one: %v\n", err)
			return path, nil
		}
		return "", err
	}
	return path, nil
}

func downloadImage(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), downloadTime)
	defer cancel()
	sumText, err := fetch(ctx, imageURL+".SHA256")
	if err != nil {
		return err
	}
	want := ""
	sc := bufio.NewScanner(strings.NewReader(string(sumText)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == imageName {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return fmt.Errorf("%s.SHA256 names no checksum for %s", imageURL, imageName)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", imageURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", imageURL, resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), imageName+".part-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), resp.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", imageURL, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%s: checksum %s, want %s", imageName, got, want)
	}
	return os.Rename(tmp.Name(), path)
}

func fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}
