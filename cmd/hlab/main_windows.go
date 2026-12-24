package main

import (
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/cli"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint/windows"
)

// host gives the Windows named pipe, the service control and the folders.
func host() cli.IO {
	var logDir string
	if paths, err := windows.Paths(); err == nil {
		logDir = paths.Logs
	}
	return cli.IO{
		Dial:       windows.DialManagement,
		Service:    windows.NewServiceControl(profile.Current().ServiceName),
		StatusFile: filepath.Join(windows.DataDir(), "status.json"),
		LogDir:     logDir,
	}
}
