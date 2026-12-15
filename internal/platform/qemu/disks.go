//go:build linux

package qemu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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
	if format != "raw" && format != "qcow2" {
		return fmt.Errorf("ImportImage: unknown image format %q", format)
	}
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

// CreateDisk creates the qcow2 disk path of sizeBytes. With from it is a
// copy-on-write child of that disk and sizeBytes (when above 0) grows it.
// The disk identity (page83) is given to the guest by the command line.
func (p *Platform) CreateDisk(ctx context.Context, path string, sizeBytes int64, from string, page83 [16]byte) error {
	args := []string{"create", "-f", "qcow2"}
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

// ResizeDisk is not supported yet.
func (p *Platform) ResizeDisk(ctx context.Context, path string, sizeBytes int64) error {
	return errNotSupported
}

// Snapshot is not supported yet.
func (p *Platform) Snapshot(ctx context.Context, vm, diskPath, target string) error {
	return errNotSupported
}

// SetDiskIOPS is not supported yet.
func (p *Platform) SetDiskIOPS(ctx context.Context, vm, path string, max int) error {
	return errNotSupported
}

// CompactDisk does nothing: qcow2 stays thin.
func (p *Platform) CompactDisk(ctx context.Context, path string) error { return nil }
