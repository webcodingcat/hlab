//go:build linux

package qemu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

var errNotSupported = errors.New("not supported on Linux yet")

// DiskExt is "qcow2".
func (p *Platform) DiskExt() string { return "qcow2" }

// qemuImg runs qemu-img; its stderr is part of the error.
func (p *Platform) qemuImg(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, p.opts.QEMUImg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("qemu-img %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// ImportImage converts the downloaded image src (format "raw" or "qcow2")
// to the qcow2 dst, through a temporary file that is renamed at the end.
func (p *Platform) ImportImage(ctx context.Context, src, format, dst string) error {
	tmp := dst + ".tmp"
	if err := p.qemuImg(ctx, "convert", "-f", format, "-O", "qcow2", src, tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// hugeDisk is the size from which a new disk gets 2 MiB clusters.
const hugeDisk = 1 << 40

// CreateDisk creates the qcow2 disk path of sizeBytes. With from it is a
// copy-on-write child of that disk and sizeBytes (when above 0) grows it.
// The disk identity (page83) is given to the guest by the command line.
func (p *Platform) CreateDisk(ctx context.Context, path string, sizeBytes int64, from string, page83 [16]byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	args := []string{"create", "-f", "qcow2"}
	if from == "" && sizeBytes >= hugeDisk {
		// An fstrim of a huge disk touches every L2 table; 64 KiB clusters
		// would grow the file by gigabytes (the storage VM's data disk).
		args = append(args, "-o", "cluster_size=2M")
	}
	if from != "" {
		abs, err := filepath.Abs(from)
		if err != nil {
			return err
		}
		args = append(args, "-b", abs, "-F", "qcow2")
	}
	args = append(args, path)
	if sizeBytes > 0 {
		args = append(args, strconv.FormatInt(sizeBytes, 10))
	}
	return p.qemuImg(ctx, args...)
}

// CreateChildDisk creates the qcow2 disk path on top of parent.
func (p *Platform) CreateChildDisk(ctx context.Context, path, parent string) error {
	return p.CreateDisk(ctx, path, 0, parent, [16]byte{})
}

// ResizeDisk grows the qcow2 disk path to sizeBytes: through block_resize
// when a running VM holds it, else with qemu-img.
func (p *Platform) ResizeDisk(ctx context.Context, path string, sizeBytes int64) error {
	if r, k := p.runningHolder(path); r != nil {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return r.conn.Execute(cctx, "block_resize", map[string]any{"node-name": k.ID, "size": sizeBytes}, nil)
	}
	return p.qemuImg(ctx, "resize", path, strconv.FormatInt(sizeBytes, 10))
}

// runningHolder finds the running VM whose vm.json lists the disk path.
func (p *Platform) runningHolder(path string) (*vmRun, DiskDev) {
	es, _ := os.ReadDir(filepath.Join(p.opts.DataDir, "vms"))
	for _, e := range es {
		r := p.running(e.Name())
		if r == nil {
			continue
		}
		if d, err := ReadVMDef(p.vmDir(e.Name())); err == nil {
			for _, k := range d.Disks {
				if k.Path == path {
					return r, k
				}
			}
		}
	}
	return nil, DiskDev{}
}

// virtualSize is the virtual size of the image path, read without a lock
// so that an image held by a running VM can be read.
func (p *Platform) virtualSize(ctx context.Context, path string) (int64, error) {
	out, err := exec.CommandContext(ctx, p.opts.QEMUImg, "info", "-U", "--output=json", path).Output()
	if err != nil {
		return 0, fmt.Errorf("qemu-img info: %w", err)
	}
	var info struct {
		Size int64 `json:"virtual-size"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		return 0, err
	}
	return info.Size, nil
}

// Snapshot copies the disk diskPath of vm to the standalone qcow2 target:
// a running VM through blockdev-backup, a stopped one with qemu-img convert.
func (p *Platform) Snapshot(ctx context.Context, vm, diskPath, target string) error {
	d, err := p.readDef("Snapshot", vm)
	if err != nil {
		return err
	}
	if r := p.running(vm); r != nil {
		for _, k := range d.Disks {
			if k.Path == diskPath {
				if err := p.snapshotRunning(ctx, r, k, target); err != nil {
					return perr(platform.Failed, "Snapshot", err)
				}
				return nil
			}
		}
		return perr(platform.NotFound, "Snapshot", fmt.Errorf("disk %s is not attached to %s", diskPath, vm))
	}
	tmp := target + ".tmp"
	if err := p.qemuImg(ctx, "convert", "-O", "qcow2", diskPath, tmp); err != nil {
		_ = os.Remove(tmp)
		return perr(platform.Failed, "Snapshot", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return perr(platform.Failed, "Snapshot", err)
	}
	return nil
}

// SetDiskIOPS limits the disk path of vm to max IOPS (0 removes the limit;
// path "" with 0 clears every limit of the VM). A running VM gets it at
// once; the limit is also kept for later starts and plugs.
func (p *Platform) SetDiskIOPS(ctx context.Context, vm, path string, max int) error {
	d, err := p.readDef("SetDiskIOPS", vm)
	if err != nil {
		return err
	}
	r := p.running(vm)
	var todo []DiskDev
	for _, k := range d.Disks {
		if k.Path == path || (path == "" && max == 0) {
			todo = append(todo, k)
		}
	}
	if len(todo) == 0 && path != "" {
		return perr(platform.NotFound, "SetDiskIOPS", fmt.Errorf("disk %s is not attached to %s", path, vm))
	}
	for _, k := range todo {
		if r != nil {
			if err := p.setThrottle(ctx, r, k, max); err != nil {
				return perr(platform.Failed, "SetDiskIOPS", err)
			}
		}
		p.mu.Lock()
		if max == 0 {
			delete(p.limits, throttleKey{vm, k.Path})
		} else {
			p.limits[throttleKey{vm, k.Path}] = max
		}
		p.mu.Unlock()
	}
	if path == "" {
		p.mu.Lock()
		for k := range p.limits {
			if k.vm == vm {
				delete(p.limits, k)
			}
		}
		p.mu.Unlock()
	}
	return nil
}

// CompactDisk rewrites the detached disk path without its unused clusters
// and empty L2 tables (the fstrim of the guest leaves them), through a
// temporary file that is renamed at the end.
func (p *Platform) CompactDisk(ctx context.Context, path string) error {
	size, err := p.virtualSize(ctx, path)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	args := []string{"convert", "-f", "qcow2", "-O", "qcow2"}
	if size >= hugeDisk {
		args = append(args, "-o", "cluster_size=2M")
	}
	if err := p.qemuImg(ctx, append(args, path, tmp)...); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
