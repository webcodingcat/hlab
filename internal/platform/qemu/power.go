//go:build linux

package qemu

import (
	"context"
	"errors"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu/qmp"
)

// Power applies op through QMP. PowerStart starts the process; stopping an
// Off VM is no error, the other operations need a running VM.
func (p *Platform) Power(ctx context.Context, name string, op platform.PowerOp) error {
	if _, err := p.readDef("Power", name); err != nil {
		return err
	}
	r := p.running(name)
	switch op {
	case platform.PowerStart:
		if r != nil {
			return nil
		}
		return p.start(ctx, name)
	case platform.PowerSave:
		if r == nil {
			return perr(platform.InvalidState, "Power", errors.New("VM is off"))
		}
		return p.save(ctx, name, r)
	}
	if r == nil {
		if op == platform.PowerStop {
			return nil
		}
		return perr(platform.InvalidState, "Power", errors.New("VM is off"))
	}
	var cmd string
	switch op {
	case platform.PowerStop:
		return p.quit(ctx, r)
	case platform.PowerShutdown, platform.PowerShutdownRetry:
		cmd = "system_powerdown"
	case platform.PowerReboot, platform.PowerReset:
		cmd = "system_reset"
	case platform.PowerPause:
		cmd = "stop"
	case platform.PowerResume:
		if st, err := queryStatus(ctx, r); err != nil || st != "paused" {
			return nil
		}
		cmd = "cont"
	default:
		return perr(platform.Failed, "Power", errors.New("unknown operation"))
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, cmd, nil, nil); err != nil && !errors.Is(err, qmp.ErrClosed) {
		return perr(platform.Failed, "Power", err)
	}
	return nil
}

// quit ends QEMU and waits for the process; a process that does not end in
// 30 s is killed.
func (p *Platform) quit(ctx context.Context, r *vmRun) error {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	_ = r.conn.Execute(cctx, "quit", nil, nil) // the reply may be a reset connection
	cancel()
	select {
	case <-r.done:
	case <-time.After(30 * time.Second):
		_ = r.cmd.Process.Kill()
		<-r.done
	case <-ctx.Done():
		_ = r.cmd.Process.Kill()
		<-r.done
	}
	return nil
}
