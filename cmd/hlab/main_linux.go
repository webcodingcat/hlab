//go:build linux

// Command hlab is the management command of hlab.
package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"

	"golang.org/x/term"

	"github.com/webcodingcat/hlab/internal/cli"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint/linux"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	var logDir, statusFile string
	var svc = linux.NewServiceControl(profile.Current().DataDirName+".service", "hlabd")
	if paths, err := linux.Paths(); err == nil {
		logDir = paths.Logs
		statusFile = filepath.Join(paths.State, "status.json")
		svc = linux.NewServiceControl(profile.Current().DataDirName+".service", filepath.Join(paths.Programs, "hlabd"))
	}
	code := cli.Run(ctx, os.Args[1:], cli.IO{
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Dial:       linux.DialManagement,
		Service:    svc,
		IsTerminal: func() bool { return term.IsTerminal(int(os.Stdin.Fd())) },
		StatusFile: statusFile,
		Getenv:     os.Getenv,
		ReadSecret: readSecret,
		LogDir:     logDir,
	})
	stop()
	os.Exit(code)
}
