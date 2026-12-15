//go:build linux

package linux_test

import (
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/hostnet"
	hlinux "github.com/webcodingcat/hlab/internal/hostnet/linux"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// present is a probe of a host that has every prerequisite.
func present() hlinux.Probe {
	return hlinux.Probe{
		QEMU:       true,
		QEMUImg:    true,
		Tun:        true,
		BridgeVLAN: hlinux.FeaturePresent,
		NFTBridge:  hlinux.FeaturePresent,
	}
}

// wantProblem is one expected fatal problem: its code and the words its
// message must contain (the missing item and what provides it).
type wantProblem struct {
	code  string
	words []string
}

func TestCheck(t *testing.T) {
	t.Run("LHOST_03", func(t *testing.T) {
		qemuMissing := wantProblem{hostnet.ProblemQEMUMissing, []string{"qemu-system-x86_64", "qemu-system-x86"}}
		imgMissing := wantProblem{hostnet.ProblemQEMUImgMissing, []string{"qemu-img"}}
		fwMissing := wantProblem{hostnet.ProblemFirmwareMissing, []string{"edk2-ovmf"}}
		tunMissing := wantProblem{hostnet.ProblemKernelFeatureMissing, []string{"/dev/net/tun", "CONFIG_TUN"}}
		vlanMissing := wantProblem{hostnet.ProblemKernelFeatureMissing, []string{"CONFIG_BRIDGE_VLAN_FILTERING"}}
		nftMissing := wantProblem{hostnet.ProblemKernelFeatureMissing, []string{"CONFIG_NF_TABLES_BRIDGE"}}

		cases := []struct {
			name  string
			probe func(p *hlinux.Probe)
			want  []wantProblem
		}{
			{"all present", func(*hlinux.Probe) {}, nil},
			{"qemu missing", func(p *hlinux.Probe) { p.QEMU = false }, []wantProblem{qemuMissing}},
			{"qemu-img missing", func(p *hlinux.Probe) { p.QEMUImg = false }, []wantProblem{imgMissing}},
			{"firmware missing", func(p *hlinux.Probe) { p.FirmwareErr = qemu.ErrNoFirmware }, []wantProblem{fwMissing}},
			{"tun missing", func(p *hlinux.Probe) { p.Tun = false }, []wantProblem{tunMissing}},
			{"bridge vlan filtering missing", func(p *hlinux.Probe) { p.BridgeVLAN = hlinux.FeatureMissing }, []wantProblem{vlanMissing}},
			{"nftables bridge missing", func(p *hlinux.Probe) { p.NFTBridge = hlinux.FeatureMissing }, []wantProblem{nftMissing}},
			{"several missing", func(p *hlinux.Probe) {
				p.QEMU = false
				p.BridgeVLAN = hlinux.FeatureMissing
				p.NFTBridge = hlinux.FeatureMissing
			}, []wantProblem{qemuMissing, vlanMissing, nftMissing}},
			{"features unknown", func(p *hlinux.Probe) {
				p.BridgeVLAN = hlinux.FeatureUnknown
				p.NFTBridge = hlinux.FeatureUnknown
			}, nil},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p := present()
				tc.probe(&p)
				var fatal []hostnet.Problem
				for _, pr := range hlinux.CheckProblems(config(), p) {
					if pr.Fatal {
						fatal = append(fatal, pr)
					}
				}
				if len(fatal) != len(tc.want) {
					t.Fatalf("fatal problems = %+v, want %d: %+v", fatal, len(tc.want), tc.want)
				}
				used := make([]bool, len(fatal))
				for _, w := range tc.want {
					found := false
					for i, pr := range fatal {
						if used[i] || pr.Code != w.code || !containsAll(pr.Message, w.words) {
							continue
						}
						used[i], found = true, true
						break
					}
					if !found {
						t.Errorf("no fatal problem %s naming %q in %+v", w.code, w.words, fatal)
					}
				}
			})
		}
	})
}

func containsAll(s string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}
