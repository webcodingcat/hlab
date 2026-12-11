//go:build linux

// Package linux implements the system integration for Linux: paths, the
// systemd unit and polkit action, and the management socket.
package linux

import (
	"os"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
)

// Paths returns the folders of the current profile (<p> is hlab or
// hlab-dev). Release: programs in /usr/lib/hlab. Dev: programs in the folder
// of the running executable (bin/ of the working copy), catalogs in
// catalog/ next to it.
func Paths() (sysint.Paths, error) {
	n := profile.Current().DataDirName
	state := filepath.Join("/var/lib", n)
	p := sysint.Paths{
		Config:  filepath.Join("/etc", n),
		State:   state,
		Logs:    filepath.Join("/var/log", n),
		CA:      filepath.Join(state, "ca"),
		Runtime: filepath.Join("/run", n),
	}
	if profile.Current().Name == "release" {
		p.Programs = "/usr/lib/hlab"
		p.Catalog = filepath.Join(p.Programs, "catalog")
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
