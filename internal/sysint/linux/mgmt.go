//go:build linux

package linux

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// Session is a logind session.
type Session struct {
	UID          uint32
	Class, State string // logind Session.Class and State
}

// PeerAllowed: uid 0, or a session of uid with class user, user-early or
// user-light whose state is not "closing".
func PeerAllowed(uid uint32, sessions []Session) bool {
	if uid == 0 {
		return true
	}
	for _, s := range sessions {
		if s.UID == uid && s.State != "closing" &&
			(s.Class == "user" || s.Class == "user-early" || s.Class == "user-light") {
			return true
		}
	}
	return false
}

type mgmtListener struct {
	*net.UnixListener
	sessions func(ctx context.Context) ([]Session, error)
}

// ListenManagement listens on path (mode 0666) and hands out only
// connections whose peer (SO_PEERCRED) PeerAllowed accepts with the
// sessions read at accept time; others are closed.
func ListenManagement(path string, sessions func(ctx context.Context) ([]Session, error)) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ul, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o666); err != nil {
		_ = ul.Close()
		return nil, err
	}
	return &mgmtListener{UnixListener: ul, sessions: sessions}, nil
}

func (l *mgmtListener) Accept() (net.Conn, error) {
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if l.allowed(c) {
			return c, nil
		}
		_ = c.Close()
	}
}

func (l *mgmtListener) allowed(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	var cred *unix.Ucred
	var cerr error
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil || cerr != nil {
		return false
	}
	if cred.Uid == 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ss, err := l.sessions(ctx)
	if err != nil {
		return false
	}
	return PeerAllowed(cred.Uid, ss)
}

// DialManagement connects to the management socket of the current profile.
func DialManagement(ctx context.Context) (net.Conn, error) {
	p, err := Paths()
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	return d.DialContext(ctx, "unix", filepath.Join(p.Runtime, "mgmt.sock"))
}

// SystemSessions reads the sessions from systemd-logind.
func SystemSessions(ctx context.Context) ([]Session, error) { return logindSessions(ctx) }
