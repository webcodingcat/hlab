package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/store"
	"github.com/webcodingcat/hlab/internal/sysint"
)

// testFirewall runs the test of a fatal problem found after Check;
// TestCloud runs it.
func testFirewall(t *testing.T) {
	t.Run("LHOST_09", func(t *testing.T) {
		state := t.TempDir()
		var lv slog.LevelVar
		c := New(Deps{Paths: sysint.Paths{Config: t.TempDir(), State: state, Catalog: shippedCatalog}, Level: &lv})
		// The parts of a start that ran up to the API: a teardown closes
		// the store and the stop channel.
		st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })
		c.st = st
		done := make(chan struct{})
		c.done = done
		c.startTimeout = 5 * time.Second
		want := hostnet.Problem{
			Code:    hostnet.ProblemFirewallBlocks,
			Message: "ufw blocks the bridge hlabdev: sudo ufw route allow in on hlabdev out on hlabdev",
			Fatal:   true,
		}
		c.startSteps = func(context.Context, []string) error {
			return fmt.Errorf("network up: %w", &hostnet.ProblemError{Problem: want})
		}

		result := make(chan error, 1)
		go func() { result <- c.Start(context.Background(), nil) }()
		select {
		case err := <-result:
			if err == nil {
				t.Error("Start succeeded although a start step returned a problem")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Start still running 10 s after a start step returned a problem")
		}
		select {
		case <-done:
		default:
			t.Error("no teardown after the refused start: stop channel still open")
		}
		if c.st != nil {
			t.Error("no teardown after the refused start: store still open")
		}
		data, err := os.ReadFile(filepath.Join(state, statusFile))
		if err != nil {
			t.Fatalf("read status file: %v", err)
		}
		var s status
		if err := json.Unmarshal(data, &s); err != nil {
			t.Fatalf("parse status file %s: %v", data, err)
		}
		if s.State != "refused" || s.Problem == nil ||
			s.Problem.Code != want.Code || s.Problem.Message != want.Message {
			t.Errorf("status file = %s, want state %q with problem code %q and message %q",
				data, "refused", want.Code, want.Message)
		}
	})
}
