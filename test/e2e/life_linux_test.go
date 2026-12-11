//go:build e2e && linux

package e2e

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// linuxUnit is the systemd unit of the dev profile.
const linuxUnit = devService + ".service"

// linuxCycleTimeout bounds each step of the shared stop and start: the
// command, the unit's state change and the cloud's state.
const linuxCycleTimeout = 15 * time.Minute

// linuxCycle is the one stop and start of the cloud LLIFE-01 and
// LNX-01/stop share, with what each step gave.
type linuxCycle struct {
	stop, start result // the hlab commands, run without a terminal
	// stopped lists what of the profile was still there once the unit
	// was inactive; nil when that point was not reached.
	stopped []string
	// err is the first step that failed; the steps after it did not run.
	err error
	// reachedInactive: the unit became inactive after the stop.
	reachedInactive bool
}

var (
	linuxCycleOnce sync.Once
	linuxCycleVal  *linuxCycle
)

// sharedLinuxCycle runs the shared stop and start once and returns its record.
func sharedLinuxCycle(t *testing.T) *linuxCycle {
	t.Helper()
	linuxCycleOnce.Do(func() {
		linuxCycleVal = &linuxCycle{}
		linuxCycleVal.err = linuxCycleVal.run()
	})
	return linuxCycleVal
}

func (c *linuxCycle) run() error {
	var err error
	if c.stop, err = hlabDetached(linuxCycleTimeout, "cloud", "stop"); err != nil {
		return fmt.Errorf("hlab cloud stop: %v\n%s", err, c.stop)
	}
	if err := detachedOK("stop", c.stop); err != nil {
		return err
	}
	if err := waitUnit("inactive", linuxCycleTimeout); err != nil {
		return err
	}
	c.reachedInactive = true
	c.stopped = profileLeftovers()

	if c.start, err = hlabDetached(linuxCycleTimeout, "cloud", "start"); err != nil {
		return fmt.Errorf("hlab cloud start: %v\n%s", err, c.start)
	}
	if err := detachedOK("start", c.start); err != nil {
		return err
	}
	if err := waitUnit("active", linuxCycleTimeout); err != nil {
		return err
	}
	return waitCloudState("running", linuxCycleTimeout)
}

// detachedOK fails a command that exited non-zero or asked for a password.
func detachedOK(verb string, r result) error {
	if r.ExitCode != 0 {
		return fmt.Errorf("hlab cloud %s without a terminal: %s", verb, r)
	}
	out := r.Stdout + r.Stderr
	if strings.Contains(strings.ToLower(out), "password") || strings.Contains(out, "AUTHENTICATING") {
		return fmt.Errorf("hlab cloud %s asked for authentication: %s", verb, r)
	}
	return nil
}

// hlabDetached runs hlab in a session of its own (setsid), so it has no
// controlling terminal, with stdin from /dev/null: a password prompt of
// polkit cannot be answered and fails the command instead of waiting.
func hlabDetached(timeout time.Duration, args ...string) (result, error) {
	setsid, err := exec.LookPath("setsid")
	if err != nil {
		return result{ExitCode: -1}, fmt.Errorf("setsid not found: %w", err)
	}
	return command(context.Background(), timeout, nil, "", setsid, append([]string{"--wait", harness.hlab}, args...)...)
}

// unitState returns `systemctl is-active` of the dev unit.
func unitState() (string, error) {
	// is-active exits non-zero for every state but active; the state is on stdout.
	r, err := command(context.Background(), time.Minute, nil, "", "systemctl", "is-active", linuxUnit)
	s := strings.TrimSpace(r.Stdout)
	if s == "" {
		return "", fmt.Errorf("systemctl is-active %s gave no state (%v): %s", linuxUnit, err, r)
	}
	return s, nil
}

// waitUnit waits until the dev unit reports want.
func waitUnit(want string, timeout time.Duration) error {
	var last string
	err := waitFor(timeout, 2*time.Second, func() (bool, error) {
		s, err := unitState()
		if err != nil {
			return false, nil
		}
		last = s
		return s == want, nil
	})
	if err != nil {
		return fmt.Errorf("unit %s did not become %s (last %q): %w", linuxUnit, want, last, err)
	}
	return nil
}

// testLLIFE01Linux: as the non-root test user and without a terminal,
// `hlab cloud stop` and `hlab cloud start` exit 0 without a password
// prompt, the unit becomes inactive and then active, and `hlab cloud
// status` reports running.
func testLLIFE01Linux(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("the test runs as root; the requirement is about a user without root rights")
	}
	c := sharedLinuxCycle(t)
	if c.err != nil {
		t.Fatal(c.err)
	}
}
