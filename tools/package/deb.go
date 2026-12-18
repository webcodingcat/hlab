package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// debDep is one entry of the Depends field of the .deb.
type debDep struct {
	Name string // Debian package name, e.g. "qemu-system-x86"
	Min  string // "" or the minimum version with epoch, e.g. "1:9.0"
}

// debMinimums are hlab's own dependencies with the SPEC minimums.
var debMinimums = []debDep{
	{"qemu-system-x86", "1:" + qemu.MinVersion},
	{"qemu-utils", ""},
	{"libgtk-4-1", "4.14"},
	{"libwebkitgtk-6.0-4", "2.40"},
	{"polkitd", "122"},
	{"systemd", ""},
	{"ca-certificates", ""},
}

// debDepends merges the output of `dpkg-shlibdeps -O` with debMinimums:
// hlab's entries first, then every shlibs entry of another package.
func debDepends(shlibs string) (string, error) {
	shlibs = strings.TrimSpace(shlibs)
	if _, v, ok := strings.Cut(shlibs, "="); ok && strings.HasPrefix(shlibs, "shlibs:Depends") {
		shlibs = v
	}
	if shlibs == "" {
		return "", errors.New("dpkg-shlibdeps printed no dependencies")
	}
	own := map[string]bool{}
	var out []string
	for _, d := range debMinimums {
		own[d.Name] = true
		if d.Min == "" {
			out = append(out, d.Name)
		} else {
			out = append(out, fmt.Sprintf("%s (>= %s)", d.Name, d.Min))
		}
	}
	for _, e := range strings.Split(shlibs, ",") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		name := e
		if i := strings.IndexAny(name, " |"); i >= 0 {
			name = name[:i]
		}
		if !own[name] {
			out = append(out, e)
		}
	}
	return strings.Join(out, ", "), nil
}

// debControl is the DEBIAN/control file of version x.y.z.
func debControl(version string, installedKiB int64, depends string) string {
	return fmt.Sprintf(`Package: hlab
Version: %s-1
Architecture: amd64
Maintainer: webcodingcat <webcodingcat@users.noreply.github.com>
Installed-Size: %d
Depends: %s
Section: admin
Priority: optional
Homepage: https://github.com/webcodingcat/hlab
Description: Local Hetzner Cloud emulator on QEMU/KVM
 HLab runs a local emulation of the Hetzner Cloud API with QEMU virtual
 machines, for developing infrastructure code on a workstation.
`, version, installedKiB, depends)
}
