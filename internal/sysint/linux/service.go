//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"

	"github.com/webcodingcat/hlab/internal/sysint"
)

const (
	sdDest    = "org.freedesktop.systemd1"
	sdPath    = dbus.ObjectPath("/org/freedesktop/systemd1")
	sdManager = "org.freedesktop.systemd1.Manager"
)

type serviceControl struct{ unit string }

// NewServiceControl returns the ServiceControl of unit, which talks to
// systemd over the system bus. Refusals by polkit or the bus policy are
// sysint.ErrNotPermitted.
func NewServiceControl(unit string) sysint.ServiceControl {
	return serviceControl{unit: unit}
}

func (c serviceControl) Start(ctx context.Context, params ...string) error {
	cfg, err := Paths()
	if err != nil {
		return err
	}
	if err := writeStartParams(cfg.Config, params); err != nil {
		return err
	}
	// The start job is only queued: the caller follows the start through
	// State and the status file; polkit refuses at once (E112).
	conn, err := dbus.SystemBus()
	if err != nil {
		return mapErr(err)
	}
	var job dbus.ObjectPath
	if err := conn.Object(sdDest, sdPath).CallWithContext(ctx, sdManager+".StartUnit", 0, c.unit, "replace").Store(&job); err != nil {
		return mapErr(err)
	}
	return nil
}

func (c serviceControl) Stop(ctx context.Context) error {
	return c.job(ctx, "StopUnit")
}

func (c serviceControl) State(ctx context.Context) (string, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return "", mapErr(err)
	}
	var path dbus.ObjectPath
	if err := conn.Object(sdDest, sdPath).CallWithContext(ctx, sdManager+".LoadUnit", 0, c.unit).Store(&path); err != nil {
		return "", mapErr(err)
	}
	v, err := conn.Object(sdDest, path).GetProperty("org.freedesktop.systemd1.Unit.ActiveState")
	if err != nil {
		return "", mapErr(err)
	}
	s, _ := v.Value().(string)
	switch s {
	case "activating":
		return sysint.StateStarting, nil
	case "active":
		return sysint.StateRunning, nil
	case "deactivating":
		return sysint.StateStopping, nil
	}
	return sysint.StateStopped, nil
}

// job calls StopUnit in mode replace and waits for its job.
func (c serviceControl) job(ctx context.Context, method string) error {
	conn, err := dbus.SystemBus()
	if err != nil {
		return mapErr(err)
	}
	mgr := conn.Object(sdDest, sdPath)
	opts := []dbus.MatchOption{
		dbus.WithMatchSender(sdDest),
		dbus.WithMatchObjectPath(sdPath),
		dbus.WithMatchInterface(sdManager),
		dbus.WithMatchMember("JobRemoved"),
	}
	if err := conn.AddMatchSignalContext(ctx, opts...); err != nil {
		return mapErr(err)
	}
	defer func() { _ = conn.RemoveMatchSignalContext(context.Background(), opts...) }()
	ch := make(chan *dbus.Signal, 64)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)
	if err := mgr.CallWithContext(ctx, sdManager+".Subscribe", 0).Err; err != nil {
		var e dbus.Error
		// Already subscribed is fine.
		if !errors.As(err, &e) || e.Name != "org.freedesktop.systemd1.AlreadySubscribed" {
			return mapErr(err)
		}
	}
	var job dbus.ObjectPath
	if err := mgr.CallWithContext(ctx, sdManager+"."+method, 0, c.unit, "replace").Store(&job); err != nil {
		return mapErr(err)
	}
	for {
		select {
		case sig := <-ch:
			if sig.Name != sdManager+".JobRemoved" || len(sig.Body) < 4 {
				continue
			}
			if p, _ := sig.Body[1].(dbus.ObjectPath); p != job {
				continue
			}
			if res, _ := sig.Body[3].(string); res != "done" {
				return fmt.Errorf("%s of %s: job result %q", method, c.unit, res)
			}
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func mapErr(err error) error {
	var e dbus.Error
	if errors.As(err, &e) {
		switch e.Name {
		case "org.freedesktop.DBus.Error.InteractiveAuthorizationRequired", "org.freedesktop.DBus.Error.AccessDenied":
			return fmt.Errorf("%w: %v", sysint.ErrNotPermitted, err)
		}
	}
	return err
}
