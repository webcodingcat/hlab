package main

import (
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// controlFields parses a DEBIAN/control file into its fields.
func controlFields(t *testing.T, control string) map[string]string {
	t.Helper()
	fields := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(control, "\n"), "\n") {
		name, value, ok := strings.Cut(line, ": ")
		if !ok || strings.HasPrefix(line, " ") {
			continue
		}
		fields[name] = value
	}
	return fields
}

func TestDebControl(t *testing.T) {
	t.Run("DEB_11", func(t *testing.T) {
		// dpkg-shlibdeps -O of the tray built on Debian 13.
		shlibs := "libc6 (>= 2.34), libglib2.0-0t64 (>= 2.74.0), libgtk-4-1 (>= 4.13.8), " +
			"libjavascriptcoregtk-6.0-1, libsoup-3.0-0, libwebkitgtk-6.0-4 (>= 2.39.91), " +
			"libx11-6"
		want := "qemu-system-x86 (>= 1:" + qemu.MinVersion + "), qemu-utils, libgtk-4-1 (>= 4.14), " +
			"libwebkitgtk-6.0-4 (>= 2.40), polkitd (>= 122), systemd, ca-certificates, " +
			"libc6 (>= 2.34), libglib2.0-0t64 (>= 2.74.0), libjavascriptcoregtk-6.0-1, " +
			"libsoup-3.0-0, libx11-6"
		for _, in := range []string{"shlibs:Depends=" + shlibs, shlibs} {
			got, err := debDepends(in)
			if err != nil {
				t.Fatalf("debDepends(%q): %v", in, err)
			}
			if got != want {
				t.Errorf("debDepends(%q)\n = %q\nwant %q", in, got, want)
			}
		}

		depends, err := debDepends("shlibs:Depends=" + shlibs)
		if err != nil {
			t.Fatal(err)
		}
		control := debControl("1.2.3", 4321, depends)
		fields := controlFields(t, control)
		for name, value := range map[string]string{
			"Package":        "hlab",
			"Version":        "1.2.3-1",
			"Architecture":   "amd64",
			"Installed-Size": "4321",
			"Depends":        want,
		} {
			if fields[name] != value {
				t.Errorf("control field %s = %q, want %q\ncontrol:\n%s", name, fields[name], value, control)
			}
		}
	})
}
