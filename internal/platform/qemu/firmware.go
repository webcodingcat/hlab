//go:build linux

package qemu

import (
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Firmware is the chosen UEFI firmware of one descriptor.
type Firmware struct {
	Descriptor                            string // path of the JSON descriptor
	Code, CodeFormat                      string // mapping.executable filename and format
	Vars, VarsFormat                      string // mapping.nvram-template filename and format
	SecureBoot, EnrolledKeys, RequiresSMM bool
}

// FirmwareDirs are searched in this order; a file name in a later folder
// replaces the same name in an earlier one (QEMU's firmware.json rules).
var FirmwareDirs = []string{"/usr/share/qemu/firmware", "/etc/qemu/firmware"}

// ErrNoFirmware means no usable descriptor was found.
var ErrNoFirmware = errors.New("no UEFI firmware for x86_64 q35 found")

type fwFile struct {
	Filename string `json:"filename"`
	Format   string `json:"format"`
}

type fwDescriptor struct {
	InterfaceTypes []string `json:"interface-types"`
	Mapping        struct {
		Device        string `json:"device"`
		Executable    fwFile `json:"executable"`
		NVRAMTemplate fwFile `json:"nvram-template"`
	} `json:"mapping"`
	Targets []struct {
		Architecture string   `json:"architecture"`
		Machines     []string `json:"machines"`
	} `json:"targets"`
	Features []string `json:"features"`
}

// FindFirmware picks among descriptors with interface-types "uefi",
// mapping device "flash", a target architecture "x86_64" whose machines
// match "pc-q35-*", and whose executable and nvram-template files exist:
// enrolled keys before secure boot before plain UEFI.
func FindFirmware(dirs []string) (Firmware, error) {
	files := map[string]string{} // base name -> path, later folders win
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				files[e.Name()] = filepath.Join(d, e.Name())
			}
		}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)

	var best Firmware
	bestRank := -1
	for _, n := range names {
		fw, ok := readDescriptor(files[n])
		if !ok {
			continue
		}
		rank := 0
		switch {
		case fw.EnrolledKeys:
			rank = 2
		case fw.SecureBoot:
			rank = 1
		}
		if rank > bestRank {
			best, bestRank = fw, rank
		}
	}
	if bestRank < 0 {
		return Firmware{}, ErrNoFirmware
	}
	return best, nil
}

func readDescriptor(p string) (Firmware, bool) {
	data, err := os.ReadFile(p)
	if err != nil {
		return Firmware{}, false
	}
	var d fwDescriptor
	if json.Unmarshal(data, &d) != nil {
		return Firmware{}, false
	}
	uefi := false
	for _, t := range d.InterfaceTypes {
		uefi = uefi || t == "uefi"
	}
	if !uefi || d.Mapping.Device != "flash" {
		return Firmware{}, false
	}
	q35 := false
	for _, t := range d.Targets {
		if t.Architecture != "x86_64" {
			continue
		}
		for _, m := range t.Machines {
			if ok, _ := path.Match(m, "pc-q35-0"); ok || m == "pc-q35-*" {
				q35 = true
			}
		}
	}
	if !q35 {
		return Firmware{}, false
	}
	code, vars := d.Mapping.Executable, d.Mapping.NVRAMTemplate
	for _, f := range []string{code.Filename, vars.Filename} {
		if f == "" {
			return Firmware{}, false
		}
		if st, err := os.Stat(f); err != nil || !st.Mode().IsRegular() {
			return Firmware{}, false
		}
	}
	fw := Firmware{Descriptor: p, Code: code.Filename, CodeFormat: code.Format, Vars: vars.Filename, VarsFormat: vars.Format}
	for _, f := range d.Features {
		switch f {
		case "secure-boot":
			fw.SecureBoot = true
		case "enrolled-keys":
			fw.EnrolledKeys = true
		case "requires-smm":
			fw.RequiresSMM = true
		}
	}
	return fw, true
}
