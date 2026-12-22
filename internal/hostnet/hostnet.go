// Package hostnet describes everything on the host outside the hypervisor:
// host IP on the hlab adapter, routes, IP forwarding, outbound NAT, NRPT
// rules, WSL2 detection and forwarding, collision checks, CA trust store.
package hostnet

import (
	"context"
	"net/netip"
)

// HostNet configures the host network for one cloud.
type HostNet interface {
	// Check reports range collisions, other instances, WSL mode and dnsTunneling.
	Check(ctx context.Context, cfg Config) []Problem
	// Up sets the adapter IP, route, forwarding, NAT and base NRPT rules.
	Up(ctx context.Context, cfg Config) error
	// SetZones keeps exactly one NRPT rule per zone, idempotently.
	SetZones(ctx context.Context, zones []string) error
	// Down removes everything Up and SetZones added.
	Down(ctx context.Context) error
	// WatchWSL re-applies forwarding when WSL creates its adapter.
	WatchWSL(ctx context.Context, onChange func(WSLInfo))
	// TrustCA adds (on) or removes the CA in the host's trust store: the
	// Windows store and WSL2 distros, or the Linux system store.
	TrustCA(ctx context.Context, pem []byte, on bool) error
	// DNSServers returns the host's DNS servers: those of adapters with a
	// default route, without the hlab, WSL and loopback adapters.
	DNSServers(ctx context.Context) ([]netip.Addr, error)
}

// Config is the host side of the cloud network.
type Config struct {
	PublicRange   netip.Prefix   // from settings
	HostAddr      netip.Prefix   // 198.19.0.2/30
	ApplianceAddr netip.Addr     // 198.19.0.1
	SwitchName    string         // the profile's tag
	BaseZones     []string       // "hetzner.internal", reverse zones of PublicRange
	Agent         netip.AddrPort // the appliance's agent; Linux probes it through the bridge
}

// Problem codes reported by Check.
const (
	ProblemRangeCollision       = "range_collision"
	ProblemWinNATExists         = "winnat_exists"
	ProblemOtherInstanceRunning = "other_instance_running"
	ProblemWSLMirrored          = "wsl_mirrored"
	ProblemWSLVirtioProxy       = "wsl_virtioproxy"
	ProblemWSLDNSTunnelingOff   = "wsl_dns_tunneling_off"
	ProblemWSLModeUnsupported   = "wsl_mode_unsupported" // bridged, none
	ProblemHyperVMissing        = "hyperv_missing"

	// Linux host prerequisites.
	ProblemQEMUMissing          = "qemu_missing"           // fatal
	ProblemQEMUImgMissing       = "qemu_img_missing"       // fatal
	ProblemQEMUTooOld           = "qemu_too_old"           // fatal, QEMU below qemu.MinVersion or its version unreadable
	ProblemKernelFeatureMissing = "kernel_feature_missing" // fatal, one per feature
	ProblemFirewallBlocks       = "firewall_blocks"        // fatal, found by Up: the TCP probe through the bridge failed
)

// Problem is one finding of Check.
type Problem struct {
	Code    string // one of the Problem* constants
	Message string // English, shown as is
	Fatal   bool   // true: the cloud does not start
}

// ProblemError is a fatal problem found after Check, returned by Up.
type ProblemError struct{ Problem Problem }

func (e *ProblemError) Error() string { return e.Problem.Code + ": " + e.Problem.Message }

// WSLInfo describes the WSL2 networking of the host.
type WSLInfo struct {
	Present      bool
	Mode         string
	DNSTunneling bool
	AdapterAlias string
	Subnet       netip.Prefix
}
