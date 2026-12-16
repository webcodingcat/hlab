//go:build linux

package qemu

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/platform"
)

// VMDef is vm.json, the VM's definition: the command line is always built
// from it.
type VMDef struct {
	Name, Machine, Accel, CPU, QEMUVersion string // Accel "kvm"|"tcg", CPU "host"|"max"
	CPUs                                   int
	MemoryMB                               int64
	UserNet                                bool
	Disks                                  []DiskDev // scsi-hd on scsi0.0, by LUN
	DVDs                                   []DVDDev  // scsi-cd at scsi-id=0,lun=100 (slot 0), scsi-id=1,lun=0 (slot 1)
	NICs                                   []NICDev  // virtio-net-pci on root port rpN, each with its TAP name
	Boot                                   []platform.BootDevice
}

// DiskDev is a qcow2 disk; a non-zero Page83 gives it the volume identity.
type DiskDev struct {
	ID, Path string
	LUN      int
	Page83   [16]byte
}

// DVDDev is a DVD drive; an empty Path is an empty drive.
type DVDDev struct {
	ID, Path string
	Slot     int
}

// NICDev is a virtio NIC on root port Port ("rp2") using the TAP device TAP.
type NICDev struct {
	ID, MAC, TAP, Port string
	Segment            platform.Segment
}

const vmDefFile = "vm.json"

// ReadVMDef reads <dir>/vm.json.
func ReadVMDef(dir string) (VMDef, error) {
	var d VMDef
	b, err := os.ReadFile(filepath.Join(dir, vmDefFile))
	if err != nil {
		return d, err
	}
	err = json.Unmarshal(b, &d)
	return d, err
}

// WriteVMDef writes <dir>/vm.json atomically: vm.json.tmp, then rename.
func WriteVMDef(dir string, d VMDef) error {
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, vmDefFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, vmDefFile))
}
