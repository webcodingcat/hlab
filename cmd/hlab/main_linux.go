package main

import (
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/cli"
	"github.com/webcodingcat/hlab/internal/profile"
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
	return cli.IO{
		Dial:       linux.DialManagement,
		Service:    linux.NewServiceControl(profile.Current().ServiceName),
		StatusFile: statusFile,
		LogDir:     logDir,
	}
}
