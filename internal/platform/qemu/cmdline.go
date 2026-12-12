//go:build linux

package qemu

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// rootPorts is the number of PCIe root ports: one for the disk controller,
// one for the DVD controller, the rest for adapters and hot-add.
const rootPorts = 16

func (p *Platform) sockPath(name, ext string) string {
	return filepath.Join(p.o.RuntimeDir, "qmp", name+"."+ext)
}

// wwn is the NAA identifier of a disk: 0x5000 followed by the last 6 bytes
// of its page 83 identifier, the volume ID (E49). Zero when unset.
func wwn(id [16]byte) uint64 {
	if id == [16]byte{} {
		return 0
	}
	var tail uint64
	for _, b := range id[10:] {
		tail = tail<<8 | uint64(b)
	}
	return 0x5000<<48 | tail
}

// cmdline builds the arguments of qemu-system-x86_64 for d; taps[i] is the
// tap device of d.NICs[i]; the machine type is d.Machine, or q35 when it is
// not recorded yet. I/O limits are applied after the start. incoming, when
// not empty, is the saved state to resume from. QEMU stays in the foreground.
func (p *Platform) cmdline(d *VMDef, taps []string, incoming string) ([]string, error) {
	fw := d.Firmware
	mt := d.Machine
	if mt == "" {
		mt = "q35"
	}
	machine := mt + ",accel=kvm,pflash0=fwc,pflash1=fwv"
	if fw.RequiresSMM {
		machine = mt + ",smm=on,accel=kvm,pflash0=fwc,pflash1=fwv"
	}
	if d.LegacyBIOS {
		machine = mt + ",accel=kvm"
	}
	a := []string{
		"-name", d.Name,
		"-machine", machine,
	}
	if fw.RequiresSMM && !d.LegacyBIOS {
		a = append(a, "-global", "driver=cfi.pflash01,property=secure,value=on")
	}
	a = append(a,
		"-cpu", "host",
		"-m", strconv.FormatInt(d.MemoryMB, 10),
		"-smp", strconv.Itoa(d.CPUs),
		"-nodefaults",
		"-display", "none",
	)
	if d.LegacyBIOS {
		// SeaBIOS is built in; the display device keeps Debian 13 images
		// from resetting in a loop (E68).
		a = append(a, "-device", "VGA")
	} else {
		a = append(a,
			"-blockdev", "driver=file,filename="+fw.Code+",node-name=fwc-f,read-only=on",
			"-blockdev", "driver="+fw.CodeFormat+",file=fwc-f,node-name=fwc,read-only=on",
			"-blockdev", "driver=file,filename="+d.VarsFile+",node-name=fwv-f",
			"-blockdev", "driver="+fw.VarsFormat+",file=fwv-f,node-name=fwv",
		)
	}
	for i := 1; i <= rootPorts; i++ {
		a = append(a, "-device", fmt.Sprintf("pcie-root-port,id=rp%d,bus=pcie.0,chassis=%d,slot=%d", i, i, i))
	}
	a = append(a,
		"-device", "virtio-scsi-pci,id=scsi0,bus=rp1",
		"-device", "virtio-scsi-pci,id=scsi1,bus=rp2",
	)

	boot := map[string]int{}
	for i, b := range d.BootOrder {
		boot[b.Kind+":"+strconv.Itoa(b.Slot)] = i
	}
	bootindex := func(kind string, slot int) string {
		if i, ok := boot[kind+":"+strconv.Itoa(slot)]; ok {
			return ",bootindex=" + strconv.Itoa(i)
		}
		return ""
	}

	for _, dk := range d.Disks {
		n := fmt.Sprintf("disk%d", dk.LUN)
		a = append(a,
			"-blockdev", "driver=file,filename="+dk.Path+",node-name="+n+"-f",
			"-blockdev", "driver=qcow2,file="+n+"-f,node-name="+n,
		)
		target, unit := scsiAddr(dk.LUN)
		dev := fmt.Sprintf("scsi-hd,bus=scsi0.0,scsi-id=%d,lun=%d,drive=%s,id=%s", target, unit, n, n)
		if w := wwn(dk.Page83); w != 0 {
			dev += fmt.Sprintf(",wwn=0x%x", w)
		}
		a = append(a, "-device", dev+bootindex("disk", dk.LUN))
	}
	for slot := 0; slot <= 1; slot++ {
		dev := fmt.Sprintf("scsi-cd,bus=scsi1.0,scsi-id=0,lun=%d,id=cd%d", slot, slot)
		if iso := d.DVDs[slot]; iso != "" {
			n := fmt.Sprintf("cd%d", slot)
			a = append(a,
				"-blockdev", "driver=file,filename="+iso+",node-name="+n+"-f,read-only=on",
				"-blockdev", "driver=raw,file="+n+"-f,node-name="+n+"-m,read-only=on",
			)
			dev += ",drive=" + n + "-m"
		}
		a = append(a, "-device", dev+bootindex("dvd", slot))
	}
	for i, n := range d.NICs {
		a = append(a,
			"-netdev", fmt.Sprintf("tap,id=n%d,ifname=%s,script=no,downscript=no", n.Port, taps[i]),
			"-device", fmt.Sprintf("virtio-net-pci,netdev=n%d,bus=rp%d,id=nic%d,mac=%s", n.Port, n.Port, n.Port, n.MAC),
		)
	}
	if incoming != "" {
		a = append(a, "-incoming", "exec:cat "+shellQuote(incoming))
	}
	a = append(a,
		"-qmp", "unix:"+p.sockPath(d.Name, "sock")+",server=on,wait=off",
		"-vnc", "unix:"+p.sockPath(d.Name, "vnc"),
		"-pidfile", p.sockPath(d.Name, "pid"),
		"-serial", "file:"+filepath.Join(p.vmDir(d.Name), "serial.log"),
	)
	return a, nil
}

// shellQuote makes s one word for /bin/sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
