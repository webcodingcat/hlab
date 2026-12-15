//go:build linux

package qemu

import (
	"testing"

	"github.com/webcodingcat/hlab/internal/platform"
)

// bootIndexes maps the id of every -device to its boot index (-1 = none).
func bootIndexes(t *testing.T, args []string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, d := range devices(args) {
		if id := d.kv["id"]; id != "" {
			out[id] = d.bootIndex(t)
		}
	}
	return out
}

func testBootOrder(t *testing.T) {
	disk0 := platform.BootDevice{Kind: "disk", Slot: 0}
	rescue := platform.BootDevice{Kind: "disk", Slot: 63}
	dvd1 := platform.BootDevice{Kind: "dvd", Slot: 1}
	cases := []struct {
		name     string
		old, new []platform.BootDevice
	}{
		{name: "disk only to dvd 1 first", old: []platform.BootDevice{disk0}, new: []platform.BootDevice{dvd1, disk0}},
		{name: "rescue first to disk only", old: []platform.BootDevice{rescue, disk0}, new: []platform.BootDevice{disk0}},
		{name: "unchanged", old: []platform.BootDevice{dvd1, disk0}, new: []platform.BootDevice{dvd1, disk0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := baseDef()
			d.Disks = []DiskDev{
				{ID: "d0", Path: "/data/servers/1.qcow2", LUN: 0},
				{ID: "rescue", Path: "/data/rescue/rescue.qcow2", LUN: 63},
			}
			d.DVDs = []DVDDev{
				{ID: "dvd0", Path: "/data/vms/hlabdev-srv-1/cidata.iso", Slot: 0},
				{ID: "dvd1", Path: "/data/isos/ubuntu-24.04.iso", Slot: 1},
			}
			dir := t.TempDir()
			d.Boot = tc.old
			cur := bootIndexes(t, CommandLine(d, dir, testFW, false))
			d.Boot = tc.new
			want := bootIndexes(t, CommandLine(d, dir, testFW, false))

			d.Boot = tc.old
			steps := BootIndexSteps(d, tc.old, tc.new)
			t.Logf("from %v: %v", cur, steps)
			for i, s := range steps {
				if _, ok := cur[s.Device]; !ok {
					t.Fatalf("step %d sets %q, no device of the command line", i, s.Device)
				}
				cur[s.Device] = s.Index
				held := map[int]string{}
				for dev, idx := range cur {
					if idx < 0 {
						continue
					}
					if other, dup := held[idx]; dup {
						t.Errorf("after step %d %s and %s both hold boot index %d", i, other, dev, idx)
					}
					held[idx] = dev
				}
			}
			for dev, idx := range want {
				if cur[dev] != idx {
					t.Errorf("after the steps %s has boot index %d; the command line of the new order gives %d", dev, cur[dev], idx)
				}
			}
		})
	}
}
