//go:build linux

package qemu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vishvananda/netlink"

	"github.com/webcodingcat/hlab/internal/platform"
)

const (
	qmpWait      = 30 * time.Second
	stopGrace    = 10 * time.Second
	rebootWait   = 120 * time.Second
	cleanupGrace = 5 * time.Second
	endWait      = 5 * time.Second // from the closed control connection to the reaped process
	saveWait     = 10 * time.Minute // also the longest wait for a state to load
)

var _ platform.Platform = (*Platform)(nil)

// proc is one running QEMU process, a child of this process.
type proc struct {
	cmd      *exec.Cmd
	done     chan struct{}       // closed when the process has ended and been cleaned up
	qmp      atomic.Pointer[QMP] // nil until connected
	stopping atomic.Bool

	tapMu sync.Mutex
	taps  map[string]string // MAC -> tap device

	mu    sync.Mutex
	subs  []*sub
	evEnd bool // the event goroutine has ended
}

type sub struct {
	name, device string
	ch           chan struct{}
}

// subscribe registers before a command is sent: ch is closed when event
// name arrives with data.device == device (or the process ends); cancel
// drops the registration.
func (pr *proc) subscribe(name, device string) (ch <-chan struct{}, cancel func()) {
	s := &sub{name: name, device: device, ch: make(chan struct{})}
	pr.mu.Lock()
	if pr.evEnd {
		close(s.ch)
	} else {
		pr.subs = append(pr.subs, s)
	}
	pr.mu.Unlock()
	return s.ch, func() {
		pr.mu.Lock()
		defer pr.mu.Unlock()
		for i, x := range pr.subs {
			if x == s {
				pr.subs = append(pr.subs[:i], pr.subs[i+1:]...)
				return
			}
		}
	}
}

// readEvents hands the events of q to the subscriptions until q ends.
func (pr *proc) readEvents(q *QMP) {
	for ev := range q.Events() {
		var data struct {
			Device string `json:"device"`
		}
		_ = json.Unmarshal(ev.Data, &data)
		pr.mu.Lock()
		keep := pr.subs[:0]
		for _, s := range pr.subs {
			if s.name == ev.Name && s.device == data.Device {
				close(s.ch)
			} else {
				keep = append(keep, s)
			}
		}
		pr.subs = keep
		pr.mu.Unlock()
	}
	pr.mu.Lock()
	pr.evEnd = true
	for _, s := range pr.subs {
		close(s.ch)
	}
	pr.subs = nil
	pr.mu.Unlock()
}

func (pr *proc) setTap(mac, tap string) {
	pr.tapMu.Lock()
	pr.taps[mac] = tap
	pr.tapMu.Unlock()
}

// takeTap removes and returns the tap of mac ("" when none).
func (pr *proc) takeTap(mac string) string {
	pr.tapMu.Lock()
	defer pr.tapMu.Unlock()
	t := pr.taps[mac]
	delete(pr.taps, mac)
	return t
}

// tapNames returns a copy of the tap devices of the process.
func (pr *proc) tapNames() []string {
	pr.tapMu.Lock()
	defer pr.tapMu.Unlock()
	out := make([]string, 0, len(pr.taps))
	for _, t := range pr.taps {
		out = append(out, t)
	}
	return out
}

// EnsureSwitch creates the bridge spec.Name; the PVLAN numbers are not used.
func (p *Platform) EnsureSwitch(ctx context.Context, spec platform.SwitchSpec) error {
	if err := ensureBridge(spec.Name); err != nil {
		return vmErr("EnsureSwitch", platform.Failed, err)
	}
	return nil
}

// DeleteSwitch removes the bridge; a missing one is no error.
func (p *Platform) DeleteSwitch(ctx context.Context, name string) error {
	if err := deleteBridge(name); err != nil {
		return vmErr("DeleteSwitch", platform.Failed, err)
	}
	return nil
}

func (p *Platform) proc(name string) *proc {
	p.pm.Lock()
	defer p.pm.Unlock()
	pr := p.procs[name]
	if pr == nil {
		return nil
	}
	select {
	case <-pr.done:
		return nil
	default:
		return pr
	}
}

// allocTap returns an unused tap name <bridge>-t<N>.
func (p *Platform) allocTap() (string, error) {
	p.pm.Lock()
	defer p.pm.Unlock()
	for i := 0; i < 1<<16; i++ {
		p.tapSeq++
		n := fmt.Sprintf("%s-t%d", p.o.Bridge, p.tapSeq)
		if _, err := netlink.LinkByName(n); err != nil {
			var nf netlink.LinkNotFoundError
			if errors.As(err, &nf) {
				return n, nil
			}
			return "", err
		}
	}
	return "", errors.New("no free tap name")
}

func logTail(path string) string {
	b, _ := os.ReadFile(path)
	s := strings.TrimSpace(string(b))
	if len(s) > 500 {
		s = s[len(s)-500:]
	}
	return s
}

// saved reports whether the VM has a saved state and no process.
func (p *Platform) saved(name string) bool {
	if p.proc(name) != nil || p.running(name) {
		return false
	}
	_, err := os.Stat(p.statePath(name))
	return err == nil
}

// refusedError is a resume that QEMU itself refused: it ended on its own
// while loading the state, which is then of no use.
type refusedError struct{ error }

// start starts the VM. A saved state is resumed; the state file is deleted
// once the guest continues or QEMU refused the state, and the VM then starts
// cold. Every other failure keeps the file.
func (p *Platform) start(ctx context.Context, name string) error {
	const op = "Power"
	if err := ctx.Err(); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	p.mu.Lock()
	d, err := p.load(op, name)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	if p.proc(name) != nil {
		return nil
	}
	if p.running(name) {
		return vmErr(op, platform.InvalidState, fmt.Errorf("vm %s runs outside this process", name))
	}
	state := p.statePath(name)
	if _, err := os.Stat(state); err == nil {
		_, err := p.launch(ctx, name, d, state)
		var refused refusedError
		if err == nil {
			_ = os.Remove(state)
			return nil
		}
		if !errors.As(err, &refused) {
			return err
		}
		_ = os.Remove(state)
		slog.Warn("resume of a saved VM failed, starting it cold", "vm", name, "error", err,
			"qemu.log", logTail(filepath.Join(p.vmDir(name), "qemu.log")))
	}
	ran, err := p.launch(ctx, name, d, "")
	if err != nil && ran && d.Machine != "" && ctx.Err() == nil && p.proc(name) == nil &&
		strings.Contains(logTail(filepath.Join(p.vmDir(name), "qemu.log")), "unsupported machine type") {
		slog.Warn("recorded machine type is gone, starting with q35", "vm", name, "machine", d.Machine)
		p.mu.Lock()
		cur, lerr := p.load(op, name)
		if lerr == nil {
			cur.Machine = ""
			lerr = p.save(op, cur)
		}
		p.mu.Unlock()
		if lerr != nil {
			return vmErr(op, platform.Failed, lerr)
		}
		cur.Machine = ""
		_, err = p.launch(ctx, name, cur, "")
	}
	return err
}

// launch starts QEMU for d. With incoming it resumes that state and leaves
// the guest running; the file stays for the caller. ran reports that a QEMU
// process was started (and is ended again on an error).
func (p *Platform) launch(ctx context.Context, name string, d *VMDef, incoming string) (ran bool, _ error) {
	const op = "Power"
	var taps []string
	fail := func(err error) error {
		for _, t := range taps {
			_ = deleteTap(t)
		}
		return vmErr(op, platform.Failed, err)
	}
	for _, n := range d.NICs {
		t, err := p.allocTap()
		if err != nil {
			return false, fail(err)
		}
		if err := addTap(p.o.Bridge, t, n.Segment); err != nil {
			return false, fail(err)
		}
		taps = append(taps, t)
	}
	args, err := p.cmdline(d, taps, incoming)
	if err != nil {
		return false, fail(err)
	}
	sock := p.sockPath(name, "sock")
	_ = os.Remove(sock)
	logPath := filepath.Join(p.vmDir(name), "qemu.log")
	lf, err := os.Create(logPath)
	if err != nil {
		return false, fail(err)
	}
	defer func() { _ = lf.Close() }()
	cmd := exec.Command("qemu-system-x86_64", args...)
	cmd.Stdout, cmd.Stderr = lf, lf
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "NOTIFY_SOCKET=") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	if err := cmd.Start(); err != nil {
		return false, fail(err)
	}
	pr := &proc{cmd: cmd, done: make(chan struct{}), taps: map[string]string{}}
	for i, n := range d.NICs {
		pr.taps[n.MAC] = taps[i]
	}
	p.pm.Lock()
	p.procs[name] = pr
	p.pm.Unlock()
	go p.reap(name, pr)

	dctx, cancel := context.WithTimeout(ctx, qmpWait)
	defer cancel()
	for {
		q, err := DialQMP(dctx, sock)
		if err == nil {
			pr.qmp.Store(q)
			go pr.readEvents(q)
			select {
			case <-pr.done: // ended while connecting; reap closed nothing
				_ = q.Close()
			default:
			}
			break
		}
		select {
		case <-pr.done:
			err := vmErr(op, platform.Failed, fmt.Errorf("qemu of %s ended at start: %s", name, logTail(logPath)))
			if incoming != "" && !pr.stopping.Load() && ctx.Err() == nil {
				return true, refusedError{err}
			}
			return true, err
		case <-dctx.Done():
			_ = cmd.Process.Kill()
			<-pr.done
			return true, vmErr(op, platform.Failed, fmt.Errorf("qemu of %s gave no QMP socket: %s", name, logTail(logPath)))
		case <-time.After(50 * time.Millisecond):
		}
	}
	p.afterConnect(ctx, name, pr, d)
	if incoming != "" {
		if err := p.resume(ctx, pr); err != nil {
			err = vmErr(op, platform.Failed, fmt.Errorf("resume of %s: %w", name, err))
			if pr.stopping.Load() { // stopped by another caller, who discards the state
				<-pr.done
				return true, err
			}
			select {
			case <-pr.done: // QEMU ended on its own
			case <-time.After(2 * time.Second):
			}
			select {
			case <-pr.done:
				if ctx.Err() == nil && !pr.stopping.Load() {
					return true, refusedError{err}
				}
			default:
			}
			p.stop(context.Background(), pr)
			return true, err
		}
	}
	return true, nil
}

// afterConnect records the machine type of the first start in vm.json and
// applies the I/O limits.
func (p *Platform) afterConnect(ctx context.Context, name string, pr *proc, d *VMDef) {
	if d.Machine == "" {
		var mt string
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := pr.exec(qctx, "qom-get", map[string]any{"path": "/machine", "property": "type"}, &mt)
		cancel()
		mt = strings.TrimSuffix(mt, "-machine")
		if err == nil && mt != "" {
			p.mu.Lock()
			if cur, err := p.load("Power", name); err == nil && cur.Machine == "" {
				cur.Machine = mt
				err = p.save("Power", cur)
				if err != nil {
					slog.Warn("machine type not recorded", "vm", name, "error", err)
				}
			}
			p.mu.Unlock()
		} else {
			slog.Warn("machine type not read", "vm", name, "error", err)
		}
	}
	if err := p.applyIOPS(ctx, pr, d); err != nil {
		slog.Warn("I/O limits not applied", "vm", name, "error", err)
	}
}

// resume waits until QEMU has loaded the incoming state, then continues the guest.
func (p *Platform) resume(ctx context.Context, pr *proc) error {
	dctx, cancel := context.WithTimeout(ctx, saveWait)
	defer cancel()
	for {
		st, err := p.status(dctx, pr)
		if err != nil {
			return err
		}
		if st != "inmigrate" {
			break
		}
		select {
		case <-pr.done:
			return errors.New("qemu ended while loading the state")
		case <-dctx.Done():
			return dctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return p.qmpExec(dctx, pr, "cont", nil)
}

// saveState stops the guest, writes its state to the state file and ends QEMU.
func (p *Platform) saveState(ctx context.Context, name string, pr *proc) error {
	const o = "Power"
	state := p.statePath(name)
	// abort ends a migration that may still run, then lets the guest go on.
	abort := func(err error) error {
		bg, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = pr.exec(bg, "migrate_cancel", nil, nil)
		for bg.Err() == nil {
			var mi struct {
				Status string `json:"status"`
			}
			if pr.exec(bg, "query-migrate", nil, &mi) != nil || (mi.Status != "active" && mi.Status != "setup" && mi.Status != "cancelling") {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		_ = os.Remove(state)
		_ = pr.exec(bg, "cont", nil, nil)
		return vmErr(o, platform.Failed, err)
	}
	if err := p.qmpExec(ctx, pr, "stop", nil); err != nil {
		if ended(pr, err) {
			return nil // the guest turned the VM off: nothing to save
		}
		return vmErr(o, platform.Failed, err)
	}
	err := pr.exec(ctx, "migrate", map[string]any{"uri": "exec:cat > " + shellQuote(state)}, nil)
	if err != nil {
		return abort(err)
	}
	dctx, cancel := context.WithTimeout(ctx, saveWait)
	defer cancel()
	for {
		var mi struct {
			Status string `json:"status"`
			Error  string `json:"error-desc"`
		}
		if err := p.qmpExec(dctx, pr, "query-migrate", &mi); err != nil {
			return abort(err)
		}
		if mi.Status == "completed" {
			break
		}
		if mi.Status == "failed" || mi.Status == "cancelled" {
			return abort(fmt.Errorf("migration %s: %s", mi.Status, mi.Error))
		}
		select {
		case <-dctx.Done():
			return abort(dctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
	p.stop(ctx, pr)
	return nil
}

// reap waits for the process and removes what it left.
func (p *Platform) reap(name string, pr *proc) {
	_ = pr.cmd.Wait()
	if q := pr.qmp.Load(); q != nil {
		_ = q.Close()
	}
	for _, t := range pr.tapNames() {
		_ = deleteTap(t)
	}
	for _, e := range []string{"sock", "vnc", "pid"} {
		_ = os.Remove(p.sockPath(name, e))
	}
	p.pm.Lock()
	if p.procs[name] == pr {
		delete(p.procs, name)
	}
	p.pm.Unlock()
	close(pr.done)
}

// ended reports whether err is the closed control connection of a process
// that is ending. QEMU closes the connection as it exits, shortly before
// reap marks the process done; ended waits up to endWait for that.
func ended(pr *proc, err error) bool {
	select {
	case <-pr.done:
		return true
	default:
	}
	if !errors.Is(err, errQMPClosed) {
		return false
	}
	select {
	case <-pr.done:
		return true
	case <-time.After(endWait):
		return false
	}
}

func (p *Platform) qmpExec(ctx context.Context, pr *proc, command string, reply any) error {
	q := pr.qmp.Load()
	if q == nil {
		return errors.New("QMP is not connected")
	}
	return q.Execute(ctx, command, nil, reply)
}

func (p *Platform) stop(ctx context.Context, pr *proc) {
	pr.stopping.Store(true)
	if pr.qmp.Load() == nil { // still starting
		_ = pr.cmd.Process.Kill()
		<-pr.done
		return
	}
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	_ = p.qmpExec(qctx, pr, "quit", nil)
	cancel()
	select {
	case <-pr.done:
	case <-time.After(stopGrace):
		_ = pr.cmd.Process.Kill()
		<-pr.done
	}
}

func (p *Platform) status(ctx context.Context, pr *proc) (string, error) {
	var st struct {
		Status string `json:"status"`
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := p.qmpExec(qctx, pr, "query-status", &st); err != nil {
		return "", err
	}
	return st.Status, nil
}

// Power runs a power operation.
func (p *Platform) Power(ctx context.Context, name string, op platform.PowerOp) error {
	const o = "Power"
	if op == platform.PowerStart {
		return p.start(ctx, name)
	}
	p.mu.Lock()
	_, err := p.load(o, name)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	pr := p.proc(name)
	if pr == nil {
		switch op {
		case platform.PowerStop:
			_ = os.Remove(p.statePath(name)) // a saved VM is turned off
			return nil
		case platform.PowerResume:
			return nil
		}
		return vmErr(o, platform.InvalidState, fmt.Errorf("vm %s is not running", name))
	}
	// gone is the answer of an operation that finds the process ending:
	// the VM is off, as if it had not been running.
	gone := func() error {
		switch op {
		case platform.PowerShutdown, platform.PowerShutdownRetry, platform.PowerResume, platform.PowerSave:
			return nil
		}
		return vmErr(o, platform.InvalidState, fmt.Errorf("vm %s is not running", name))
	}
	exec := func(cmd string) error {
		if err := p.qmpExec(ctx, pr, cmd, nil); err != nil {
			if ended(pr, err) {
				return gone()
			}
			return vmErr(o, platform.Failed, err)
		}
		return nil
	}
	switch op {
	case platform.PowerStop:
		p.stop(ctx, pr)
		_ = os.Remove(p.statePath(name)) // a stop during a resume discards the state
		return nil
	case platform.PowerShutdown:
		return exec("system_powerdown")
	case platform.PowerShutdownRetry:
		// Returns once QEMU accepted the ACPI request, like Hyper-V.
		return exec("system_powerdown")
	case platform.PowerReboot:
		if err := p.qmpExec(ctx, pr, "system_powerdown", nil); err != nil && !ended(pr, err) {
			return vmErr(o, platform.Failed, err)
		}
		select {
		case <-pr.done:
		case <-time.After(rebootWait):
			return vmErr(o, platform.Failed, fmt.Errorf("vm %s did not shut down in %s", name, rebootWait))
		case <-ctx.Done():
			return vmErr(o, platform.Failed, ctx.Err())
		}
		return p.start(ctx, name)
	case platform.PowerReset:
		return exec("system_reset")
	case platform.PowerPause:
		return exec("stop")
	case platform.PowerResume:
		st, err := p.status(ctx, pr)
		if err != nil {
			if ended(pr, err) {
				return gone()
			}
			return vmErr(o, platform.Failed, err)
		}
		if st == "paused" {
			return exec("cont")
		}
		return nil
	case platform.PowerSave:
		return p.saveState(ctx, name, pr)
	}
	return vmErr(o, platform.Failed, fmt.Errorf("unknown power operation %v", op))
}

// State derives the state from the process and query-status.
func (p *Platform) State(ctx context.Context, name string) (platform.VMState, error) {
	p.mu.Lock()
	_, err := p.load("State", name)
	p.mu.Unlock()
	if err != nil {
		return platform.StateOff, err
	}
	pr := p.proc(name)
	if pr == nil {
		if p.running(name) {
			return platform.StateOther, nil
		}
		if p.saved(name) {
			return platform.StateSaved, nil
		}
		return platform.StateOff, nil
	}
	if pr.stopping.Load() {
		return platform.StateStopping, nil
	}
	if pr.qmp.Load() == nil {
		return platform.StateStarting, nil
	}
	st, err := p.status(ctx, pr)
	if err != nil {
		if ended(pr, err) {
			return platform.StateOff, nil
		}
		return platform.StateOther, vmErr("State", platform.Failed, err)
	}
	switch st {
	case "running":
		return platform.StateRunning, nil
	case "paused", "prelaunch":
		return platform.StatePaused, nil
	case "inmigrate", "restore-vm":
		return platform.StateStarting, nil
	}
	return platform.StateOther, nil
}

// Cleanup ends the QEMU processes of the pid files in <runtimeDir>/qmp
// and deletes the profile's taps and bridge.
func Cleanup(runtimeDir, bridge string) error {
	files, _ := filepath.Glob(filepath.Join(runtimeDir, "qmp", "*.pid"))
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err == nil && pid > 0 {
			if exe, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe"); err == nil &&
				strings.HasPrefix(filepath.Base(exe), "qemu-system") {
				_ = syscall.Kill(pid, syscall.SIGTERM)
				deadline := time.Now().Add(cleanupGrace)
				for time.Now().Before(deadline) && syscall.Kill(pid, 0) == nil {
					time.Sleep(50 * time.Millisecond)
				}
				if syscall.Kill(pid, 0) == nil {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		}
		_ = os.Remove(f)
	}
	keep(deleteLinks(bridge))
	keep(deleteBridge(bridge))
	return first
}
