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
