//go:build linux

package qemu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

const (
	stateFile     = "state"
	stateTmpFile  = "state.tmp"
	stateInfoFile = "state.json"

	saveDeadline = 10 * time.Minute
	loadDeadline = 2 * time.Minute
)

// SavedInfo is state.json: what the saved state was made with.
type SavedInfo struct {
	Accel, CPU, Machine, QEMUVersion string
	Size                             int64 // size of the state file
}

// LoadEvent is what the load of a saved state has shown so far.
type LoadEvent struct {
	Status       string // query-migrate status
	ErrorDesc    string
	ReplyErr     error // error reply to migrate-incoming or query-migrate
	ProcessEnded bool  // QEMU ended or the QMP connection closed
	TimedOut     bool  // the deadline passed
}

// StateUsable says whether the saved state can be loaded by the VM about to
// start: same accelerator, CPU model and machine type, the file present and
// of the recorded size. size and statErr come from stat of the state file.
func StateUsable(saved SavedInfo, def VMDef, size int64, statErr error) error {
	switch {
	case statErr != nil:
		return fmt.Errorf("state file: %w", statErr)
	case saved.Accel != def.Accel || saved.CPU != def.CPU:
		return fmt.Errorf("saved with %s/%s, VM starts with %s/%s", saved.Accel, saved.CPU, def.Accel, def.CPU)
	case saved.Machine != def.Machine:
		return fmt.Errorf("saved with machine %s, VM starts with %s", saved.Machine, def.Machine)
	case size != saved.Size:
		return fmt.Errorf("state file is %d bytes, %d recorded", size, saved.Size)
	}
	return nil
}

// LoadOutcome is nil when the load completed and an error when it failed,
// ended with the process or ran out of time.
func LoadOutcome(e LoadEvent) error {
	switch {
	case e.ReplyErr != nil:
		return e.ReplyErr
	case e.Status == "failed":
		return fmt.Errorf("load failed: %s", e.ErrorDesc)
	case e.Status == "completed":
		return nil
	case e.ProcessEnded:
		return errors.New("QEMU ended during the load")
	case e.TimedOut:
		return errors.New("load did not complete in time")
	}
	return errors.New("load not completed")
}

func hasSavedState(dir string) bool {
	for _, f := range []string{stateFile, stateInfoFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

func removeSavedState(dir string) {
	for _, f := range []string{stateFile, stateTmpFile, stateInfoFile} {
		_ = os.Remove(filepath.Join(dir, f))
	}
}

var migrateCaps = map[string]any{"capabilities": []map[string]any{
	{"capability": "multifd", "state": true},
	{"capability": "mapped-ram", "state": true},
}}

type migrateInfo struct {
	Status    string `json:"status"`
	ErrorDesc string `json:"error-desc"`
}

// save writes the guest's state next to the VM and ends QEMU. The files
// appear only complete: state.tmp is renamed after the migration completed.
func (p *Platform) save(ctx context.Context, name string, r *vmRun) error {
	dir := p.vmDir(name)
	d, err := p.readDef("Power", name)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, stateTmpFile)
	fail := func(err error) error {
		_ = os.Remove(tmp)
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_ = r.conn.Execute(cctx, "cont", nil, nil)
		return perr(platform.Failed, "Power", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, "migrate-set-capabilities", migrateCaps, nil); err != nil {
		return fail(err)
	}
	if err := r.conn.Execute(cctx, "stop", nil, nil); err != nil {
		return fail(err)
	}
	if err := r.conn.Execute(cctx, "migrate", map[string]any{"uri": "file:" + tmp}, nil); err != nil {
		return fail(err)
	}
	e := p.pollMigrate(ctx, r, saveDeadline)
	if err := LoadOutcome(e); err != nil {
		return fail(fmt.Errorf("save: %w", err))
	}
	fi, err := os.Stat(tmp)
	if err != nil {
		return fail(err)
	}
	b, _ := json.Marshal(SavedInfo{Accel: d.Accel, CPU: d.CPU, Machine: d.Machine, QEMUVersion: d.QEMUVersion, Size: fi.Size()})
	if err := os.WriteFile(filepath.Join(dir, stateInfoFile), b, 0o644); err != nil {
		return fail(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, stateFile)); err != nil {
		_ = os.Remove(filepath.Join(dir, stateInfoFile))
		return fail(err)
	}
	return p.quit(ctx, r)
}

// loadState loads the saved state into the process started with -incoming
// defer; the guest stays stopped.
func (p *Platform) loadState(ctx context.Context, r *vmRun, dir string) error {
	var saved SavedInfo
	b, err := os.ReadFile(filepath.Join(dir, stateInfoFile))
	if err == nil {
		err = json.Unmarshal(b, &saved)
	}
	if err != nil {
		return err
	}
	def, err := ReadVMDef(dir)
	if err != nil {
		return err
	}
	file := filepath.Join(dir, stateFile)
	fi, statErr := os.Stat(file)
	var size int64
	if statErr == nil {
		size = fi.Size()
	}
	if err := StateUsable(saved, def, size, statErr); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := r.conn.Execute(cctx, "migrate-set-capabilities", migrateCaps, nil); err != nil {
		return err
	}
	args := map[string]any{"uri": "file:" + file, "exit-on-error": false}
	if err := r.conn.Execute(cctx, "migrate-incoming", args, nil); err != nil {
		return LoadOutcome(LoadEvent{ReplyErr: err})
	}
	return LoadOutcome(p.pollMigrate(ctx, r, loadDeadline))
}

// pollMigrate polls query-migrate until the migration completed or failed,
// the process ended or the deadline passed.
func (p *Platform) pollMigrate(ctx context.Context, r *vmRun, deadline time.Duration) LoadEvent {
	end := time.Now().Add(deadline)
	for {
		var m migrateInfo
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := r.conn.Execute(qctx, "query-migrate", nil, &m)
		cancel()
		e := LoadEvent{Status: m.Status, ErrorDesc: m.ErrorDesc}
		select {
		case <-r.done:
			e.ProcessEnded = true
		case <-r.conn.Done():
			e.ProcessEnded = true
		default:
		}
		if err != nil && !e.ProcessEnded && ctx.Err() == nil && time.Now().Before(end) {
			err = nil // a single slow reply; try again
		}
		if err != nil {
			e.ReplyErr = err
			return e
		}
		e.TimedOut = !time.Now().Before(end) || ctx.Err() != nil
		if e.Status == "completed" || e.Status == "failed" || e.ProcessEnded || e.TimedOut {
			return e
		}
		select {
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
		}
	}
}
