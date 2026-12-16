//go:build linux

package qemu

import (
	"context"
	"time"
)

// throttleKey names one disk of one VM.
type throttleKey struct{ vm, path string }

// setThrottle sets the I/O limit of the disk k on a running VM; max 0
// removes it. Every I/O counts per 8 KiB, as on Hyper-V.
func (p *Platform) setThrottle(ctx context.Context, r *vmRun, k DiskDev, max int) error {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return r.conn.Execute(cctx, "block_set_io_throttle", map[string]any{
		"id": "dev-" + k.ID, "iops": max, "iops_size": 8192,
		"bps": 0, "bps_rd": 0, "bps_wr": 0, "iops_rd": 0, "iops_wr": 0,
	}, nil)
}

// applyThrottles sets the recorded limits of the VM's disks on the running r.
func (p *Platform) applyThrottles(ctx context.Context, name string, r *vmRun, disks []DiskDev) error {
	p.mu.Lock()
	limits := map[string]int{}
	for k, v := range p.limits {
		if k.vm == name {
			limits[k.path] = v
		}
	}
	p.mu.Unlock()
	for _, k := range disks {
		if max := limits[k.Path]; max > 0 {
			if err := p.setThrottle(ctx, r, k, max); err != nil {
				return err
			}
		}
	}
	return nil
}
