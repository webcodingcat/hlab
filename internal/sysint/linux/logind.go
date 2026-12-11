//go:build linux

package linux

import (
	"context"
	"fmt"

	"github.com/godbus/dbus/v5"
)

// logindSessions lists the sessions of systemd-logind with their class and
// state, read over the system bus.
func logindSessions(ctx context.Context) ([]Session, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to the system bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	const dest = "org.freedesktop.login1"
	var list []struct {
		ID   string
		UID  uint32
		User string
		Seat string
		Path dbus.ObjectPath
	}
	if err := conn.Object(dest, "/org/freedesktop/login1").CallWithContext(ctx, dest+".Manager.ListSessions", 0).Store(&list); err != nil {
		return nil, fmt.Errorf("list the login sessions: %w", err)
	}
	var out []Session
	for _, s := range list {
		obj := conn.Object(dest, s.Path)
		class, err := obj.GetProperty(dest + ".Session.Class")
		if err != nil {
			continue // the session ended meanwhile
		}
		state, err := obj.GetProperty(dest + ".Session.State")
		if err != nil {
			continue
		}
		c, _ := class.Value().(string)
		st, _ := state.Value().(string)
		out = append(out, Session{UID: s.UID, Class: c, State: st})
	}
	return out, nil
}
