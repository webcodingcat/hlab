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

// MachineType is the pinned q35 machine type of every new VM: the type of
// MinVersion, so that every supported QEMU knows it. Existing VMs keep the
// type in their vm.json.
const MachineType = "pc-q35-9.0"

// Options configure a Platform.
type Options struct {
	DataDir string // data folder; VMs in <DataDir>/vms/<name>/
	Tag     string // profile tag: bridge name, "<Tag>-t<n>" TAPs, table bridge <Tag>
	QEMU    string // "" = qemu-system-x86_64 from PATH
	QEMUImg string // "" = qemu-img from PATH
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

	mu  sync.Mutex
	run map[string]*vmRun // by VM name
	cpu map[string]cpuMark

	limits map[throttleKey]int // disk limits (IOPS) set by faults, in memory only

	noKVM atomic.Bool // UseKVM(false)

	tableMu sync.Mutex // one rebuild of the bridge table at a time
}

// New removes what earlier versions left of the UEFI firmware and returns the
// Platform.
func New(opts Options) (*Platform, error) {
	if opts.QEMU == "" {
		opts.QEMU = "qemu-system-x86_64"
	}
	if opts.QEMUImg == "" {
		opts.QEMUImg = "qemu-img"
	}
	p := &Platform{opts: opts, run: map[string]*vmRun{}, limits: map[throttleKey]int{}}
	p.dropFirmware()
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

// dropFirmware deletes <data>/firmware and each VM's OVMF_VARS.fd, left by
// versions that booted with UEFI.
func (p *Platform) dropFirmware() {
	_ = os.RemoveAll(filepath.Join(p.opts.DataDir, "firmware"))
	vars, _ := filepath.Glob(filepath.Join(p.opts.DataDir, "vms", "*", "OVMF_VARS.fd"))
	for _, f := range vars {
		_ = os.Remove(f)
	}
}
