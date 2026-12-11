//go:build e2e && linux

package e2e

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// initTools finds the binaries and tools of the Linux host and refuses to
// run as root.
func initTools() error {
	if os.Geteuid() == 0 {
		return errors.New("the end-to-end tests must run without elevated rights; start them as your user")
	}
	harness.hlab = filepath.Join(harness.root, "bin", "hlab")
	var err error
	if harness.ssh, err = exec.LookPath("ssh"); err != nil {
		return fmt.Errorf("ssh not found on PATH: %w", err)
	}
	if harness.sshKeygen, err = exec.LookPath("ssh-keygen"); err != nil {
		return fmt.Errorf("ssh-keygen not found on PATH: %w", err)
	}
	return nil
}

// systemctlShow returns one property of a unit; "" when systemd has no
// such unit loaded.
func systemctlShow(unit, property string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", property, "--value", unit).Output()
	if err != nil {
		return "", fmt.Errorf("systemctl show %s: %w", unit, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// guardProfiles refuses to run while the release cloud is active and
// unless the dev unit is the one of this working copy.
func guardProfiles() error {
	active, err := systemctlShow(releaseService+".service", "ActiveState")
	if err != nil {
		return err
	}
	if active == "active" || active == "activating" {
		return fmt.Errorf("the release cloud (unit %s.service) is %s; stop it before running the end-to-end tests", releaseService, active)
	}
	load, err := systemctlShow(devService+".service", "LoadState")
	if err != nil {
		return err
	}
	if load != "loaded" {
		return fmt.Errorf("unit %s.service is not installed; run sudo scripts/dev-setup.sh once", devService)
	}
	execStart, err := systemctlShow(devService+".service", "ExecStart")
	if err != nil {
		return err
	}
	want := filepath.Join(harness.root, "bin", "hlabd")
	if !strings.Contains(execStart, "path="+want+" ;") && !strings.Contains(execStart, "path="+want+";") {
		return fmt.Errorf("unit %s.service runs %q, not %q of this working copy; run sudo scripts/dev-setup.sh from this working copy", devService, execStart, want)
	}
	return nil
}

// platformTeardown has nothing to remove on Linux (no WSL folder).
func platformTeardown() error { return nil }
