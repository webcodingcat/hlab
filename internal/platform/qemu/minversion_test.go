package qemu

import "testing"

func TestMinVersion(t *testing.T) {
	t.Run("DEB_07", func(t *testing.T) {
		parse := []struct {
			name string
			out  string
			want string
			ok   bool
		}{
			{"arch", "QEMU emulator version 11.1.4\nCopyright (c) 2003-2026 Fabrice Bellard and the QEMU Project developers\n", "11.1.4", true},
			{"debian and ubuntu", "QEMU emulator version 10.0.2 (Debian 1:10.0.2+ds-1)\nCopyright (c) 2003-2025 Fabrice Bellard and the QEMU Project developers\n", "10.0.2", true},
			{"no version", "qemu-system-x86_64: error while loading shared libraries\n", "", false},
			{"empty", "", "", false},
		}
		for _, tc := range parse {
			t.Run("parse "+tc.name, func(t *testing.T) {
				got, ok := ParseVersion(tc.out)
				if ok != tc.ok || got != tc.want {
					t.Errorf("ParseVersion(%q) = %q, %v; want %q, %v", tc.out, got, ok, tc.want, tc.ok)
				}
			})
		}

		atLeast := []struct {
			version string
			want    bool
		}{
			{"8.2.2", false},
			{"9.0", true},
			{"9.0.0", true},
			{"10.0.2", true},
			{"11.1.4", true},
		}
		for _, tc := range atLeast {
			t.Run("at least "+tc.version, func(t *testing.T) {
				if got := AtLeast(tc.version, MinVersion); got != tc.want {
					t.Errorf("AtLeast(%q, %q) = %v, want %v", tc.version, MinVersion, got, tc.want)
				}
			})
		}
	})
}
