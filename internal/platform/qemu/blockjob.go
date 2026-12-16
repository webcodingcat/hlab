//go:build linux

package qemu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

const backupJob = "hlab-snapshot"

// snapshotRunning copies the disk k of a running VM to the new qcow2 target
// with blockdev-backup (sync=full). The target is deleted unless the job
// concluded without error.
func (p *Platform) snapshotRunning(ctx context.Context, r *vmRun, k DiskDev, target string) (err error) {
	size, err := p.virtualSize(ctx, k.Path)
	if err != nil {
		return err
	}
	if err := p.qemuImg(ctx, "create", "-f", "qcow2", target, fmt.Sprint(size)); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(target)
		}
	}()
	fnode, tnode := "f-snap-"+k.ID, "snap-"+k.ID
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err = r.conn.Execute(cctx, "blockdev-add", map[string]any{
		"driver": "file", "node-name": fnode, "filename": target}, nil); err != nil {
		return err
	}
	defer func() {
		dctx, c := context.WithTimeout(context.Background(), 15*time.Second)
		defer c()
		_ = r.conn.Execute(dctx, "blockdev-del", map[string]any{"node-name": tnode}, nil)
		_ = r.conn.Execute(dctx, "blockdev-del", map[string]any{"node-name": fnode}, nil)
	}()
	if err = r.conn.Execute(cctx, "blockdev-add", map[string]any{
		"driver": "qcow2", "node-name": tnode, "file": fnode}, nil); err != nil {
		return err
	}
	if err = r.conn.Execute(cctx, "blockdev-backup", map[string]any{
		"job-id": backupJob, "device": k.ID, "target": tnode, "sync": "full", "auto-dismiss": false}, nil); err != nil {
		return err
	}
	defer func() {
		dctx, c := context.WithTimeout(context.Background(), 15*time.Second)
		defer c()
		_ = r.conn.Execute(dctx, "job-dismiss", map[string]any{"id": backupJob}, nil)
	}()
	deadline := time.Now().Add(30 * time.Minute)
	for {
		var jobs []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		qctx, qcancel := context.WithTimeout(ctx, 15*time.Second)
		err = r.conn.Execute(qctx, "query-jobs", nil, &jobs)
		qcancel()
		if err != nil {
			return err
		}
		found := false
		for _, j := range jobs {
			if j.ID != backupJob {
				continue
			}
			found = true
			if j.Status == "concluded" {
				if j.Error != "" {
					return errors.New("snapshot job failed: " + j.Error)
				}
				return nil
			}
		}
		if !found {
			return errors.New("snapshot job vanished")
		}
		if time.Now().After(deadline) {
			return errors.New("snapshot job did not finish in time")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-r.done:
			return errors.New("VM stopped during the snapshot")
		case <-time.After(500 * time.Millisecond):
		}
	}
}
