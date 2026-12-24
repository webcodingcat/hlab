//go:build linux

package qemu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu/qmp"
)

func perr(kind platform.ErrorKind, op string, err error) error {
	return &platform.Error{Kind: kind, Op: op, Err: err}
}

func (p *Platform) vmDir(name string) string { return filepath.Join(p.opts.DataDir, "vms", name) }

// readDef reads the VM's definition; a missing VM is NotFound.
func (p *Platform) readDef(op, name string) (VMDef, error) {
	d, err := ReadVMDef(p.vmDir(name))
	if errors.Is(err, os.ErrNotExist) {
		return d, perr(platform.NotFound, op, fmt.Errorf("VM %s does not exist", name))
	}
	if err != nil {
		return d, perr(platform.Failed, op, err)
	}
	return d, nil
}

// qemuVersion is the version number of the QEMU binary ("" when unknown).
func (p *Platform) qemuVersion() string {
	out, err := exec.Command(p.opts.QEMU, "--version").Output()
	if err != nil {
		return ""
	}
	f := strings.Fields(string(out))
	if len(f) >= 4 {
		return f[3]
	}
	return ""
}

// CreateVM makes the VM's folder with vm.json; the accelerator is chosen at each start.
func (p *Platform) CreateVM(ctx context.Context, spec platform.VMSpec) error {
	dir := p.vmDir(spec.Name)
	if _, err := os.Stat(dir); err == nil {
		return perr(platform.Failed, "CreateVM", fmt.Errorf("VM %s exists", spec.Name))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return perr(platform.Failed, "CreateVM", err)
	}
	fail := func(err error) error {
		_ = os.RemoveAll(dir)
		return perr(platform.Failed, "CreateVM", err)
	}
	d := VMDef{
		Name: spec.Name, Machine: MachineType,
		QEMUVersion: p.qemuVersion(), CPUs: spec.CPUs, MemoryMB: spec.MemoryMB, UserNet: spec.UserNet,
	}
	if err := WriteVMDef(dir, d); err != nil {
		return fail(err)
	}
	return nil
}

// SetVM changes CPUs and memory of a stopped VM.
func (p *Platform) SetVM(ctx context.Context, name string, spec platform.VMSpec) error {
	d, err := p.readDef("SetVM", name)
	if err != nil {
		return err
	}
	if p.running(name) != nil {
		return perr(platform.InvalidState, "SetVM", errors.New("VM is running"))
	}
	d.CPUs, d.MemoryMB = spec.CPUs, spec.MemoryMB
	if err := WriteVMDef(p.vmDir(name), d); err != nil {
		return perr(platform.Failed, "SetVM", err)
	}
	return nil
}

// DeleteVM ends the process, deletes the TAPs and removes the folder; a
// missing VM is no error.
func (p *Platform) DeleteVM(ctx context.Context, name string) error {
	d, err := ReadVMDef(p.vmDir(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if r := p.running(name); r != nil {
		_ = r.cmd.Process.Kill()
		<-r.done
	}
	if err == nil {
		for _, n := range d.NICs {
			if n.TAP != "" {
				if err := deleteLink(n.TAP); err != nil {
					return perr(platform.Failed, "DeleteVM", err)
				}
			}
		}
	}
	p.mu.Lock()
	for k := range p.limits {
		if k.vm == name {
			delete(p.limits, k)
		}
	}
	p.mu.Unlock()
	if err := os.RemoveAll(p.vmDir(name)); err != nil {
		return perr(platform.Failed, "DeleteVM", err)
	}
	return nil
}

// VMs lists the VM folders whose name starts with prefix.
func (p *Platform) VMs(ctx context.Context, prefix string) ([]string, error) {
	es, err := os.ReadDir(filepath.Join(p.opts.DataDir, "vms"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, perr(platform.Failed, "VMs", err)
	}
	var out []string
	for _, e := range es {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		if _, err := os.Stat(filepath.Join(p.vmDir(e.Name()), vmDefFile)); err == nil {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// stateEndTimeout is how long State waits for a process whose QMP
// connection has closed to end.
const stateEndTimeout = 10 * time.Second

// State is Off without a running process, else from query-status.
func (p *Platform) State(ctx context.Context, name string) (platform.VMState, error) {
	if _, err := p.readDef("State", name); err != nil {
		return platform.StateOff, err
	}
	r := p.running(name)
	if r == nil {
		if hasSavedState(p.vmDir(name)) {
			return platform.StateSaved, nil
		}
		return platform.StateOff, nil
	}
	st, err := queryStatus(ctx, r)
	if err != nil {
		if errors.Is(err, qmp.ErrClosed) {
			// QEMU closes QMP a moment before the process is gone.
			select {
			case <-r.done:
			case <-time.After(stateEndTimeout):
			case <-ctx.Done():
			}
		}
		select {
		case <-r.done:
			if hasSavedState(p.vmDir(name)) {
				return platform.StateSaved, nil
			}
			return platform.StateOff, nil
		default:
		}
		return platform.StateOther, perr(platform.Failed, "State", err)
	}
	switch st {
	case "running":
		return platform.StateRunning, nil
	case "prelaunch":
		return platform.StateStarting, nil
	case "paused":
		return platform.StatePaused, nil
	case "shutdown":
		return platform.StateStopping, nil
	}
	return platform.StateOther, nil
}

func queryStatus(ctx context.Context, r *vmRun) (string, error) {
	var s struct {
		Status string `json:"status"`
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := r.conn.Execute(ctx, "query-status", nil, &s)
	return s.Status, err
}

// SetStopAction does nothing: at a host shutdown hlabd runs the same stop as
// "hlab cloud stop".
func (p *Platform) SetStopAction(ctx context.Context, name string, a platform.StopAction) error {
	return nil
}

// endStale ends QEMU processes of earlier runs, found through the pid files
// in the VM folders; a pid counts only when its command line holds the folder.
func (p *Platform) endStale() {
	es, _ := os.ReadDir(filepath.Join(p.opts.DataDir, "vms"))
	for _, e := range es {
		dir := p.vmDir(e.Name())
		b, err := os.ReadFile(filepath.Join(dir, "qemu.pid"))
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 1 {
			continue
		}
		cl, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err != nil || !strings.Contains(string(cl), filepath.Join(dir, "qemu.pid")) {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stat(fmt.Sprintf("/proc/%d", pid)); err != nil {
				break
			}
			if st, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil && strings.Contains(string(st), ") Z ") {
				break
			}
		}
	}
}
