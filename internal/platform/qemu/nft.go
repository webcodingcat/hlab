//go:build linux

package qemu

import (
	"net"

	"github.com/google/nftables"
	"github.com/google/nftables/expr"
)

// NFT is the part of *nftables.Conn used here; tests pass a fake.
type NFT interface {
	ListTablesOfFamily(f nftables.TableFamily) ([]*nftables.Table, error)
	AddTable(t *nftables.Table) *nftables.Table
	DelTable(t *nftables.Table)
	AddChain(c *nftables.Chain) *nftables.Chain
	AddRule(r *nftables.Rule) *nftables.Rule
	Flush() error
}

// PortMAC is a guest port and the only source MAC it may send.
type PortMAC struct {
	Port string
	MAC  net.HardwareAddr
}

// bridgeTable returns the table bridge <tag> when it exists.
func bridgeTable(c NFT, tag string) (*nftables.Table, error) {
	tables, err := c.ListTablesOfFamily(nftables.TableFamilyBridge)
	if err != nil {
		return nil, err
	}
	for _, t := range tables {
		if t.Name == tag {
			return t, nil
		}
	}
	return nil, nil
}

// ApplyBridgeTable replaces table bridge <tag> (prerouting: drop a frame from
// a guest port whose source MAC is not the port's); no other table is touched.
func ApplyBridgeTable(c NFT, tag string, guests []PortMAC) error {
	old, err := bridgeTable(c, tag)
	if err != nil {
		return err
	}
	if old != nil {
		c.DelTable(old)
	}
	t := c.AddTable(&nftables.Table{Family: nftables.TableFamilyBridge, Name: tag})
	ch := c.AddChain(&nftables.Chain{
		Name:     "prerouting",
		Table:    t,
		Type:     nftables.ChainTypeFilter,
		Hooknum:  nftables.ChainHookPrerouting,
		Priority: nftables.ChainPriorityFilter,
	})
	for _, g := range guests {
		ifn := make([]byte, 16) // exact match: NUL padded
		copy(ifn, g.Port)
		c.AddRule(&nftables.Rule{Table: t, Chain: ch, Exprs: []expr.Any{
			&expr.Meta{Key: expr.MetaKeyIIFNAME, Register: 1},
			&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ifn},
			&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseLLHeader, Offset: 6, Len: 6},
			&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: []byte(g.MAC)},
			&expr.Verdict{Kind: expr.VerdictDrop},
		}})
	}
	return c.Flush()
}

// DeleteBridgeTable deletes table bridge <tag>; a missing table is no error.
func DeleteBridgeTable(c NFT, tag string) error {
	t, err := bridgeTable(c, tag)
	if err != nil || t == nil {
		return err
	}
	c.DelTable(t)
	return c.Flush()
}
