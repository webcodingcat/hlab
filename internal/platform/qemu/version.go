//go:build linux

package qemu

import (
	"fmt"
	"regexp"
	"strconv"
)

// Version is a QEMU version.
type Version struct{ Major, Minor, Micro int }

// MinVersion is the oldest QEMU the platform supports.
var MinVersion = Version{6, 2, 0}

var versionRE = regexp.MustCompile(`version (\d+)\.(\d+)(?:\.(\d+))?`)

// ParseVersion reads the first line of `qemu-system-x86_64 --version`
// ("QEMU emulator version 8.2.2 (Debian ...)").
func ParseVersion(out []byte) (Version, error) {
	line := out
	for i, b := range out {
		if b == '\n' {
			line = out[:i]
			break
		}
	}
	m := versionRE.FindSubmatch(line)
	if m == nil {
		return Version{}, fmt.Errorf("no QEMU version in %q", line)
	}
	var v Version
	for i, p := range []*int{&v.Major, &v.Minor, &v.Micro} {
		if len(m[i+1]) == 0 {
			continue
		}
		n, err := strconv.Atoi(string(m[i+1]))
		if err != nil {
			return Version{}, err
		}
		*p = n
	}
	return v, nil
}

// Less reports whether v is older than o.
func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Micro < o.Micro
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Micro) }
