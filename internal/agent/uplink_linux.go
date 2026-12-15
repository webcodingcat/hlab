//go:build linux

package agent

import (
	"bytes"
	"context"
	"fmt"
	"net"

	"github.com/google/nftables"
	"github.com/google/nftables/expr"
	"github.com/vishvananda/netlink"

	"github.com/webcodingcat/hlab/internal/agentapi"
)

type uplink struct{}

// NewUplink returns the Applier of table ip hlab_uplink: forwarded packets
// to the user network are dropped and guest traffic leaving the user-network
// NIC is masqueraded. The table is replaced atomically and deleted when the
// document has no Uplink.
func NewUplink() Applier { return uplink{} }

func (uplink) Name() string { return "uplink" }

func (uplink) Apply(_ context.Context, cfg agentapi.Config) error {
	plan, ok := CompileUplink(cfg)
	var nic string
	if ok {
		var err error
		if nic, err = linkByMAC(plan.MAC); err != nil {
			return fmt.Errorf("uplink: %w", err)
		}
	}

	c, err := nftables.New()
	if err != nil {
		return fmt.Errorf("uplink: %w", err)
	}
	table := &nftables.Table{Family: nftables.TableFamilyIPv4, Name: "hlab_uplink"}
	// Adding before deleting makes the delete succeed when the table does
	// not exist yet; the whole batch is one transaction.
	c.AddTable(table)
	c.DelTable(table)
	if ok {
		c.AddTable(table)
		accept := nftables.ChainPolicyAccept
		fwd := c.AddChain(&nftables.Chain{
			Table: table, Name: "forward", Type: nftables.ChainTypeFilter,
			Hooknum: nftables.ChainHookForward, Priority: nftables.ChainPriorityFilter, Policy: &accept,
		})
		for _, p := range plan.Drop {
			// ip daddr <prefix> drop
			c.AddRule(&nftables.Rule{Table: table, Chain: fwd, Exprs: []expr.Any{
				&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: 16, Len: 4},
				&expr.Bitwise{SourceRegister: 1, DestRegister: 1, Len: 4, Mask: net.CIDRMask(p.Bits(), 32), Xor: make([]byte, 4)},
				&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: p.Masked().Addr().AsSlice()},
				&expr.Verdict{Kind: expr.VerdictDrop},
			}})
		}
		if plan.Masquerade {
			post := c.AddChain(&nftables.Chain{
				Table: table, Name: "postrouting", Type: nftables.ChainTypeNAT,
				Hooknum: nftables.ChainHookPostrouting, Priority: nftables.ChainPriorityNATSource, Policy: &accept,
			})
			// oifname <nic> masquerade
			c.AddRule(&nftables.Rule{Table: table, Chain: post, Exprs: []expr.Any{
				&expr.Meta{Key: expr.MetaKeyOIFNAME, Register: 1},
				&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ifname(nic)},
				&expr.Masq{},
			}})
		}
	}
	if err := c.Flush(); err != nil {
		return fmt.Errorf("uplink: %w", err)
	}
	return nil
}

// linkByMAC returns the name of the interface with the hardware address mac.
func linkByMAC(mac string) (string, error) {
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return "", err
	}
	links, err := netlink.LinkList()
	if err != nil {
		return "", err
	}
	for _, l := range links {
		if bytes.Equal(l.Attrs().HardwareAddr, hw) {
			return l.Attrs().Name, nil
		}
	}
	return "", fmt.Errorf("no interface with MAC %s", mac)
}
