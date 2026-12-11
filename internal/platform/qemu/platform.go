//go:build linux

package qemu

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/webcodingcat/hlab/internal/platform"
)

// Options configure the platform.
type Options struct {
	DataDir    string // data folder: disks
	StateDir   string // state folder; VM definitions in <StateDir>/vms/<name>/vm.json
	RuntimeDir string // QMP and VNC sockets, pid files: <RuntimeDir>/qmp/
	Bridge     string // the profile's tag
}

// Platform implements the VM definitions and disks of platform.Platform on
// QEMU. Processes, switches, power and the console follow with the running
// part of the package.
type Platform struct {
	o  Options
	mu sync.Mutex // guards every vm.json

	pm     sync.Mutex // guards procs and tapSeq
	procs  map[string]*proc
	tapSeq int
}

// New creates <RuntimeDir>/qmp and removes the taps of the bridge a crash
// left behind.
func New(o Options) (platform.Platform, error) {
	if o.DataDir == "" || o.StateDir == "" || o.RuntimeDir == "" || o.Bridge == "" {
		return nil, fmt.Errorf("qemu platform: DataDir, StateDir, RuntimeDir and Bridge are required")
	}
	if err := os.MkdirAll(filepath.Join(o.RuntimeDir, "qmp"), 0o755); err != nil {
		return nil, err
	}
	if err := deleteLinks(o.Bridge); err != nil {
		return nil, fmt.Errorf("remove leftover taps of %s: %w", o.Bridge, err)
	}
	return &Platform{o: o, procs: map[string]*proc{}}, nil
}

// DiskFormat is "qcow2".
func (p *Platform) DiskFormat() string { return "qcow2" }

func unavailable(op string) error {
	return &platform.Error{Kind: platform.Failed, Op: op, Err: fmt.Errorf("not available on QEMU yet")}
}

// CreateChildDisk is not available on QEMU yet.
func (p *Platform) CreateChildDisk(ctx context.Context, path, parent string) error {
	return unavailable("CreateChildDisk")
}

// ResizeDisk is not available on QEMU yet.
func (p *Platform) ResizeDisk(ctx context.Context, path string, sizeBytes int64) error {
	return unavailable("ResizeDisk")
}

// SetDiskIOPS is not available on QEMU yet.
func (p *Platform) SetDiskIOPS(ctx context.Context, vm, path string, max int) error {
	return unavailable("SetDiskIOPS")
}

// CompactDisk is not available on QEMU yet.
func (p *Platform) CompactDisk(ctx context.Context, path string) error {
	return unavailable("CompactDisk")
}

// Snapshot is not available on QEMU yet.
func (p *Platform) Snapshot(ctx context.Context, vm, diskPath, target string) error {
	return unavailable("Snapshot")
}

// MetricsAll is not available on QEMU yet.
func (p *Platform) MetricsAll(ctx context.Context, vms []string) (map[string]platform.Sample, error) {
	return nil, unavailable("MetricsAll")
}

var _ platform.Console = (*Platform)(nil)

// OpenConsole is not available on QEMU yet.
func (p *Platform) OpenConsole(ctx context.Context, vm string) (platform.ConsoleConn, error) {
	return nil, unavailable("OpenConsole")
}
