//go:build linux

// Package qemu implements platform.Platform with one QEMU process per VM.
package qemu

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu/qmp"
)

// MachineType is the pinned q35 machine type of every VM.
const MachineType = "pc-q35-11.1"

// Options configure a Platform.
type Options struct {
	DataDir     string // data folder; VMs in <DataDir>/vms/<name>/
	Tag         string // profile tag: bridge name, "<Tag>-t<n>" TAPs, table bridge <Tag>
	FirmwareDir string // "" = /usr/share/qemu/firmware
	QEMU        string // "" = qemu-system-x86_64 from PATH
	QEMUImg     string // "" = qemu-img from PATH
}

// vmRun is the running part of one VM.
type vmRun struct {
	cmd  *exec.Cmd
	conn *qmp.Conn
	done chan struct{} // closed when the process has been waited for
}

// Platform runs VMs as QEMU processes.
type Platform struct {
	opts Options
	fw   Firmware // OVMF code staged in <DataDir>/firmware

	mu  sync.Mutex
	run map[string]*vmRun // by VM name
	cpu map[string]cpuMark

	noKVM atomic.Bool // UseKVM(false)

	tableMu sync.Mutex // one rebuild of the bridge table at a time
}

// New finds the firmware, stages its code file and returns the Platform.
func New(opts Options) (*Platform, error) {
	if opts.FirmwareDir == "" {
		opts.FirmwareDir = "/usr/share/qemu/firmware"
	}
	if opts.QEMU == "" {
		opts.QEMU = "qemu-system-x86_64"
	}
	if opts.QEMUImg == "" {
		opts.QEMUImg = "qemu-img"
	}
	fw, err := FindFirmware(opts.FirmwareDir)
	if err != nil {
		return nil, err
	}
	fw, err = fw.stage(filepath.Join(opts.DataDir, "firmware"))
	if err != nil {
		return nil, err
	}
	p := &Platform{opts: opts, fw: fw, run: map[string]*vmRun{}}
	p.endStale()
	return p, nil
}

var _ platform.Platform = (*Platform)(nil)

// KVMUsable reports whether /dev/kvm opens read-write.
func KVMUsable() bool {
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}
