package cloud

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/platformtest"
)

// testKVM runs the tests of the KVM notice of the cloud start; TestCloud
// runs them.
func testKVM(t *testing.T) {
	t.Run("LHOST_02", func(t *testing.T) {
		cases := []struct {
			name        string
			setting     bool // [cloud] kvm in settings.toml
			accelerated bool // what HostResources reports after UseKVM
			problem     bool
			cause       []string // parts of the message naming the cause
		}{
			{name: "kvm_unusable", setting: true, accelerated: false, problem: true, cause: []string{"/dev/kvm"}},
			{name: "kvm_off_in_settings", setting: false, accelerated: false, problem: true, cause: []string{"kvm = false", "settings.toml"}},
			{name: "kvm_used", setting: true, accelerated: true},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				cl, _ := reloadCloud(t, "info", "[]")
				p := &kvmPlatform{Fake: platformtest.NewFake()}
				p.SetResources(platform.Resources{
					MemoryMB: 64 << 10, FreeMemoryMB: 64 << 10, LogicalCPUs: 16, FreeDiskBytes: 1 << 40,
					Accelerated: c.accelerated,
				})
				cl.plat = p
				cl.set.Cloud.KVM = c.setting

				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := cl.applyKVM(ctx); err != nil {
					t.Fatalf("applyKVM with kvm = %v, accelerated %v: %v", c.setting, c.accelerated, err)
				}

				if got := p.useKVMCalls(); len(got) != 1 || got[0] != c.setting {
					t.Errorf("UseKVM calls %v, want [%v] (the setting)", got, c.setting)
				}

				var msgs []string
				for _, pr := range cl.mgmtStatus().Problems {
					if pr.Code == "kvm_missing" {
						msgs = append(msgs, pr.Message)
					}
				}
				if !c.problem {
					if len(msgs) != 0 {
						t.Errorf("problems kvm_missing %q with KVM in use, want none", msgs)
					}
					return
				}
				if len(msgs) != 1 {
					t.Fatalf("problems kvm_missing %q, want exactly one", msgs)
				}
				if !strings.Contains(msgs[0], "servers run slower") {
					t.Errorf("kvm_missing message %q does not say servers run slower", msgs[0])
				}
				for _, part := range c.cause {
					if !strings.Contains(msgs[0], part) {
						t.Errorf("kvm_missing message %q does not name the cause %q", msgs[0], part)
					}
				}
			})
		}
	})
}

// kvmPlatform is the fake platform with the QEMU accelerator extension; it
// records the UseKVM calls.
type kvmPlatform struct {
	*platformtest.Fake
	mu    sync.Mutex
	useKV []bool
}

var _ platform.Accelerator = (*kvmPlatform)(nil)

func (p *kvmPlatform) UseKVM(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.useKV = append(p.useKV, on)
}

func (p *kvmPlatform) useKVMCalls() []bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]bool(nil), p.useKV...)
}
