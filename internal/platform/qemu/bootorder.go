//go:build linux

package qemu

import "github.com/webcodingcat/hlab/internal/platform"

// BootIndexSet is one qom-set of bootindex on a device ("dev-<id>"); -1 clears.
type BootIndexSet struct {
	Device string
	Index  int
}

// bootIndexOf is the boot index CommandLine gives a device of kind and slot
// in order (position + 1), or -1 when it is not listed.
func bootIndexOf(order []platform.BootDevice, kind string, slot int) int {
	for i, b := range order {
		if b.Kind == kind && b.Slot == slot {
			return i + 1
		}
	}
	return -1
}

// BootIndexSteps returns the qom-set sequence that moves the devices of d
// from the indexes of order old to those of order new without ever giving
// two devices the same index (clear changed ones to -1 first, then set).
func BootIndexSteps(d VMDef, old, new []platform.BootDevice) []BootIndexSet {
	type dev struct {
		id       string
		from, to int
	}
	var devs []dev
	for _, k := range d.Disks {
		devs = append(devs, dev{"dev-" + k.ID, bootIndexOf(old, "disk", k.LUN), bootIndexOf(new, "disk", k.LUN)})
	}
	for _, v := range dvdDrives(d) {
		devs = append(devs, dev{"dev-" + v.ID, bootIndexOf(old, "dvd", v.Slot), bootIndexOf(new, "dvd", v.Slot)})
	}
	var steps []BootIndexSet
	for _, v := range devs {
		if v.from != v.to && v.from >= 0 {
			steps = append(steps, BootIndexSet{v.id, -1})
		}
	}
	for _, v := range devs {
		if v.from != v.to && v.to >= 0 {
			steps = append(steps, BootIndexSet{v.id, v.to})
		}
	}
	return steps
}
