//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/webcodingcat/hlab/internal/discard"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
)

type serviceControl struct{ unit, hlabd string }

// NewServiceControl controls the systemd unit (for example "hlab.service")
// through `pkexec <hlabd> service ...` and reads its state over the system
// bus, which needs no rights.
func NewServiceControl(unit, hlabd string) sysint.ServiceControl {
	return &serviceControl{unit: unit, hlabd: hlabd}
}

func (c *serviceControl) Start(ctx context.Context, params ...string) error {
	args := []string{"service", "start"}
	for _, p := range params {
		if p != discard.Param {
			return fmt.Errorf("start the cloud: unknown start parameter %q", p)
		}
		args = append(args, "--discard")
	}
	return c.pkexec(ctx, "start", args, "start")
}

func (c *serviceControl) Stop(ctx context.Context) error {
	return c.pkexec(ctx, "stop", []string{"service", "stop"}, "stop")
}

func (c *serviceControl) pkexec(ctx context.Context, verb string, args []string, what string) error {
	out, err := exec.CommandContext(ctx, "pkexec", append([]string{c.hlabd}, args...)...).CombinedOutput()
	if err == nil {
		return nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127) {
		return fmt.Errorf("not allowed to %s the cloud", what)
	}
	return fmt.Errorf("%s the cloud: %w: %s", verb, err, strings.TrimSpace(string(out)))
}

// ErrNotInstalled is wrapped by the State error of a unit systemd does not know.
var ErrNotInstalled = errors.New("service not installed")

func (c *serviceControl) State(ctx context.Context) (string, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return "", fmt.Errorf("connect to the system bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	obj := conn.Object("org.freedesktop.systemd1", dbus.ObjectPath("/org/freedesktop/systemd1/unit/"+escapeUnit(c.unit)))
	prop := func(name string) (string, error) {
		v, err := obj.GetProperty("org.freedesktop.systemd1.Unit." + name)
		if err != nil {
			return "", fmt.Errorf("read %s of %s: %w", name, c.unit, err)
		}
		s, _ := v.Value().(string)
		return s, nil
	}
	load, err := prop("LoadState")
	if err != nil {
		return "", err
	}
	if load == "not-found" {
		if profile.Current().Name == "release" {
			return "", fmt.Errorf("the cloud service %s is not installed; install the hlab package: %w", c.unit, ErrNotInstalled)
		}
		return "", fmt.Errorf("the cloud service %s is not installed; run sudo scripts/dev-setup.sh: %w", c.unit, ErrNotInstalled)
	}
	active, err := prop("ActiveState")
	if err != nil {
		return "", err
	}
	switch active {
	case "activating":
		return sysint.StateStarting, nil
	case "active":
		return sysint.StateRunning, nil
	case "deactivating":
		return sysint.StateStopping, nil
	case "inactive", "failed":
		return sysint.StateStopped, nil
	}
	return "", fmt.Errorf("unknown state %q of %s", active, c.unit)
}

// escapeUnit escapes a unit name for its D-Bus object path: every byte
// outside [A-Za-z0-9] becomes _xx (hex), a leading digit too.
func escapeUnit(name string) string {
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' && i > 0 {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "_%02x", ch)
		}
	}
	return b.String()
}
