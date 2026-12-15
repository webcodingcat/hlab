package cloud

import (
	"net"
	"net/netip"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/transit"
)

// Host is what the cloud takes from the operating system of the host: the
// platform packages are chosen by the program that builds the Deps.
type Host interface {
	// NewHostNet returns the host network configuration; stateDir keeps its
	// restore data.
	NewHostNet(stateDir string) hostnet.HostNet
	// NewPlatform returns the hypervisor of the cloud's VMs.
	NewPlatform(dataDir, switchName string) (platform.Platform, error)
	// Listen listens on the management endpoint of the profile.
	Listen() (net.Listener, error)
	// FreeDisk returns the free bytes of the drive holding dir.
	FreeDisk(dir string) (uint64, error)
	// Uplink returns how the host and the appliance reach hlabd's endpoints.
	Uplink(a transit.Addrs) Uplink
}

// Uplink is how the appliance reaches the host: through the transit range
// (Windows) or through the user-mode network of QEMU (Linux).
type Uplink struct {
	UserNet        bool           // the appliance gets a user-network NIC
	APIListen      netip.AddrPort // where hlabd's API listens
	ConsoleListen  netip.AddrPort // where hlabd's console listens
	APIBackend     netip.AddrPort // what the agent proxies the API to
	ConsoleBackend netip.AddrPort // what the agent forwards the console to
}
