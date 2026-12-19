package qemu

import (
	"regexp"
	"strconv"
	"strings"
)

// MinVersion is the lowest QEMU hlab supports (mapped-ram). The .deb
// depends on qemu-system-x86 (>= 1:MinVersion); the start check refuses
// below it.
const MinVersion = "9.0"

var versionRE = regexp.MustCompile(`QEMU emulator version (\d+(?:\.\d+)*)`)

// ParseVersion reads the version from the output of
// `qemu-system-x86_64 --version`.
func ParseVersion(out string) (string, bool) {
	m := versionRE.FindStringSubmatch(out)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// AtLeast reports whether version is min or newer; both are dotted numbers,
// a missing part counts as 0.
func AtLeast(version, min string) bool {
	a, b := strings.Split(version, "."), strings.Split(min, ".")
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return true
}
