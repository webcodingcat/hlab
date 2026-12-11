//go:build linux

package qemu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

// Snapshot copies the disk to the standalone qcow2 file target: a backup job
// of the running VM's disk, qemu-img convert for a stopped one. The copy has
// no identifier file.
func (p *Platform) Snapshot(ctx context.Context, vm, diskPath, target string) error {
	const op = "Snapshot"
	p.mu.Lock()
	d, err := p.load(op, vm)
	if err != nil {
		p.mu.Unlock()
		return err
	}
	q, err := p.liveQMP(op, vm)
	saved := q == nil && p.saved(vm)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	if saved {
		return vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is saved", vm))
	}
	lun := -1
	for _, dk := range d.Disks {
		if dk.Path == diskPath {
			lun = dk.LUN
		}
	}
	if lun < 0 {
		return vmErr(op, platform.NotFound, fmt.Errorf("vm %s has no disk %s", vm, diskPath))
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	if _, err := os.Stat(target); err == nil {
		return vmErr(op, platform.Failed, fmt.Errorf("target %s exists", target))
	}
	if q == nil {
		err = qemuImg(ctx, op, "convert", "-O", "qcow2", diskPath, target)
	} else {
		err = backup(ctx, q, fmt.Sprintf("disk%d", lun), target)
		if err != nil {
			err = vmErr(op, platform.Failed, err)
		}
	}
	if err != nil {
		_ = os.Remove(target)
	}
	return err
}

// waitJob polls query-jobs until job id is concluded, dismisses it and
// returns its error.
func waitJob(ctx context.Context, q *QMP, id string) error {
	for {
		var jobs []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := q.Execute(ctx, "query-jobs", nil, &jobs); err != nil {
			return err
		}
		for _, j := range jobs {
			if j.ID != id || j.Status != "concluded" {
				continue
			}
			_ = q.Execute(ctx, "job-dismiss", map[string]any{"id": id}, nil)
			if j.Error != "" {
				return errors.New(j.Error)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// backup writes a full copy of node to a new qcow2 file target.
func backup(ctx context.Context, q *QMP, node, target string) (err error) {
	var nodes []struct {
		NodeName string `json:"node-name"`
		Image    struct {
			Size int64 `json:"virtual-size"`
		} `json:"image"`
	}
	if err := q.Execute(ctx, "query-named-block-nodes", nil, &nodes); err != nil {
		return err
	}
	var size int64
	for _, n := range nodes {
		if n.NodeName == node {
			size = n.Image.Size
		}
	}
	if size == 0 {
		return fmt.Errorf("block node %s not found", node)
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_ = f.Close()
	tag := strconv.FormatInt(time.Now().UnixNano(), 36)
	file, tnode, create, job := "bkf"+tag, "bk"+tag, "bkc"+tag, "bkj"+tag
	if err := q.Execute(ctx, "blockdev-add", map[string]any{
		"driver": "file", "node-name": file, "filename": target}, nil); err != nil {
		return err
	}
	var added bool
	defer func() {
		// The context may have ended: clean up with a fresh one.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if added {
			_ = q.Execute(cctx, "blockdev-del", map[string]any{"node-name": tnode}, nil)
		}
		_ = q.Execute(cctx, "blockdev-del", map[string]any{"node-name": file}, nil)
	}()
	if err := q.Execute(ctx, "blockdev-create", map[string]any{
		"job-id":  create,
		"options": map[string]any{"driver": "qcow2", "file": file, "size": size},
	}, nil); err != nil {
		return err
	}
	if err := waitJob(ctx, q, create); err != nil {
		return err
	}
	if err := q.Execute(ctx, "blockdev-add", map[string]any{
		"driver": "qcow2", "node-name": tnode, "file": file}, nil); err != nil {
		return err
	}
	added = true
	if err := q.Execute(ctx, "blockdev-backup", map[string]any{
		"job-id": job, "device": node, "target": tnode, "sync": "full", "auto-dismiss": false}, nil); err != nil {
		return err
	}
	return waitJob(ctx, q, job)
}
