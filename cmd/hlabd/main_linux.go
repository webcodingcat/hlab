//go:build linux

// Command hlabd is the hlab service on Linux. `install --dev` registers the
// systemd unit and polkit action, `service start [--discard]` and `service
// stop` are run through pkexec by hlab and start or stop the unit, `cleanup`
// runs after the service stopped.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/cloud"
	"github.com/webcodingcat/hlab/internal/hostnet"
	hnlinux "github.com/webcodingcat/hlab/internal/hostnet/linux"
	"github.com/webcodingcat/hlab/internal/logfile"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/sysint/linux"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return service()
	}
	var err error
	switch args[0] {
	case "install":
		fs := flag.NewFlagSet("install", flag.ContinueOnError)
		dev := fs.Bool("dev", false, "called by scripts/dev-setup.sh")
		if fs.Parse(args[1:]) != nil || fs.NArg() > 0 {
			return 2
		}
		err = linux.NewInstaller().Install(*dev)
	case "service":
		return serviceCmd(args[1:])
	case "cleanup":
		if len(args) > 1 {
			return 2
		}
		return cleanup()
	default:
		fmt.Fprintln(os.Stderr, "usage: hlabd [install --dev | service start [--discard] | service stop | cleanup]")
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		return 1
	}
	return 0
}

func serviceCmd(args []string) int {
	unit := profile.Current().ServiceName + ".service"
	var cmd *exec.Cmd
	switch {
	case len(args) >= 1 && args[0] == "start":
		var params []string
		for _, a := range args[1:] {
			if a != "--discard" {
				fmt.Fprintf(os.Stderr, "hlabd: unknown start parameter %q\n", a)
				return 2
			}
			params = append(params, a)
		}
		paths, err := linux.Paths()
		if err != nil {
			fmt.Fprintln(os.Stderr, "hlabd:", err)
			return 1
		}
		if err := os.MkdirAll(paths.State, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "hlabd:", err)
			return 1
		}
		data := ""
		for _, p := range params {
			data += p + "\n"
		}
		if err := os.WriteFile(filepath.Join(paths.State, "start-params"), []byte(data), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "hlabd:", err)
			return 1
		}
		cmd = exec.Command("systemctl", "start", "--no-block", unit)
	case len(args) == 1 && args[0] == "stop":
		cmd = exec.Command("systemctl", "stop", "--no-block", unit)
	default:
		fmt.Fprintln(os.Stderr, "usage: hlabd service start [--discard] | service stop")
		return 2
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		return 1
	}
	return 0
}

// cleanup removes what a crashed cloud left on the host: firewall entries,
// the host link, QEMU processes, tap devices and the bridge. It prints each
// error and returns 1 if any step failed.
func cleanup() int {
	paths, err := linux.Paths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		return 1
	}
	tag := profile.Current().Tag
	code := 0
	if err := hnlinux.Cleanup(tag); err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		code = 1
	}
	if err := qemu.Cleanup(paths.Runtime, tag); err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		code = 1
	}
	return code
}

// service runs the cloud under systemd, logging JSON lines to hlabd.log in
// the profile's log folder (rotated at logfile.MaxBytes) and to stderr.
func service() int {
	paths, err := linux.Paths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hlabd:", err)
		return 1
	}
	var out io.Writer = os.Stderr
	if err := os.MkdirAll(paths.Logs, 0o755); err == nil {
		if w, err := logfile.NewWriter(paths.Logs, "hlabd.log", logfile.MaxBytes, logfile.Keep); err == nil {
			defer func() { _ = w.Close() }()
			out = io.MultiWriter(os.Stderr, w)
		}
	}
	level := new(slog.LevelVar)
	slog.SetDefault(slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: level})))

	if err := os.MkdirAll(paths.CA, 0o700); err != nil {
		slog.Error("create the CA folder", "err", err)
		return 1
	}
	_ = os.Chmod(paths.CA, 0o700)

	c := cloud.New(cloud.Deps{
		Paths: paths,
		Level: level,
		NewHostNet: func(stateDir string) hostnet.HostNet {
			return hnlinux.New(hnlinux.Options{StateDir: stateDir})
		},
		NewPlatform: func(dataDir, switchName string) (platform.Platform, error) {
			return qemu.New(qemu.Options{DataDir: dataDir, StateDir: paths.State, RuntimeDir: paths.Runtime, Bridge: switchName})
		},
		ListenManagement: func() (net.Listener, error) {
			return linux.ListenManagement(filepath.Join(paths.Runtime, "mgmt.sock"), linux.SystemSessions)
		},
	})
	err = linux.NewServiceHost().Run(
		func(ctx context.Context, params []string) error { return c.Start(ctx, params) },
		func(ctx context.Context, reason sysint.StopReason) error { return c.Stop(ctx, reason) },
	)
	if err != nil {
		slog.Error("service ended", "err", err)
		return 1
	}
	return 0
}
