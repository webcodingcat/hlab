//go:build linux

package qemu

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/webcodingcat/hlab/internal/platform"
)

// idPath is the file next to a disk that keeps its identifier (page83), the
// source of the device's wwn when the disk is attached.
func idPath(disk string) string { return disk + ".page83" }

func readDiskID(disk string) ([16]byte, error) {
	var id [16]byte
	b, err := os.ReadFile(idPath(disk))
	if errors.Is(err, os.ErrNotExist) {
		return id, nil
	}
	if err != nil {
		return id, err
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(raw) != len(id) {
		return id, fmt.Errorf("invalid disk identifier file %s", idPath(disk))
	}
	copy(id[:], raw)
	return id, nil
}

func qemuImg(ctx context.Context, op string, args ...string) error {
	out, err := exec.CommandContext(ctx, "qemu-img", args...).CombinedOutput()
	if err != nil {
		return &platform.Error{Kind: platform.Failed, Op: op,
			Err: fmt.Errorf("qemu-img %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))}
	}
	return nil
}

// CreateDisk creates a thin qcow2 disk, optionally as a copy of the base
// from resized to sizeBytes. A non-zero page83 is kept next to the disk.
func (p *Platform) CreateDisk(ctx context.Context, path string, sizeBytes int64, from string, page83 [16]byte) error {
	const op = "CreateDisk"
	fail := func(err error) error { return &platform.Error{Kind: platform.Failed, Op: op, Err: err} }
	if path == "" || (from == "" && sizeBytes <= 0) || sizeBytes < 0 {
		return fail(errors.New("path and a positive size are required"))
	}
	if _, err := os.Stat(path); err == nil {
		return fail(fmt.Errorf("disk %s exists", path))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail(err)
	}
	var err error
	if from == "" {
		err = qemuImg(ctx, op, "create", "-f", "qcow2", path, strconv.FormatInt(sizeBytes, 10))
	} else {
		if err = qemuImg(ctx, op, "convert", "-O", "qcow2", from, path); err == nil && sizeBytes > 0 {
			err = qemuImg(ctx, op, "resize", path, strconv.FormatInt(sizeBytes, 10))
		}
	}
	if err == nil && page83 != [16]byte{} {
		if werr := os.WriteFile(idPath(path), []byte(hex.EncodeToString(page83[:])+"\n"), 0o644); werr != nil {
			err = fail(werr)
		}
	}
	if err != nil {
		_ = os.Remove(path)
		_ = os.Remove(idPath(path))
	}
	return err
}

// CreateChildDisk creates the qcow2 file path on the backing file parent. The
// child has no identifier file: it gets a new one when attached.
func (p *Platform) CreateChildDisk(ctx context.Context, path, parent string) error {
	const op = "CreateChildDisk"
	if path == "" || parent == "" {
		return vmErr(op, platform.Failed, errors.New("path and parent are required"))
	}
	if _, err := os.Stat(path); err == nil {
		return vmErr(op, platform.Failed, fmt.Errorf("disk %s exists", path))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	err := qemuImg(ctx, op, "create", "-f", "qcow2", "-b", parent, "-F", "qcow2", path)
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// attachedTo returns the VM whose vm.json lists disk path, "" when none.
// Callers hold p.mu.
func (p *Platform) attachedTo(path string) (string, error) {
	names, err := p.VMs(context.Background(), "")
	if err != nil {
		return "", err
	}
	for _, n := range names {
		d, err := p.load("attachedTo", n)
		if err != nil {
			return "", err
		}
		for _, dk := range d.Disks {
			if dk.Path == path {
				return n, nil
			}
		}
	}
	return "", nil
}

// liveQMP returns the QMP connection of the running VM name, nil when it is
// not running, and an error when it runs without a connection.
func (p *Platform) liveQMP(op, name string) (*QMP, error) {
	if pr := p.proc(name); pr != nil {
		if q := pr.qmp.Load(); q != nil {
			return q, nil
		}
		return nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is starting", name))
	}
	if p.running(name) {
		return nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s runs outside this process", name))
	}
	return nil, nil
}

// ResizeDisk grows the disk: block_resize when it is attached to a running
// VM, qemu-img resize otherwise.
func (p *Platform) ResizeDisk(ctx context.Context, path string, sizeBytes int64) error {
	const op = "ResizeDisk"
	p.mu.Lock()
	defer p.mu.Unlock()
	vm, err := p.attachedTo(path)
	if err != nil {
		return vmErr(op, platform.Failed, err)
	}
	if vm != "" {
		if p.saved(vm) {
			return vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is saved", vm))
		}
		q, err := p.liveQMP(op, vm)
		if err != nil {
			return err
		}
		if q != nil {
			d, err := p.load(op, vm)
			if err != nil {
				return err
			}
			for _, dk := range d.Disks {
				if dk.Path == path {
					err := q.Execute(ctx, "block_resize", map[string]any{
						"node-name": fmt.Sprintf("disk%d", dk.LUN), "size": sizeBytes}, nil)
					if err != nil {
						return vmErr(op, platform.Failed, err)
					}
					return nil
				}
			}
		}
	}
	return qemuImg(ctx, op, "resize", path, strconv.FormatInt(sizeBytes, 10))
}

// throttle sets the limit of disk<lun> to iops I/Os of 8 KiB per second, as
// Hyper-V counts them; 0 removes it (iops_size is refused without a limit).
func throttle(ctx context.Context, q *QMP, lun, iops int) error {
	args := map[string]any{
		"id":  fmt.Sprintf("disk%d", lun),
		"bps": 0, "bps_rd": 0, "bps_wr": 0,
		"iops": iops, "iops_rd": 0, "iops_wr": 0,
	}
	if iops > 0 {
		args["iops_size"] = 8192
	}
	return q.Execute(ctx, "block_set_io_throttle", args, nil)
}

// SetDiskIOPS limits the disk of vm to max I/Os per second (0 removes the
// limit), live when the VM runs, and records it in vm.json. path "" means
// every disk.
func (p *Platform) SetDiskIOPS(ctx context.Context, vm, path string, max int) error {
	const op = "SetDiskIOPS"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.load(op, vm)
	if err != nil {
		return err
	}
	q, err := p.liveQMP(op, vm)
	if err != nil {
		return err
	}
	found := false
	for i := range d.Disks {
		dk := &d.Disks[i]
		if path != "" && dk.Path != path {
			continue
		}
		found = true
		if q != nil && dk.IOPS != max {
			if err := throttle(ctx, q, dk.LUN, max); err != nil {
				return vmErr(op, platform.Failed, err)
			}
		}
		dk.IOPS = max
	}
	if !found && path != "" {
		return vmErr(op, platform.NotFound, fmt.Errorf("vm %s has no disk %s", vm, path))
	}
	return p.save(op, d)
}

// applyIOPS sets the I/O limit of every disk of d that has one.
func (p *Platform) applyIOPS(ctx context.Context, pr *proc, d *VMDef) error {
	q := pr.qmp.Load()
	if q == nil {
		return errors.New("QMP is not connected")
	}
	for _, dk := range d.Disks {
		if dk.IOPS > 0 {
			if err := throttle(ctx, q, dk.LUN, dk.IOPS); err != nil {
				return fmt.Errorf("I/O limit of %s: %w", dk.Path, err)
			}
		}
	}
	return nil
}

// ConvertToDynamic converts the raw image src to the qcow2 file dst.
func (p *Platform) ConvertToDynamic(ctx context.Context, src, dst string) error {
	return qemuImg(ctx, "ConvertToDynamic", "convert", "-f", "raw", "-O", "qcow2", src, dst)
}

// HostResources reads memory from /proc/meminfo, the CPU count and the free
// space of the data folder.
func (p *Platform) HostResources(ctx context.Context) (platform.Resources, error) {
	const op = "HostResources"
	r := platform.Resources{LogicalCPUs: runtime.NumCPU()}
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return r, &platform.Error{Kind: platform.Failed, Op: op, Err: err}
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		fields := strings.Fields(rest)
		if !ok || len(fields) == 0 {
			continue
		}
		kb, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		switch name {
		case "MemTotal":
			r.MemoryMB = kb / 1024
		case "MemAvailable":
			r.FreeMemoryMB = kb / 1024
		}
	}
	if err := sc.Err(); err != nil {
		return r, &platform.Error{Kind: platform.Failed, Op: op, Err: err}
	}
	if err := os.MkdirAll(p.o.DataDir, 0o755); err != nil {
		return r, &platform.Error{Kind: platform.Failed, Op: op, Err: err}
	}
	var st unix.Statfs_t
	if err := unix.Statfs(p.o.DataDir, &st); err != nil {
		return r, &platform.Error{Kind: platform.Failed, Op: op, Err: err}
	}
	r.FreeDiskBytes = int64(st.Bavail) * int64(st.Bsize)
	return r, nil
}
