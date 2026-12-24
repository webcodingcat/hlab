//go:build linux

package qemu

import (
	"errors"
	"io/fs"
	"testing"
)

func testSaveState(t *testing.T) {
	def := baseDef()
	match := SavedInfo{Accel: def.Accel, CPU: def.CPU, Machine: def.Machine, QEMUVersion: def.QEMUVersion, Size: 1 << 20}

	t.Run("StateUsable", func(t *testing.T) {
		with := func(f func(*SavedInfo)) SavedInfo {
			s := match
			f(&s)
			return s
		}
		cases := []struct {
			name    string
			saved   SavedInfo
			size    int64
			statErr error
			ok      bool
		}{
			{name: "matching", saved: match, size: match.Size, ok: true},
			{name: "other accelerator", saved: with(func(s *SavedInfo) { s.Accel, s.CPU = "tcg", "host" }), size: match.Size},
			{name: "other CPU model", saved: with(func(s *SavedInfo) { s.CPU = "max" }), size: match.Size},
			{name: "other machine type", saved: with(func(s *SavedInfo) { s.Machine = "pc-q35-10.2" }), size: match.Size},
			{name: "file missing", saved: match, statErr: fs.ErrNotExist},
			{name: "size differs", saved: match, size: match.Size - 4096},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := StateUsable(tc.saved, def, tc.size, tc.statErr)
				if tc.ok && err != nil {
					t.Errorf("StateUsable = %v; want nil", err)
				}
				if !tc.ok && err == nil {
					t.Errorf("StateUsable = nil; want an error")
				}
			})
		}
	})

	t.Run("LoadOutcome", func(t *testing.T) {
		cases := []struct {
			name string
			e    LoadEvent
			ok   bool
		}{
			{name: "completed", e: LoadEvent{Status: "completed"}, ok: true},
			{name: "error reply", e: LoadEvent{ReplyErr: errors.New("GenericError: migration failed")}},
			{name: "status failed", e: LoadEvent{Status: "failed", ErrorDesc: "load of migration failed: Invalid argument"}},
			{name: "process ended", e: LoadEvent{Status: "active", ProcessEnded: true}},
			{name: "deadline passed", e: LoadEvent{Status: "active", TimedOut: true}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := LoadOutcome(tc.e)
				if tc.ok && err != nil {
					t.Errorf("LoadOutcome = %v; want nil", err)
				}
				if !tc.ok && err == nil {
					t.Errorf("LoadOutcome = nil; want an error")
				}
			})
		}
	})
}
