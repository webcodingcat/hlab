//go:build linux

// Package linux implements hostnet.HostNet on a Linux host: host checks and
// name resolution through systemd-resolved.
package linux

import (
	"context"
	"errors"
	"net/netip"
	"os/exec"
	"sync"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// DNSServer is one name server of systemd-resolved.
type DNSServer struct {
	IfIndex int // 0: global
	Addr    netip.Addr
	Port    uint16 // 0 means 53
}

// NamedPrefix is an address or route of the host.
type NamedPrefix struct {
	Interface string // interface name, or route
	Route     bool
	Prefix    netip.Prefix
}

// Options configures a HostNet. Facts left nil or empty are those of the
// real host.
type Options struct {
	StateDir string

	KVMDevice           string // "" = /dev/kvm
	LookPath            func(file string) (string, error)
	Run                 func(ctx context.Context, name string, args ...string) ([]byte, error)
	FirmwareDirs        []string                                         // nil = qemu.FirmwareDirs
	ResolvedDNS         func(ctx context.Context) ([]DNSServer, error)   // nil = resolve1 Manager.DNSEx
	OtherProfileRunning func(ctx context.Context) (bool, error)          // nil = ActiveState of the other unit
	HostPrefixes        func(ctx context.Context) ([]NamedPrefix, error) // nil = netlink addresses and routes
}

// HostNet is the host network of one profile.
type HostNet struct {
	o Options

	mu      sync.Mutex
	tag     string // profile tag, set by Up
	link    int    // ifindex of the hlab link in resolved; 0: not up
	appl    netip.Addr
	domains []string // base zones
	zones   []string
}

// New returns a HostNet with the real host's facts for what o leaves open.
func New(o Options) *HostNet {
	if o.KVMDevice == "" {
		o.KVMDevice = "/dev/kvm"
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.Run == nil {
		o.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).Output()
		}
	}
	if o.FirmwareDirs == nil {
		o.FirmwareDirs = qemu.FirmwareDirs
	}
	h := &HostNet{o: o}
	if o.ResolvedDNS == nil {
		h.o.ResolvedDNS = readResolvedDNS
	}
	if o.OtherProfileRunning == nil {
		h.o.OtherProfileRunning = otherProfileRunning
	}
	if o.HostPrefixes == nil {
		h.o.HostPrefixes = hostPrefixes
	}
	return h
}

// WatchWSL does nothing on Linux.
func (h *HostNet) WatchWSL(context.Context, func(hostnet.WSLInfo)) {}

// TrustCA is not available on Linux yet.
func (h *HostNet) TrustCA(context.Context, []byte, bool) error {
	return errors.New("not available on Linux yet")
}
