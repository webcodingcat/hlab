//go:build linux

package qemu

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Firmware is the UEFI firmware of a VM: the descriptor it came from, the
// read-only code file and the template of the per-VM variables.
type Firmware struct{ Descriptor, Code, VarsTemplate string }

// ErrNoFirmware is returned when no descriptor fits.
var ErrNoFirmware = errors.New("no UEFI firmware for x86_64 q35 without Secure Boot (install edk2-ovmf)")

type fwDescriptor struct {
	Description    string   `json:"description"`
	InterfaceTypes []string `json:"interface-types"`
	Mapping        struct {
		Device     string `json:"device"`
		Executable struct {
			Filename string `json:"filename"`
		} `json:"executable"`
		NVRAM struct {
			Filename string `json:"filename"`
		} `json:"nvram-template"`
	} `json:"mapping"`
	Targets []struct {
		Architecture string   `json:"architecture"`
		Machines     []string `json:"machines"`
	} `json:"targets"`
	Features []string `json:"features"`
}

func (d *fwDescriptor) fits() bool {
	if !slices.Contains(d.InterfaceTypes, "uefi") || d.Mapping.Device != "flash" ||
		d.Mapping.Executable.Filename == "" || d.Mapping.NVRAM.Filename == "" ||
		slices.Contains(d.Features, "secure-boot") || slices.Contains(d.Features, "requires-smm") {
		return false
	}
	if strings.Contains(strings.ToLower(d.Description), "ia32") ||
		strings.Contains(strings.ToLower(d.Mapping.Executable.Filename), "ia32") {
		return false
	}
	for _, t := range d.Targets {
		if t.Architecture != "x86_64" {
			continue
		}
		for _, m := range t.Machines {
			if strings.HasPrefix(m, "pc-q35-") {
				return true
			}
		}
	}
	return false
}

// FindFirmware picks the lowest-numbered descriptor with interface "uefi",
// device "flash", target x86_64 with a "pc-q35-*" machine and neither
// "secure-boot" nor "requires-smm", skipping 32-bit builds (description or
// executable path names "ia32", case-insensitive: the descriptor format has no
// field for it); ErrNoFirmware (message names edk2-ovmf).
func FindFirmware(dir string) (Firmware, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var d fwDescriptor
		if json.Unmarshal(b, &d) != nil || !d.fits() {
			continue
		}
		return Firmware{Descriptor: f, Code: d.Mapping.Executable.Filename, VarsTemplate: d.Mapping.NVRAM.Filename}, nil
	}
	return Firmware{}, ErrNoFirmware
}

// stage copies the code file to dir as <hash of the descriptor>-<name>, once
// per version of the descriptor, and returns the firmware using the copy.
func (fw Firmware) stage(dir string) (Firmware, error) {
	desc, err := os.ReadFile(fw.Descriptor)
	if err != nil {
		return fw, err
	}
	sum := sha256.Sum256(desc)
	dst := filepath.Join(dir, hex.EncodeToString(sum[:4])+"-"+filepath.Base(fw.Code))
	if _, err := os.Stat(dst); err == nil {
		fw.Code = dst
		return fw, nil
	}
	data, err := os.ReadFile(fw.Code)
	if err != nil {
		return fw, fmt.Errorf("read firmware: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fw, err
	}
	if err := os.WriteFile(dst+".tmp", data, 0o444); err != nil {
		return fw, err
	}
	if err := os.Rename(dst+".tmp", dst); err != nil {
		return fw, err
	}
	fw.Code = dst
	return fw, nil
}
