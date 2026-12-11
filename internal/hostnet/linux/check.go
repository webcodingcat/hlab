//go:build linux

package linux

import (
	"context"
	"fmt"

	"golang.org/x/sys/unix"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
	"github.com/webcodingcat/hlab/internal/profile"
)

// kvmGetAPIVersion is the KVM_GET_API_VERSION ioctl; KVM answers 12.
const kvmGetAPIVersion = 0xAE00

// Check reports every problem it finds; all are fatal.
func (h *HostNet) Check(ctx context.Context, cfg hostnet.Config) []hostnet.Problem {
	var out []hostnet.Problem
	add := func(code, format string, args ...any) {
		out = append(out, hostnet.Problem{Code: code, Message: fmt.Sprintf(format, args...), Fatal: true})
	}

	if err := h.checkKVM(); err != nil {
		add(hostnet.ProblemKVMMissing, "KVM is not usable (%s): %v; enable virtualization in the firmware and load the kvm module", h.o.KVMDevice, err)
	}

	qemuOK := true
	for _, p := range []struct{ prog, pkg string }{
		{"qemu-system-x86_64", "qemu-system-x86 (Debian, Ubuntu, Arch)"},
		{"qemu-img", "qemu-utils (Debian, Ubuntu) or qemu-img (Arch)"},
	} {
		if _, err := h.o.LookPath(p.prog); err != nil {
			qemuOK = false
			add(hostnet.ProblemQEMUMissing, "%s not found; install the package %s", p.prog, p.pkg)
		}
	}
	if qemuOK {
		if outb, err := h.o.Run(ctx, "qemu-system-x86_64", "--version"); err != nil {
			add(hostnet.ProblemQEMUMissing, "qemu-system-x86_64 does not run: %v", err)
		} else if v, err := qemu.ParseVersion(outb); err != nil {
			add(hostnet.ProblemQEMUMissing, "qemu-system-x86_64: %v", err)
		} else if v.Less(qemu.MinVersion) {
			add(hostnet.ProblemQEMUTooOld, "QEMU %s is too old; hlab needs %d.%d or newer", v, qemu.MinVersion.Major, qemu.MinVersion.Minor)
		}
	}

	if _, err := qemu.FindFirmware(h.o.FirmwareDirs); err != nil {
		add(hostnet.ProblemFirmwareMissing, "UEFI firmware (OVMF) not found; install the package ovmf (Debian, Ubuntu) or edk2-ovmf (Arch): %v", err)
	}

	servers, err := h.o.ResolvedDNS(ctx)
	if err != nil {
		add(hostnet.ProblemDNSNoUpstream, "%v", errNoResolved)
	} else if len(upstreams(servers, h.linkIndex(), false)) == 0 {
		add(hostnet.ProblemDNSNoUpstream, "systemd-resolved lists no name server other than loopback and link-local; configure one on a network interface")
	}

	if prefixes, err := h.o.HostPrefixes(ctx); err != nil {
		add(hostnet.ProblemRangeCollision, "cannot read the host's addresses and routes: %v", err)
	} else {
		tag := cfg.SwitchName
		for _, p := range prefixes {
			if p.Prefix.Bits() == 0 || !p.Prefix.Overlaps(cfg.PublicRange) || ownInterface(p.Interface, tag) {
				continue
			}
			what := "address"
			if p.Route {
				what = "route"
			}
			add(hostnet.ProblemRangeCollision, "the %s %s of interface %s overlaps the public range %s", what, p.Prefix, p.Interface, cfg.PublicRange)
		}
	}

	if running, err := h.o.OtherProfileRunning(ctx); err != nil {
		add(hostnet.ProblemOtherInstanceRunning, "cannot tell whether the other instance %s.service runs: %v", profile.Other().ServiceName, err)
	} else if running {
		add(hostnet.ProblemOtherInstanceRunning, "the other instance %s.service is running; stop it first", profile.Other().ServiceName)
	}
	return out
}

func (h *HostNet) checkKVM() error {
	fd, err := unix.Open(h.o.KVMDevice, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()
	if _, err := unix.IoctlRetInt(fd, kvmGetAPIVersion); err != nil {
		return fmt.Errorf("does not answer as KVM: %w", err)
	}
	return nil
}

// ownInterface reports whether name is one of the profile's own links
// (<tag>, <tag>0, <tag>-host).
func ownInterface(name, tag string) bool {
	return tag != "" && (name == tag || name == tag+"0" || name == tag+"-host")
}
