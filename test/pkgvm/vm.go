//go:build e2e && linux

package pkgvm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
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

// The VM (E109 to E113, E141).
const (
	defaultDiskSize = "20G"
	defaultCPUs     = 4
	vmMAC           = "52:54:00:4c:50:4b"
)

// readyMarker is what cloud-init's runcmd writes to the serial console when
// the guest is configured; user-data computes it, so the echo of the
// command itself never matches. The harness waits for it instead of
// `cloud-init status --wait`, which exits 2 on Ubuntu's "degraded done"
// (E141).
const readyMarker = "HLAB-PKGVM-READY-42"

// Config describes one VM.
type Config struct {
	Image     Image
	Dir       string // the VM's own folder: key, seed, overlay, logs
	MemoryMiB int
	CPUs      int    // 0 is 4
	DiskSize  string // size of the overlay, qemu-img syntax; "" is "20G"
}

// VM is a booted package test VM. Its methods may be used from parallel
// tests.
type VM struct {
	Config
	proc   *exec.Cmd
	port   int
	key    string
	serial string

	mu       sync.Mutex
	running  bool              // the cloud was seen running at least once
	forwards map[int]*exec.Cmd // open tunnels of Forward by id; Kill ends them
	nextFwd  int
}

// Boot starts a VM on an overlay of the cached image with a cidata seed and
// waits until cloud-init has written the ready marker and SSH answers as
// UserSudo. A VM that was started is returned also on error, so it can be
// killed.
func Boot(cfg Config) (*VM, error) {
	if cfg.CPUs == 0 {
		cfg.CPUs = defaultCPUs
	}
	if cfg.DiskSize == "" {
		cfg.DiskSize = defaultDiskSize
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, err
	}
	image, err := CachedImage(cfg.Image)
	if err != nil {
		return nil, err
	}
	v := &VM{
		Config: cfg,
		key:    filepath.Join(cfg.Dir, "id_ed25519"),
		serial: filepath.Join(cfg.Dir, "serial.log"),
	}
	if r, err := Command("", CmdTimeout, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "hlab-pkgvm", "-f", v.key); err != nil {
		return nil, fmt.Errorf("ssh-keygen: %v\n%s", err, r)
	}
	pub, err := os.ReadFile(v.key + ".pub")
	if err != nil {
		return nil, err
	}
	seed := filepath.Join(cfg.Dir, "seed.iso")
	if err := cidata.BuildFile(cidata.Seed{
		InstanceID: "pkgvm-" + cfg.Image.Name,
		UserData:   userData(strings.TrimSpace(string(pub))),
		Interfaces: []cidata.Interface{{MAC: vmMAC, DHCP4: true}},
		NoOnLink:   true,
	}, seed); err != nil {
		return nil, err
	}
	overlay := filepath.Join(cfg.Dir, "overlay.qcow2")
	if r, err := Command("", CmdTimeout, "qemu-img", "create", "-q", "-f", "qcow2", "-b", image, "-F", "qcow2", overlay, cfg.DiskSize); err != nil {
		return nil, fmt.Errorf("qemu-img create: %v\n%s", err, r)
	}
	v.port, err = freePort()
	if err != nil {
		return nil, err
	}
	qemuLogPath := filepath.Join(cfg.Dir, "qemu.log")
	qemuLog, err := os.Create(qemuLogPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = qemuLog.Close() }()
	// SeaBIOS (no firmware drive), as hlab boots its own VMs (E109).
	v.proc = exec.Command("qemu-system-x86_64",
		"-machine", "q35", "-accel", "kvm", "-cpu", "host",
		"-smp", fmt.Sprint(cfg.CPUs), "-m", fmt.Sprint(cfg.MemoryMiB),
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
	err = WaitFor(BootTimeout, 2*time.Second, func() (bool, error) {
		select {
		case <-exited:
			b, _ := os.ReadFile(qemuLogPath)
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
		return v, fmt.Errorf("VM %s boot: %w\nserial console:\n%s", cfg.Image.Name, err, v.SerialTail())
	}
	left := max(BootTimeout-time.Since(start), 30*time.Second)
	var last Result
	err = WaitFor(left, 2*time.Second, func() (bool, error) {
		r, err := v.Run(UserSudo, 30*time.Second, "true")
		last = r
		return err == nil && r.ExitCode == 0, nil
	})
	if err != nil {
		return v, fmt.Errorf("SSH into the VM %s: %w\n%s", cfg.Image.Name, err, last)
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
  - [sh, -c, 'echo "HLAB-PKGVM-READY-$((40+2))" > /dev/ttyS0']
`, UserSudo, UserMember, pub)
}

// SerialTail is the end of the serial console log.
func (v *VM) SerialTail() string {
	b, _ := os.ReadFile(v.serial)
	const n = 4000
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return string(b)
}

// Kill ends the VM and the tunnels of Forward; the overlay goes with its
// folder.
func (v *VM) Kill() {
	v.mu.Lock()
	fwds := v.forwards
	v.forwards = nil
	v.mu.Unlock()
	for _, c := range fwds {
		_ = c.Process.Kill()
	}
	if v.proc != nil && v.proc.Process != nil {
		_ = v.proc.Process.Kill()
	}
}

// Forward starts `ssh -N -L 127.0.0.1:<free port>:<remoteHost>:<remotePort>`
// into the VM as UserMember with the VM's SSH options and
// ExitOnForwardFailure; addr is "127.0.0.1:<port>", stop ends the tunnel
// (Kill also ends it). The caller waits for its first request with a
// deadline (E152).
func (v *VM) Forward(remoteHost string, remotePort int) (addr string, stop func(), err error) {
	port, err := freePort()
	if err != nil {
		return "", nil, err
	}
	addr = fmt.Sprintf("127.0.0.1:%d", port)
	args := append(v.sshOptions(),
		"-N", "-o", "ExitOnForwardFailure=yes",
		"-L", fmt.Sprintf("%s:%s:%d", addr, remoteHost, remotePort),
		"-p", fmt.Sprint(v.port), UserMember+"@127.0.0.1")
	c := exec.Command("ssh", args...)
	logPath := filepath.Join(v.Dir, fmt.Sprintf("forward-%d.log", port))
	logFile, err := os.Create(logPath)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = logFile.Close() }()
	c.Stdout = logFile
	c.Stderr = logFile
	// The tunnel dies with the test binary, also when a timeout panics.
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := c.Start(); err != nil {
		return "", nil, fmt.Errorf("ssh -L %s: %w", addr, err)
	}
	done := make(chan struct{})
	go func() {
		_ = c.Wait()
		close(done)
	}()
	v.mu.Lock()
	if v.forwards == nil {
		v.forwards = map[int]*exec.Cmd{}
	}
	id := v.nextFwd
	v.nextFwd++
	v.forwards[id] = c
	v.mu.Unlock()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			v.mu.Lock()
			delete(v.forwards, id)
			v.mu.Unlock()
			_ = c.Process.Kill()
			<-done
		})
	}
	return addr, stop, nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (v *VM) sshOptions() []string {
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

// Run runs a shell command line in the VM as user over a new SSH login
// (so a group change of an earlier command applies), with no input and
// its own deadline. Exit code 255 is an SSH failure.
func (v *VM) Run(user string, timeout time.Duration, remote string) (Result, error) {
	args := append(v.sshOptions(), "-p", fmt.Sprint(v.port), user+"@127.0.0.1", remote)
	return Command("", timeout, "ssh", args...)
}

// Must runs remote like Run and fails the test unless it exits with 0.
func (v *VM) Must(t *testing.T, user string, timeout time.Duration, remote string) Result {
	t.Helper()
	r, err := v.Run(user, timeout, remote)
	if err != nil || r.ExitCode != 0 {
		t.Fatalf("%s as %s: %v\n%s", remote, user, err, r)
	}
	return r
}

// CopyTo copies a host file into the VM as UserSudo.
func (v *VM) CopyTo(local, remote string) error {
	args := append(v.sshOptions(), "-P", fmt.Sprint(v.port), local, UserSudo+"@127.0.0.1:"+remote)
	if r, err := Command("", CopyTimeout, "scp", args...); err != nil {
		return fmt.Errorf("scp %s: %v\n%s", filepath.Base(local), err, r)
	}
	return nil
}

// cloudStatus is `hlab cloud status --output json` as UserMember.
type cloudStatus struct {
	State   string `json:"state"`
	Version string `json:"version"`
}

// CloudState is the state `hlab cloud status --output json` reports to
// UserMember. Seeing "running" once switches StartDeadline to later starts.
func (v *VM) CloudState() (string, error) {
	r, err := v.Run(UserMember, CmdTimeout, "hlab cloud status --output json")
	var st cloudStatus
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

// WaitCloudState waits until the cloud reports want; a refused start fails
// at once.
func (v *VM) WaitCloudState(want string, timeout time.Duration) error {
	var last string
	err := WaitFor(timeout, 2*time.Second, func() (bool, error) {
		s, err := v.CloudState()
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

// StartDeadline is the deadline of a cloud start: FirstStartTimeout until
// the cloud was seen running once (the appliance is downloaded and created
// then), StartTimeout afterwards.
func (v *VM) StartDeadline() time.Duration {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.running {
		return StartTimeout
	}
	return FirstStartTimeout
}

// serviceLogs is the end of the service's journal and of hlabd.log, for the
// message of a failed cloud start.
func (v *VM) serviceLogs() string {
	r, err := v.Run(UserSudo, CmdTimeout, "sudo journalctl -u hlabd.service -n 50 --no-pager 2>&1; echo; echo '--- hlabd.log'; sudo tail -n 50 /var/log/hlab/hlabd.log 2>&1")
	if err != nil {
		return fmt.Sprintf("reading the service logs: %v\n%s", err, r)
	}
	return "--- journal of hlabd.service\n" + r.Output()
}

// CloudRunning makes sure the cloud runs, starting it with
// `hlab cloud start` as UserMember when it does not. The package must be
// installed and UserMember in the group hlab.
func (v *VM) CloudRunning(t *testing.T) {
	t.Helper()
	if s, err := v.CloudState(); err == nil && s == "running" {
		return
	}
	deadline := v.StartDeadline()
	start := time.Now()
	if r, err := v.Run(UserMember, deadline, "hlab cloud start"); err != nil || r.ExitCode != 0 {
		t.Fatalf("hlab cloud start as %s: %v\n%s\n%s", UserMember, err, r, v.serviceLogs())
	}
	if err := v.WaitCloudState("running", max(deadline-time.Since(start), CmdTimeout)); err != nil {
		t.Fatalf("%v\n%s", err, v.serviceLogs())
	}
	t.Logf("cloud start took %s (limit %s)", time.Since(start).Round(time.Second), deadline)
}

// CloudVersion is the version `hlab cloud status --output json` reports to
// UserMember.
func (v *VM) CloudVersion(t *testing.T) string {
	t.Helper()
	r := v.Must(t, UserMember, CmdTimeout, "hlab cloud status --output json")
	var st cloudStatus
	if err := json.Unmarshal([]byte(strings.TrimSpace(r.Stdout)), &st); err != nil {
		t.Fatalf("hlab cloud status --output json: %v\n%s", err, r)
	}
	return st.Version
}
