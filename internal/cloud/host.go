package cloud

import (
	"net"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform"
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
}
