package main

import (
	"os/user"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/cli"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/sysint/linux"
)

// host gives the Linux management socket, the service control and the
// folders.
func host() cli.IO {
	var statusFile, logDir string
	if paths, err := linux.Paths(); err == nil {
		statusFile = filepath.Join(paths.State, "status.json")
		logDir = paths.Logs
	}
	var hint string
	if u, err := user.Current(); err == nil {
		hint = sysint.GroupHint(profile.Current().Group, u.Username)
	}
	return cli.IO{
		NotPermittedHint: hint,
		Dial:             linux.DialManagement,
		Service:          linux.NewServiceControl(profile.Current().ServiceName),
		StatusFile:       statusFile,
		LogDir:           logDir,
	}
}
