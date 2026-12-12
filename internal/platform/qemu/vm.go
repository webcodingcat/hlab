//go:build linux

package qemu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/webcodingcat/hlab/internal/platform"
)

// VMDef is the content of vm.json: everything QEMU does not keep itself.
type VMDef struct {
	Name          string
	CPUs          int
	MemoryMB      int64
	DynamicMemory bool
	StopAction    platform.StopAction
	LegacyBIOS    bool     // boot with SeaBIOS: no firmware, no vars file (E68)
	Firmware      Firmware // chosen at creation; empty for LegacyBIOS
	VarsFile      string   // the VM's copy of the firmware's variable store; "" for LegacyBIOS
	Disks         []DiskDef
	NICs          []NICDef
	DVDs          map[int]string // slot -> ISO path; absent: empty
	BootOrder     []platform.BootDevice
	Machine       string // versioned machine type ("pc-q35-11.1"); "" until the first start records it
}

// DiskDef is an attached disk.
type DiskDef struct {
	LUN    int
	Path   string
	Page83 [16]byte
	IOPS   int // block I/O limit applied at start and by SetDiskIOPS; 0 = none
}

// NICDef is an attached adapter.
type NICDef struct {
	MAC     string
	Segment platform.Segment
	Port    int // PCIe root port rp<Port>, fixed at attach (3..rootPorts)
}

// RescueLUN is the platform LUN of the rescue disk (servers.rescueLUN).
const RescueLUN = 63

// scsiAddr maps a platform LUN to scsi-id and lun on bus scsi0.0: the
// rescue disk is (1, 0) because OVMF boots only LUNs 0-7 (E63).
func scsiAddr(lun int) (target, unit int) {
	if lun == RescueLUN {
		return 1, 0
	}
	return 0, lun
}

// freePort returns the lowest root port 3..rootPorts no NIC of d uses.
func freePort(d *VMDef) (int, error) {
	used := map[int]bool{}
	for _, n := range d.NICs {
		used[n.Port] = true
	}
	for i := 3; i <= rootPorts; i++ {
		if !used[i] {
			return i, nil
		}
	}
	return 0, fmt.Errorf("at most %d adapters", rootPorts-2)
}

// statePath is the saved state file of the VM.
func (p *Platform) statePath(name string) string {
	return filepath.Join(p.vmDir(name), "saved.state")
}

func (p *Platform) vmDir(name string) string { return filepath.Join(p.o.StateDir, "vms", name) }

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`+"\x00")
}

func vmErr(op string, kind platform.ErrorKind, err error) error {
	return &platform.Error{Kind: kind, Op: op, Err: err}
}

func notFound(op, name string) error {
	return vmErr(op, platform.NotFound, fmt.Errorf("vm %s does not exist", name))
}

// load reads vm.json; callers hold p.mu.
func (p *Platform) load(op, name string) (*VMDef, error) {
	if !validName(name) {
		return nil, notFound(op, name)
	}
	b, err := os.ReadFile(filepath.Join(p.vmDir(name), "vm.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, notFound(op, name)
	}
	if err != nil {
		return nil, vmErr(op, platform.Failed, err)
	}
	var d VMDef
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, vmErr(op, platform.Failed, fmt.Errorf("vm.json of %s: %w", name, err))
	}
	// vm.json of phase 31 has no ports: give them in list order.
	var fresh bool
	for i := range d.NICs {
		if d.NICs[i].Port == 0 {
			port, err := freePort(&d)
			if err != nil {
				return nil, vmErr(op, platform.Failed, err)
			}
			d.NICs[i].Port = port
			fresh = true
		}
	}
	if fresh {
		if err := p.save(op, &d); err != nil {
			return nil, err
		}
	}
	return &d, nil
}

// save writes vm.json atomically; callers hold p.mu.
func (p *Platform) save(op string, d *VMDef) error {
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return vmErr(op, platform.Failed, err)
	}
	dir := p.vmDir(d.Name)
	tmp := filepath.Join(dir, "vm.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, "vm.json")); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	return nil
}

// running reports whether the pid file of the VM names a live process.
func (p *Platform) running(name string) bool {
	b, err := os.ReadFile(filepath.Join(p.o.RuntimeDir, "qmp", name+".pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && pid > 0 && syscall.Kill(pid, 0) == nil
}

// stopped loads the VM and refuses a running one.
func (p *Platform) stopped(op, name string) (*VMDef, error) {
	d, err := p.load(op, name)
	if err != nil {
		return nil, err
	}
	if p.running(name) {
		return nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is running", name))
	}
	if p.saved(name) {
		return nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is saved", name))
	}
	return d, nil
}

// editable loads the VM for a change of its devices. For a running VM it
// also returns its process, whose QMP the change goes through; nil when the
// VM is stopped.
func (p *Platform) editable(op, name string) (*VMDef, *proc, error) {
	d, err := p.load(op, name)
	if err != nil {
		return nil, nil, err
	}
	pr := p.proc(name)
	if pr == nil {
		if p.running(name) {
			return nil, nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s runs outside this process", name))
		}
		if p.saved(name) {
			return nil, nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is saved", name))
		}
		return d, nil, nil
	}
	if pr.qmp.Load() == nil {
		return nil, nil, vmErr(op, platform.InvalidState, fmt.Errorf("vm %s is starting", name))
	}
	return d, pr, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// CreateVM writes the definition with a copy of the firmware's variable
// store.
func (p *Platform) CreateVM(ctx context.Context, spec platform.VMSpec) error {
	const op = "CreateVM"
	if !validName(spec.Name) {
		return vmErr(op, platform.Failed, fmt.Errorf("invalid vm name %q", spec.Name))
	}
	var fw Firmware
	if !spec.LegacyBIOS {
		var err error
		if fw, err = FindFirmware(FirmwareDirs); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	dir := p.vmDir(spec.Name)
	if _, err := os.Stat(filepath.Join(dir, "vm.json")); err == nil {
		return vmErr(op, platform.Failed, fmt.Errorf("vm %s exists", spec.Name))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	d := &VMDef{Name: spec.Name, CPUs: spec.CPUs, MemoryMB: spec.MemoryMB, DynamicMemory: spec.DynamicMemory,
		StopAction: spec.StopAction, LegacyBIOS: spec.LegacyBIOS, Firmware: fw}
	if !spec.LegacyBIOS {
		d.VarsFile = filepath.Join(dir, "vars.fd")
		_ = os.Remove(d.VarsFile)
		if err := copyFile(fw.Vars, d.VarsFile); err != nil {
			_ = os.RemoveAll(dir)
			return vmErr(op, platform.Failed, fmt.Errorf("copy firmware variables: %w", err))
		}
	}
	if err := p.save(op, d); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	return nil
}

// LegacyBIOS reports whether the VM is recorded to boot with SeaBIOS.
func (p *Platform) LegacyBIOS(ctx context.Context, name string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.load("LegacyBIOS", name)
	if err != nil {
		return false, err
	}
	return d.LegacyBIOS, nil
}

// SetVM changes CPUs, memory and the boot mode of a stopped VM. Switching
// to UEFI creates the vars file, switching to BIOS removes it.
func (p *Platform) SetVM(ctx context.Context, name string, spec platform.VMSpec) error {
	const op = "SetVM"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.stopped(op, name)
	if err != nil {
		return err
	}
	d.CPUs, d.MemoryMB, d.DynamicMemory = spec.CPUs, spec.MemoryMB, spec.DynamicMemory
	if spec.LegacyBIOS != d.LegacyBIOS {
		if spec.LegacyBIOS {
			_ = os.Remove(d.VarsFile)
			d.Firmware, d.VarsFile = Firmware{}, ""
		} else {
			fw, err := FindFirmware(FirmwareDirs)
			if err != nil {
				return vmErr(op, platform.Failed, err)
			}
			vars := filepath.Join(p.vmDir(name), "vars.fd")
			_ = os.Remove(vars)
			if err := copyFile(fw.Vars, vars); err != nil {
				return vmErr(op, platform.Failed, fmt.Errorf("copy firmware variables: %w", err))
			}
			d.Firmware, d.VarsFile = fw, vars
		}
		d.LegacyBIOS = spec.LegacyBIOS
	}
	return p.save(op, d)
}

// DeleteVM ends a live QEMU process of the VM, like Hyper-V turns it off,
// and removes the VM's folder with the saved state; its disks stay.
func (p *Platform) DeleteVM(ctx context.Context, name string) error {
	const op = "DeleteVM"
	p.mu.Lock()
	_, err := p.load(op, name)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	// Without p.mu, so other VMs are not held up while QEMU ends. reap has
	// deleted the taps when done is closed.
	if pr := p.proc(name); pr != nil {
		p.stop(ctx, pr)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.RemoveAll(p.vmDir(name)); err != nil {
		return vmErr(op, platform.Failed, err)
	}
	return nil
}

// VMs returns the sorted names of the VMs starting with prefix.
func (p *Platform) VMs(ctx context.Context, prefix string) ([]string, error) {
	ents, err := os.ReadDir(filepath.Join(p.o.StateDir, "vms"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, vmErr("VMs", platform.Failed, err)
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		if _, err := os.Stat(filepath.Join(p.vmDir(e.Name()), "vm.json")); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// SetStopAction records the action; hlabd stops the VMs itself.
func (p *Platform) SetStopAction(ctx context.Context, name string, a platform.StopAction) error {
	const op = "SetStopAction"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.load(op, name)
	if err != nil {
		return err
	}
	d.StopAction = a
	return p.save(op, d)
}

// AttachNIC records the adapter; on a running VM it is hot-added first.
func (p *Platform) AttachNIC(ctx context.Context, vm string, nic platform.NICSpec) error {
	const op = "AttachNIC"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, pr, err := p.editable(op, vm)
	if err != nil {
		return err
	}
	mac := nic.MAC.String()
	for _, n := range d.NICs {
		if n.MAC == mac {
			return vmErr(op, platform.Failed, fmt.Errorf("vm %s already has an adapter with MAC %s", vm, mac))
		}
	}
	port, err := freePort(d)
	if err != nil {
		return vmErr(op, platform.Failed, err)
	}
	if pr != nil {
		if err := p.hotAttachNIC(ctx, pr, mac, nic.Segment, port); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	d.NICs = append(d.NICs, NICDef{MAC: mac, Segment: nic.Segment, Port: port})
	return p.save(op, d)
}

// DetachNIC removes the adapter with MAC mac.
func (p *Platform) DetachNIC(ctx context.Context, vm, mac string) error {
	const op = "DetachNIC"
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return vmErr(op, platform.Failed, err)
	}
	p.mu.Lock()
	d, pr, err := p.editable(op, vm)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	var port int
	for _, n := range d.NICs {
		if n.MAC == hw.String() {
			port = n.Port
		}
	}
	if port == 0 {
		return vmErr(op, platform.NotFound, fmt.Errorf("vm %s has no adapter with MAC %s", vm, mac))
	}
	// The removal of a running VM's adapter can take two minutes: p.mu is
	// not held, vm.json is read again afterwards.
	if pr != nil {
		if err := p.hotDetachNIC(ctx, pr, hw.String(), port); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err = p.load(op, vm)
	if err != nil {
		return err
	}
	for i, n := range d.NICs {
		if n.MAC == hw.String() {
			d.NICs = append(d.NICs[:i], d.NICs[i+1:]...)
			return p.save(op, d)
		}
	}
	return nil
}

// SetNICDeny does nothing: the isolation of the bridge ports replaces the
// deny list. NotFound when no adapter has the MAC.
func (p *Platform) SetNICDeny(ctx context.Context, vm, mac string, deny []net.HardwareAddr) error {
	const op = "SetNICDeny"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.load(op, vm)
	if err != nil {
		return err
	}
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return vmErr(op, platform.Failed, err)
	}
	for _, n := range d.NICs {
		if n.MAC == hw.String() {
			return nil
		}
	}
	return vmErr(op, platform.NotFound, fmt.Errorf("vm %s has no adapter with MAC %s", vm, mac))
}

// AttachDisk records the disk with its identifier; on a running VM it is
// hot-added first. A disk already attached at lun with the same path is
// left as it is, also on a saved VM (as on Hyper-V).
func (p *Platform) AttachDisk(ctx context.Context, vm, path string, lun int) error {
	const op = "AttachDisk"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.load(op, vm)
	if err != nil {
		return err
	}
	for _, x := range d.Disks {
		if x.LUN == lun && x.Path == path {
			return nil
		}
	}
	d, pr, err := p.editable(op, vm)
	if err != nil {
		return err
	}
	for _, x := range d.Disks {
		if x.LUN == lun || x.Path == path {
			return vmErr(op, platform.Failed, fmt.Errorf("vm %s already has lun %d or disk %s", vm, x.LUN, x.Path))
		}
	}
	id, err := readDiskID(path)
	if err != nil {
		return vmErr(op, platform.Failed, err)
	}
	def := DiskDef{LUN: lun, Path: path, Page83: id}
	if pr != nil {
		if err := p.hotAttachDisk(ctx, pr, d, def); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	d.Disks = append(d.Disks, def)
	return p.save(op, d)
}

// DetachDisk removes the disk.
func (p *Platform) DetachDisk(ctx context.Context, vm, path string) error {
	const op = "DetachDisk"
	p.mu.Lock()
	d, pr, err := p.editable(op, vm)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	lun := -1
	for _, x := range d.Disks {
		if x.Path == path {
			lun = x.LUN
		}
	}
	if lun < 0 {
		return vmErr(op, platform.NotFound, fmt.Errorf("disk %s is not attached to vm %s", path, vm))
	}
	// Up to 30 s for the guest: p.mu is not held, vm.json is read again.
	if pr != nil {
		if err := p.hotDetachDisk(ctx, pr, lun); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err = p.load(op, vm)
	if err != nil {
		return err
	}
	for i, x := range d.Disks {
		if x.Path == path {
			d.Disks = append(d.Disks[:i], d.Disks[i+1:]...)
			return p.save(op, d)
		}
	}
	return nil
}

// SetDVD records the ISO of slot 0 or 1; "" ejects. A running VM changes
// the medium first.
func (p *Platform) SetDVD(ctx context.Context, vm string, slot int, iso string) error {
	const op = "SetDVD"
	if slot != 0 && slot != 1 {
		return vmErr(op, platform.Failed, fmt.Errorf("dvd slot %d is not 0 or 1", slot))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	d, pr, err := p.editable(op, vm)
	if err != nil {
		return err
	}
	if pr != nil {
		if err := p.hotSetDVD(ctx, pr, slot, iso); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	if iso == "" {
		delete(d.DVDs, slot)
	} else {
		if d.DVDs == nil {
			d.DVDs = map[int]string{}
		}
		d.DVDs[slot] = iso
	}
	return p.save(op, d)
}

// SetBootOrder records the boot order; a running VM takes it at once.
func (p *Platform) SetBootOrder(ctx context.Context, vm string, order []platform.BootDevice) error {
	const op = "SetBootOrder"
	p.mu.Lock()
	defer p.mu.Unlock()
	d, pr, err := p.editable(op, vm)
	if err != nil {
		return err
	}
	if pr != nil {
		if err := p.hotSetBootOrder(ctx, pr, d, order); err != nil {
			return vmErr(op, platform.Failed, err)
		}
	}
	d.BootOrder = append([]platform.BootDevice(nil), order...)
	return p.save(op, d)
}
