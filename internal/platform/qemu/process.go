//go:build linux

package qemu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu/qmp"
)

// running returns the live process of the VM, or nil.
func (p *Platform) running(name string) *vmRun {
	p.mu.Lock()
	defer p.mu.Unlock()
	r := p.run[name]
	if r == nil {
		return nil
	}
	select {
	case <-r.done:
		return nil
	default:
	}
	return r
}

// recordedTAPs are the TAP names recorded in the vm.json of every VM.
func (p *Platform) recordedTAPs() map[string]bool {
	m := map[string]bool{}
	es, _ := os.ReadDir(filepath.Join(p.opts.DataDir, "vms"))
	for _, e := range es {
		if d, err := ReadVMDef(p.vmDir(e.Name())); err == nil {
			for _, n := range d.NICs {
				m[n.TAP] = true
			}
		}
	}
	return m
}

// logTail is the end of qemu.log, for error messages.
func logTail(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "qemu.log"))
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return s
}

// start creates the missing TAPs, starts QEMU stopped, connects QMP and
// continues the guest. Every process is waited for in its own goroutine.
func (p *Platform) start(ctx context.Context, name string) error {
	dir := p.vmDir(name)
	d, err := p.readDef("Power", name)
	if err != nil {
		return err
	}
	acc, cpu := p.accel()
	if d.Accel != acc || d.CPU != cpu {
		d.Accel, d.CPU = acc, cpu
		if err := WriteVMDef(dir, d); err != nil {
			return perr(platform.Failed, "Power", err)
		}
	}
	if hasSavedState(dir) {
		err := p.launch(ctx, name, d, dir, true)
		removeSavedState(dir)
		if err == nil {
			return nil
		}
		if berr := p.launch(ctx, name, d, dir, false); berr != nil {
			return berr
		}
		return perr(platform.Failed, "Power", fmt.Errorf("%w: %v", platform.ErrStateDiscarded, err))
	}
	return p.launch(ctx, name, d, dir, false)
}

// launch creates the missing TAPs and starts QEMU stopped. With incoming it
// loads the saved state first. The guest is continued at the end.
func (p *Platform) launch(ctx context.Context, name string, d VMDef, dir string, incoming bool) error {
	changed := false
	taken := p.recordedTAPs()
	for i, n := range d.NICs {
		if n.TAP != "" {
			if _, err := os.Stat("/sys/class/net/" + n.TAP); err == nil {
				continue
			}
		}
		tap, err := createTAP(p.opts.Tag, n.TAP, n.Segment, taken)
		if err != nil {
			return perr(platform.Failed, "Power", err)
		}
		d.NICs[i].TAP, changed = tap, true
		taken[tap] = true
	}
	if changed {
		if err := WriteVMDef(dir, d); err != nil {
			return perr(platform.Failed, "Power", err)
		}
		if err := p.applyTable(); err != nil {
			return perr(platform.Failed, "Power", err)
		}
	}
	_, vhostErr := os.Stat("/dev/vhost-net")
	_ = os.Remove(filepath.Join(dir, "qmp.sock"))
	_ = os.Remove(filepath.Join(dir, "vnc.sock"))
	logf, err := os.OpenFile(filepath.Join(dir, "qemu.log"), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return perr(platform.Failed, "Power", err)
	}
	defer func() { _ = logf.Close() }()
	args := CommandLine(d, dir, vhostErr == nil)
	if incoming {
		args = append(args, "-incoming", "defer")
	}
	cmd := exec.Command(p.opts.QEMU, args...)
	cmd.Stderr = logf
	if err := cmd.Start(); err != nil {
		return perr(platform.Failed, "Power", err)
	}
	r := &vmRun{cmd: cmd, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(r.done)
		p.mu.Lock()
		if p.run[name] == r {
			delete(p.run, name)
		}
		c := r.conn
		p.mu.Unlock()
		if c != nil {
			_ = c.Close()
		}
	}()
	fail := func(err error) error {
		_ = cmd.Process.Kill()
		<-r.done
		p.mu.Lock()
		c := r.conn
		p.mu.Unlock()
		if c != nil {
			_ = c.Close()
		}
		if t := logTail(dir); t != "" {
			err = fmt.Errorf("%w: %s", err, t)
		}
		return perr(platform.Failed, "Power", err)
	}
	conn, err := dialQMP(ctx, filepath.Join(dir, "qmp.sock"), r.done)
	if err != nil {
		return fail(err)
	}
	p.mu.Lock()
	r.conn = conn
	p.run[name] = r
	p.mu.Unlock()
	if incoming {
		if err := p.loadState(ctx, r, dir); err != nil {
			return fail(err)
		}
	}
	if err := p.applyThrottles(ctx, name, r, d.Disks); err != nil {
		return fail(err)
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := conn.Execute(cctx, "cont", nil, nil); err != nil {
		return fail(err)
	}
	return nil
}

// dialQMP waits for the socket to accept, until the process ends or 15 s pass.
func dialQMP(ctx context.Context, sock string, done <-chan struct{}) (*qmp.Conn, error) {
	end := time.Now().Add(15 * time.Second)
	for {
		dctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		c, err := qmp.Dial(dctx, sock)
		cancel()
		if err == nil {
			return c, nil
		}
		select {
		case <-done:
			return nil, errors.New("QEMU ended at start")
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("QMP socket: %w", err)
		}
	}
}
