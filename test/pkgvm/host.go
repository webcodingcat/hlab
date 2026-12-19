//go:build e2e && linux

// Package pkgvm is the shared harness of the package tests (test/archpkg,
// test/debpkg): it boots a cloud image in a QEMU VM with KVM on an overlay,
// with a cidata seed creating the users UserSudo and UserMember, and runs
// commands in it over SSH. The image and the VM memory are parameters; the
// steps of a package test (install, upgrade, removal) stay with the test.
package pkgvm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Users of the VM: UserSudo may use sudo without a password and is not in
// the group hlab; UserMember has no sudo and is added to hlab by the test.
const (
	UserSudo   = "t"
	UserMember = "u"
)

// Deadlines of the steps (E111); each SSH command has one of its own.
const (
	BootTimeout = 3 * time.Minute
	// FirstStartTimeout is about twice the longest first start with both
	// Debian-family VMs downloading at once: one measured 8m47s, the slowest
	// was about 11 minutes (estimated from its whole test); one was cut off
	// at the former limit of 10 minutes.
	FirstStartTimeout = 20 * time.Minute
	StartTimeout      = 5 * time.Minute
	StopTimeout       = time.Minute
	CmdTimeout        = time.Minute
	CopyTimeout       = 5 * time.Minute
	DownloadTimeout   = 20 * time.Minute
)

// Result is the outcome of one external command.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

func (r Result) String() string {
	return fmt.Sprintf("exit %d\nstdout: %s\nstderr: %s", r.ExitCode, r.Stdout, r.Stderr)
}

// Output is stdout and stderr together, as a user sees them.
func (r Result) Output() string {
	return r.Stdout + r.Stderr
}

// Command runs a program on the host in dir ("" for the current folder)
// with no input; the deadline ends a hanging command.
func Command(dir string, timeout time.Duration, name string, args ...string) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	r := Result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: -1}
	if cmd.ProcessState != nil {
		r.ExitCode = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		return r, fmt.Errorf("%s did not finish within %s", filepath.Base(name), timeout)
	}
	return r, err
}

// WaitFor polls cond until it is true, it fails, or the deadline passes.
func WaitFor(timeout, interval time.Duration, cond func() (bool, error)) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		ok, err := cond()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("condition not met within %s", timeout)
		}
		<-ticker.C
	}
}

// Logged logs a test's start, end and elapsed time.
func Logged(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		start := time.Now()
		t.Logf("%s start %s", t.Name(), start.Format(time.RFC3339))
		t.Cleanup(func() {
			end := time.Now()
			t.Logf("%s end %s after %s", t.Name(), end.Format(time.RFC3339), end.Sub(start).Round(time.Second))
		})
		f(t)
	}
}

// RepoRoot is the folder holding go.mod, searched upwards from the current
// folder.
func RepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repository root (go.mod) not found")
		}
		dir = parent
	}
}

// CheckHost fails unless KVM and every named tool are present; the tools
// of the VM itself (QEMU, ssh) are always checked.
func CheckHost(tools ...string) error {
	need := append([]string{"qemu-system-x86_64", "qemu-img", "ssh", "scp", "ssh-keygen"}, tools...)
	for _, tool := range need {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s is needed on the host: %w", tool, err)
		}
	}
	if _, err := os.Stat("/dev/kvm"); err != nil {
		return fmt.Errorf("KVM is needed on the host: %w", err)
	}
	return nil
}

// WorkDir creates a new temp folder for a run below the user cache folder:
// an overlay grows to several GiB and /tmp is often tmpfs. The caller
// removes it.
func WorkDir(prefix string) (string, error) {
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(cacheRoot, "hlab-e2e")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, prefix+"-")
}
