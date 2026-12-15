//go:build linux

package qemu

import (
	"fmt"
	"net"
	"reflect"
	"syscall"
	"testing"

	"github.com/google/nftables"
	"github.com/google/nftables/expr"
)

type nftKey struct {
	family nftables.TableFamily
	name   string
}

func (k nftKey) String() string { return fmt.Sprintf("%d/%s", k.family, k.name) }

// nftTable is the committed content of one table in fakeNFT.
type nftTable struct {
	chains []string
	rules  [][]expr.Any
}

// fakeNFT keeps tables like the kernel: changes are queued and applied
// atomically by Flush; deleting a missing table fails the batch with ENOENT.
type fakeNFT struct {
	tables  map[nftKey]*nftTable
	queue   []func(map[nftKey]*nftTable) error
	touched []nftKey // every table named by AddTable, DelTable, AddChain, AddRule
	flushes int
}

func newFakeNFT(existing ...nftKey) *fakeNFT {
	f := &fakeNFT{tables: map[nftKey]*nftTable{}}
	for _, k := range existing {
		f.tables[k] = &nftTable{chains: []string{"c"}, rules: [][]expr.Any{{&expr.Verdict{Kind: expr.VerdictAccept}}}}
	}
	return f
}

func keyOf(t *nftables.Table) nftKey { return nftKey{t.Family, t.Name} }

func (f *fakeNFT) ListTablesOfFamily(fam nftables.TableFamily) ([]*nftables.Table, error) {
	var out []*nftables.Table
	for k := range f.tables {
		if k.family == fam {
			out = append(out, &nftables.Table{Family: k.family, Name: k.name})
		}
	}
	return out, nil
}

func (f *fakeNFT) AddTable(t *nftables.Table) *nftables.Table {
	k := keyOf(t)
	f.touched = append(f.touched, k)
	f.queue = append(f.queue, func(s map[nftKey]*nftTable) error {
		if s[k] == nil {
			s[k] = &nftTable{}
		}
		return nil
	})
	return t
}

func (f *fakeNFT) DelTable(t *nftables.Table) {
	k := keyOf(t)
	f.touched = append(f.touched, k)
	f.queue = append(f.queue, func(s map[nftKey]*nftTable) error {
		if s[k] == nil {
			return syscall.ENOENT
		}
		delete(s, k)
		return nil
	})
}

func (f *fakeNFT) AddChain(c *nftables.Chain) *nftables.Chain {
	k := keyOf(c.Table)
	f.touched = append(f.touched, k)
	name := c.Name
	f.queue = append(f.queue, func(s map[nftKey]*nftTable) error {
		t := s[k]
		if t == nil {
			return syscall.ENOENT
		}
		for _, n := range t.chains {
			if n == name {
				return nil
			}
		}
		t.chains = append(t.chains, name)
		return nil
	})
	return c
}

func (f *fakeNFT) AddRule(r *nftables.Rule) *nftables.Rule {
	k := keyOf(r.Table)
	f.touched = append(f.touched, k)
	exprs := r.Exprs
	f.queue = append(f.queue, func(s map[nftKey]*nftTable) error {
		t := s[k]
		if t == nil {
			return syscall.ENOENT
		}
		t.rules = append(t.rules, exprs)
		return nil
	})
	return r
}

func (f *fakeNFT) Flush() error {
	f.flushes++
	next := map[nftKey]*nftTable{}
	for k, t := range f.tables {
		next[k] = &nftTable{chains: append([]string(nil), t.chains...), rules: append([][]expr.Any(nil), t.rules...)}
	}
	q := f.queue
	f.queue = nil
	for _, op := range q {
		if err := op(next); err != nil {
			return err
		}
	}
	f.tables = next
	return nil
}

// TestBridgeTable: the bridge table of a profile is added, replaced and
// deleted without touching any other table (ufw's, another profile's).
func TestBridgeTable(t *testing.T) {
	t.Run("LHOST_05", func(t *testing.T) {
		const tag = "hlabdev"
		own := nftKey{nftables.TableFamilyBridge, tag}
		others := []nftKey{
			{nftables.TableFamilyIPv4, "filter"},    // ufw through iptables-nft
			{nftables.TableFamilyIPv4, "nat"},       // ufw
			{nftables.TableFamilyINet, "firewalld"}, // another firewall
			{nftables.TableFamilyBridge, "other"},   // another profile's bridge table
		}
		mac := func(s string) net.HardwareAddr {
			m, err := net.ParseMAC(s)
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		two := []PortMAC{
			{Port: tag + "-t0", MAC: mac("02:48:4c:00:00:10")},
			{Port: tag + "-t1", MAC: mac("02:48:4c:00:00:11")},
		}
		one := two[:1]

		f := newFakeNFT(others...)
		before := map[nftKey]nftTable{}
		for _, k := range others {
			before[k] = *f.tables[k]
		}
		checkOthers := func(step string) {
			t.Helper()
			for _, k := range f.touched {
				if k != own {
					t.Fatalf("%s touched table %v; want only %v", step, k, own)
				}
			}
			for _, k := range others {
				got := f.tables[k]
				if got == nil || !reflect.DeepEqual(*got, before[k]) {
					t.Fatalf("%s changed table %v: %+v, was %+v", step, k, got, before[k])
				}
			}
			if len(f.queue) != 0 {
				t.Fatalf("%s left %d changes unflushed", step, len(f.queue))
			}
		}

		// Add.
		if err := ApplyBridgeTable(f, tag, two); err != nil {
			t.Fatalf("ApplyBridgeTable (new): %v", err)
		}
		checkOthers("ApplyBridgeTable (new)")
		if f.tables[own] == nil || len(f.tables[own].rules) == 0 {
			t.Fatalf("after ApplyBridgeTable table %v = %+v; want it with rules", own, f.tables[own])
		}

		// Replace: the table holds exactly what a fresh apply of the new
		// guests gives, nothing of the previous content.
		if err := ApplyBridgeTable(f, tag, one); err != nil {
			t.Fatalf("ApplyBridgeTable (replace): %v", err)
		}
		checkOthers("ApplyBridgeTable (replace)")
		fresh := newFakeNFT()
		if err := ApplyBridgeTable(fresh, tag, one); err != nil {
			t.Fatalf("ApplyBridgeTable (fresh): %v", err)
		}
		if !reflect.DeepEqual(f.tables[own], fresh.tables[own]) {
			t.Fatalf("replaced table %+v; want what a fresh apply gives: %+v", f.tables[own], fresh.tables[own])
		}

		// Delete, then delete again (missing table is no error).
		if err := DeleteBridgeTable(f, tag); err != nil {
			t.Fatalf("DeleteBridgeTable: %v", err)
		}
		checkOthers("DeleteBridgeTable")
		if f.tables[own] != nil {
			t.Fatalf("table %v still present after DeleteBridgeTable", own)
		}
		if err := DeleteBridgeTable(f, tag); err != nil {
			t.Fatalf("DeleteBridgeTable of a missing table: %v", err)
		}
		checkOthers("DeleteBridgeTable (missing)")
		if len(f.tables) != len(others) {
			t.Fatalf("tables after delete: %v; want only the others", f.tables)
		}
	})
}
