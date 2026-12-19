//go:build linux

// Package linux configures the Linux host network of a cloud.
package linux

import (
	"fmt"
	"net/netip"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// Feature is what is known about a kernel feature.
type Feature int

const (
	FeatureUnknown Feature = iota // no way to tell
	FeatureMissing
	FeaturePresent
)

// Overlap is a host address or route inside the public range.
type Overlap struct {
	Interface string
	Prefix    netip.Prefix
	Route     bool // a route, not an address
}

// Probe is what ReadProbe found on the host.
type Probe struct {
	QEMU, QEMUImg    bool   // found on PATH
	QEMUVersion      string // "" when QEMU is missing or its version is unreadable
	Tun              bool   // /dev/net/tun is a character device
	BridgeVLAN       Feature
	NFTBridge        Feature
	Overlaps         []Overlap // host addresses and routes inside the public range
	OtherProfileUnit string    // "" when the other profile's unit is not active
}

// CheckProblems turns p into problems, one per missing item, each message
// naming the item and the Arch package or kernel option.
func CheckProblems(cfg hostnet.Config, p Probe) []hostnet.Problem {
	var out []hostnet.Problem
	fatal := func(code, format string, args ...any) {
		out = append(out, hostnet.Problem{Code: code, Fatal: true, Message: fmt.Sprintf(format, args...)})
	}
	if !p.QEMU {
		fatal(hostnet.ProblemQEMUMissing, "qemu-system-x86_64 is not installed; install the package qemu-system-x86")
	}
	if p.QEMU {
		const need = "hlab needs QEMU " + qemu.MinVersion + " or newer"
		if p.QEMUVersion == "" {
			fatal(hostnet.ProblemQEMUTooOld, "could not read the version of qemu-system-x86_64; %s", need)
		} else if !qemu.AtLeast(p.QEMUVersion, qemu.MinVersion) {
			fatal(hostnet.ProblemQEMUTooOld, "QEMU %s is too old; %s", p.QEMUVersion, need)
		}
	}
	if !p.QEMUImg {
		fatal(hostnet.ProblemQEMUImgMissing, "qemu-img is not installed; install the package qemu-img")
	}
	if !p.Tun {
		fatal(hostnet.ProblemKernelFeatureMissing, "/dev/net/tun is missing; the kernel needs CONFIG_TUN (load the tun module)")
	}
	if p.BridgeVLAN == FeatureMissing {
		fatal(hostnet.ProblemKernelFeatureMissing, "the kernel has no bridge VLAN filtering; it needs CONFIG_BRIDGE_VLAN_FILTERING")
	}
	if p.NFTBridge == FeatureMissing {
		fatal(hostnet.ProblemKernelFeatureMissing, "the kernel has no nftables for bridges; it needs CONFIG_NF_TABLES_BRIDGE")
	}
	for _, o := range p.Overlaps {
		what := "address " + o.Prefix.String() + " of interface " + o.Interface
		if o.Route {
			what = "route " + o.Prefix.String() + " via interface " + o.Interface
		}
		fatal(hostnet.ProblemRangeCollision, "the public range %s collides with the host's %s", cfg.PublicRange, what)
	}
	if p.OtherProfileUnit != "" {
		fatal(hostnet.ProblemOtherInstanceRunning, "the HLab cloud of unit %s is running; stop it first", p.OtherProfileUnit)
	}
	return out
}
