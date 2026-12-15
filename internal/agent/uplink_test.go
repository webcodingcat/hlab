package agent_test

import (
	"net/netip"
	"testing"

	"github.com/webcodingcat/hlab/internal/agent"
	"github.com/webcodingcat/hlab/internal/agentapi"
)

func TestUplink(t *testing.T) {
	t.Run("LHOST_05", func(t *testing.T) {
		const mac = "02:48:4c:00:00:03"
		cases := []struct {
			name   string
			uplink string
			ok     bool
		}{
			{name: "uplink set", uplink: mac, ok: true},
			{name: "no uplink (Windows)", uplink: "", ok: false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				p, ok := agent.CompileUplink(agentapi.Config{Uplink: tc.uplink})
				if ok != tc.ok {
					t.Fatalf("CompileUplink ok = %v, want %v", ok, tc.ok)
				}
				if !tc.ok {
					return
				}
				if p.MAC != tc.uplink {
					t.Errorf("MAC = %q, want %q", p.MAC, tc.uplink)
				}
				if !p.Masquerade {
					t.Error("Masquerade = false, want true")
				}
				want := netip.MustParsePrefix("10.0.2.0/24")
				if len(p.Drop) != 1 || p.Drop[0] != want {
					t.Errorf("Drop = %v, want [%v]", p.Drop, want)
				}
			})
		}
	})
}
