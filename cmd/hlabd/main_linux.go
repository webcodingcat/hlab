//go:build linux

// Command hlabd is the hlab service on Linux. `install --dev` registers the
// systemd unit and polkit action, `service start [--discard]` and `service
// stop` are run through pkexec by hlab and start or stop the unit, `cleanup`
// runs after the service stopped.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint/linux"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "hlabd: the cloud does not run on Linux yet")
		return 1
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
