//go:build linux

// Package linux implements the system integration for Linux: paths, the
// management socket and the service control.
package linux

import (
	"os"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
)

// Paths returns the folders of the current profile. Release: /etc/hlab,
// /var/lib/hlab, /var/log/hlab, catalogs in /usr/share/hlab/catalog and
// programs in /usr/lib/hlab. Dev: the same below the hlab-dev names, with
// programs in the folder of the running executable (bin/ of the working
// copy) and catalogs in catalog/ next to it.
func Paths() (sysint.Paths, error) {
	n := profile.Current().DataDirName
	state := filepath.Join("/var/lib", n)
	p := sysint.Paths{
		Config: filepath.Join("/etc", n),
		State:  state,
		Logs:   filepath.Join("/var/log", n),
		CA:     filepath.Join(state, "ca"),
	}
	if profile.Current().Name == "release" {
		p.Catalog = "/usr/share/hlab/catalog"
		p.Programs = "/usr/lib/hlab"
		return p, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return sysint.Paths{}, err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return sysint.Paths{}, err
	}
	p.Programs = filepath.Dir(exe)
	p.Catalog = filepath.Join(p.Programs, "..", "catalog")
	return p, nil
}
