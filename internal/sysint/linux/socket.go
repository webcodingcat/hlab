//go:build linux

package linux

import (
	"context"
	"errors"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/webcodingcat/hlab/internal/profile"
)

// DialManagement connects to the management socket of the current profile.
func DialManagement(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", profile.Current().Socket)
}

// ListenManagement listens on the management socket of the current profile,
// replacing a stale socket file. The socket belongs to root and the group of
// the profile, mode 0660.
func ListenManagement() (net.Listener, error) {
	p := profile.Current()
	g, err := user.LookupGroup(p.Group)
	if err != nil {
		return nil, err
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Socket), 0o755); err != nil {
		return nil, err
	}
	if err := os.Remove(p.Socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.Listen("unix", p.Socket)
	if err != nil {
		return nil, err
	}
	err = os.Chown(p.Socket, 0, gid)
	if err == nil {
		err = os.Chmod(p.Socket, 0o660)
	}
	if err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}
