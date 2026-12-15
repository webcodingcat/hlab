package agent

import (
	"net/netip"

	"github.com/webcodingcat/hlab/internal/agentapi"
)

// userNetwork is the range of QEMU's user-mode network; guests must not
// reach it through the appliance.
var userNetwork = netip.MustParsePrefix("10.0.2.0/24")

// UplinkPlan is what the appliance does with its user-network NIC.
type UplinkPlan struct {
	MAC        string         // NIC to masquerade on
	Masquerade bool           // guest traffic leaving MAC is masqueraded
	Drop       []netip.Prefix // forwarded packets to these are dropped, before the masquerade
}

// CompileUplink returns the plan of cfg; ok is false when cfg.Uplink is "".
func CompileUplink(cfg agentapi.Config) (p UplinkPlan, ok bool) {
	if cfg.Uplink == "" {
		return UplinkPlan{}, false
	}
	return UplinkPlan{MAC: cfg.Uplink, Masquerade: true, Drop: []netip.Prefix{userNetwork}}, true
}
