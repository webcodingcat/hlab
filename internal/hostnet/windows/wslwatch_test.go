//go:build windows

package windows_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/hostnet/windows"
)

// wslWait is the deadline of every wait for the watcher.
const wslWait = 5 * time.Second

// fakeAdapter is one IPv4 interface of the fake IP helper API.
type fakeAdapter struct {
	alias      string
	forwarding bool
	// stuckOff: forwarding reads off again after it was enabled, as when
	// WSL recreates its adapter under the same alias.
	stuckOff bool
}

// fakeInterfaces is the fake IP helper API: the test reports added
// interfaces through added; EnableForwarding records the LUIDs it got and
// calls onEnable first.
type fakeInterfaces struct {
	added chan uint64

	mu       sync.Mutex
	adapters map[uint64]*fakeAdapter
	enabled  []uint64
	onEnable func(luid uint64)
}

func newFakeInterfaces(adapters map[uint64]*fakeAdapter) *fakeInterfaces {
	return &fakeInterfaces{added: make(chan uint64), adapters: adapters}
}

func (f *fakeInterfaces) Watch(ctx context.Context, added func(luid uint64)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case luid := <-f.added:
			added(luid)
		}
	}
}

func (f *fakeInterfaces) adapter(luid uint64) (*fakeAdapter, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.adapters[luid]
	if !ok {
		return nil, errors.New("no such interface")
	}
	return a, nil
}

func (f *fakeInterfaces) Alias(luid uint64) (string, error) {
	a, err := f.adapter(luid)
	if err != nil {
		return "", err
	}
	return a.alias, nil
}

func (f *fakeInterfaces) Forwarding(luid uint64) (bool, error) {
	a, err := f.adapter(luid)
	if err != nil {
		return false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return a.forwarding, nil
}

func (f *fakeInterfaces) EnableForwarding(luid uint64) error {
	a, err := f.adapter(luid)
	if err != nil {
		return err
	}
	f.mu.Lock()
	hook := f.onEnable
	f.mu.Unlock()
	if hook != nil {
		hook(luid)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, luid)
	if !a.stuckOff {
		a.forwarding = true
	}
	return nil
}

func (f *fakeInterfaces) enabledLUIDs() []uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.enabled)
}

// report hands one added interface to the watcher.
func (f *fakeInterfaces) report(t *testing.T, luid uint64) {
	t.Helper()
	select {
	case f.added <- luid:
	case <-time.After(wslWait):
		t.Fatalf("watcher does not take interface %d within %s", luid, wslWait)
	}
}

// watchWSL starts WatchWSL in a goroutine; stop cancels it and waits until
// it has returned.
func watchWSL(t *testing.T, hn *windows.HostNet) (changes <-chan hostnet.WSLInfo, stop func()) {
	t.Helper()
	ch := make(chan hostnet.WSLInfo, 32)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		hn.WatchWSL(ctx, func(info hostnet.WSLInfo) { ch <- info })
	}()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case <-done:
		case <-time.After(wslWait):
			t.Errorf("WatchWSL does not return within %s after its context ended", wslWait)
		}
	}
	t.Cleanup(stop)
	return ch, stop
}

// waitChange waits for onChange with alias and returns the aliases of the
// changes seen until then.
func waitChange(t *testing.T, changes <-chan hostnet.WSLInfo, alias string) []hostnet.WSLInfo {
	t.Helper()
	var seen []hostnet.WSLInfo
	deadline := time.After(wslWait)
	for {
		select {
		case info := <-changes:
			seen = append(seen, info)
			if info.AdapterAlias == alias {
				return seen
			}
		case <-deadline:
			t.Fatalf("no onChange for %q within %s; got %+v", alias, wslWait, seen)
		}
	}
}

// recorded reads the forwarding entries of hostnet-restore.json.
func recorded(t *testing.T, dir string) []map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "hostnet-restore.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return parseRecorded(t, data)
}

// parseRecorded parses the content of hostnet-restore.json.
func parseRecorded(t *testing.T, data []byte) []map[string]string {
	t.Helper()
	if data == nil {
		return nil
	}
	var st struct {
		Forwarding []map[string]string `json:"forwarding"`
	}
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("hostnet-restore.json: %v: %s", err, data)
	}
	return st.Forwarding
}

func newWatchedHostNet(t *testing.T, ifs windows.IPInterfaces, rec *recorder, dir string) *windows.HostNet {
	t.Helper()
	return windows.New(windows.Options{
		Run:                  rec.run,
		OtherInstanceRunning: func(context.Context) (bool, error) { return false, nil },
		StateDir:             dir,
		Program:              program,
		Interfaces:           ifs,
	})
}

func TestWSLWatch(t *testing.T) {
	t.Run("HOST_03_NewAdapterForwarded", func(t *testing.T) {
		const wslAlias = "vEthernet (WSL (Hyper-V firewall))"
		// sentinel is reported last in every case; its onChange shows that
		// the watcher has handled the reports before it.
		const sentinel uint64 = 99
		const sentinelAlias = "vEthernet (WSL sentinel)"
		cases := []struct {
			name    string
			adapter fakeAdapter
			reports int  // how often the adapter is reported
			enabled bool // forwarding is enabled, onChange names it and it is recorded once
		}{
			{name: "new WSL adapter with forwarding off", adapter: fakeAdapter{alias: wslAlias}, reports: 1, enabled: true},
			{name: "WSL adapter with forwarding already on", adapter: fakeAdapter{alias: wslAlias, forwarding: true}, reports: 1},
			{name: "hlab adapter", adapter: fakeAdapter{alias: "vEthernet (hlab-dev)"}, reports: 1},
			{name: "Ethernet", adapter: fakeAdapter{alias: "Ethernet"}, reports: 1},
			{name: "same WSL adapter reported twice", adapter: fakeAdapter{alias: wslAlias, stuckOff: true}, reports: 2, enabled: true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				const luid uint64 = 7
				a := tc.adapter
				ifs := newFakeInterfaces(map[uint64]*fakeAdapter{
					luid:     &a,
					sentinel: {alias: sentinelAlias},
				})
				dir := t.TempDir()
				hn := newWatchedHostNet(t, ifs, &recorder{}, dir)
				changes, stop := watchWSL(t, hn)

				var seen []hostnet.WSLInfo
				for range tc.reports {
					ifs.report(t, luid)
					if tc.enabled {
						seen = append(seen, waitChange(t, changes, a.alias)...)
					}
				}
				ifs.report(t, sentinel)
				seen = append(seen, waitChange(t, changes, sentinelAlias)...)
				stop()

				var aliases []string
				for _, info := range seen {
					if info.AdapterAlias == sentinelAlias {
						continue
					}
					if !info.Present {
						t.Errorf("onChange got %+v, want Present", info)
					}
					aliases = append(aliases, info.AdapterAlias)
				}
				var luids []uint64
				for _, l := range ifs.enabledLUIDs() {
					if l != sentinel {
						luids = append(luids, l)
					}
				}
				var records []string
				for _, r := range recorded(t, dir) {
					if r["alias"] == sentinelAlias {
						continue
					}
					records = append(records, r["alias"])
					if r["forwarding"] != "Disabled" {
						t.Errorf("recorded %v, want forwarding Disabled", r)
					}
				}

				if !tc.enabled {
					if len(luids) != 0 || len(aliases) != 0 || len(records) != 0 {
						t.Errorf("adapter %q (forwarding %v) not left alone: enabled %v, onChange %v, recorded %v",
							a.alias, a.forwarding, luids, aliases, records)
					}
					return
				}
				if len(luids) == 0 {
					t.Errorf("forwarding of %q not enabled", a.alias)
				}
				if len(aliases) == 0 || slices.ContainsFunc(aliases, func(s string) bool { return s != a.alias }) {
					t.Errorf("onChange aliases %v, want %q", aliases, a.alias)
				}
				if !slices.Equal(records, []string{a.alias}) {
					t.Errorf("hostnet-restore.json records %v, want %q once", records, a.alias)
				}
			})
		}
	})

	t.Run("HOST_03_RestoredAfterStop", func(t *testing.T) {
		const luid uint64 = 12
		const alias = "vEthernet (WSL (Hyper-V firewall))"
		ifs := newFakeInterfaces(map[uint64]*fakeAdapter{luid: {alias: alias}})
		dir := t.TempDir()
		// The restore file as it is when forwarding is enabled; read in the
		// watcher's goroutine, parsed after the watcher has returned.
		var before []byte
		ifs.onEnable = func(uint64) {
			before, _ = os.ReadFile(filepath.Join(dir, "hostnet-restore.json"))
		}
		rec := &recorder{}
		hn := newWatchedHostNet(t, ifs, rec, dir)
		changes, stop := watchWSL(t, hn)

		ifs.report(t, luid)
		waitChange(t, changes, alias)
		stop()

		if !slices.ContainsFunc(parseRecorded(t, before), func(r map[string]string) bool {
			return r["alias"] == alias && r["forwarding"] == "Disabled"
		}) {
			t.Fatalf("hostnet-restore.json before forwarding was enabled: %v, want {%s Disabled}", before, alias)
		}

		n := rec.count()
		if err := hn.Restore(context.Background()); err != nil {
			t.Fatalf("Restore: %v", err)
		}
		script := rec.since(n)
		if len(commands(script, "Set-NetIPInterface")) == 0 || !strings.Contains(script, alias) || !strings.Contains(script, "Disabled") {
			t.Errorf("Restore does not set the forwarding of %q back to Disabled:\n%s", alias, rec.since(n))
		}
	})
}
