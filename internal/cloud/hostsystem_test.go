package cloud

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/discard"
	"github.com/webcodingcat/hlab/internal/settings"
	"github.com/webcodingcat/hlab/internal/store"
	"github.com/webcodingcat/hlab/internal/sysint"
)

func TestCloudState(t *testing.T) {
	t.Run("LNX-08", func(t *testing.T) {
		other, otherName := "windows", "Windows"
		if runtime.GOOS == "windows" {
			other, otherName = "linux", "Linux"
		}
		for _, tc := range []struct {
			name   string
			params []string
		}{
			{name: "plain"},
			{name: "discard", params: []string{discard.Param}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "state.db")
				st, err := store.Open(path)
				if err != nil {
					t.Fatalf("Open: %v", err)
				}
				err = st.Tx(func(tx store.Tx) error { return store.SetKV(tx, store.HostSystemKey, other) })
				if cerr := st.Close(); err == nil {
					err = cerr
				}
				if err != nil {
					t.Fatalf("record host system %s: %v", other, err)
				}

				var lv slog.LevelVar
				c := New(Deps{Paths: sysint.Paths{Config: t.TempDir(), State: dir}, Level: &lv})
				c.set = settings.Defaults()
				err = c.openState(context.Background(), tc.params)
				if c.st != nil {
					t.Cleanup(func() { _ = c.st.Close() })
				}
				var r *refusal
				if !errors.As(err, &r) {
					t.Fatalf("openState = %v, want a refusal", err)
				}
				if r.p.Code != problemStateOtherHost || !r.p.Fatal {
					t.Errorf("refusal code %q fatal %v, want %q fatal", r.p.Code, r.p.Fatal, problemStateOtherHost)
				}
				if !strings.Contains(r.p.Message, otherName) || !strings.Contains(r.p.Message, path) {
					t.Errorf("message %q does not name %s and %s", r.p.Message, otherName, path)
				}
				if _, err := os.Stat(path); err != nil {
					t.Errorf("state file after the refusal: %v", err)
				}
			})
		}
	})
}
