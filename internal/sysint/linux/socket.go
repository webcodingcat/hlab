//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
)

// DialManagement connects to the management socket of the current profile.
func DialManagement(ctx context.Context) (net.Conn, error) {
	return dialSocket(ctx, profile.Current().Socket)
}

// dialSocket connects to the socket at path; a socket that refuses the
// caller gives an error that is sysint.ErrNotPermitted.
func dialSocket(ctx context.Context, path string) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
		return nil, fmt.Errorf("%w: %w", sysint.ErrNotPermitted, err)
	}
	return conn, err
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

// ShareDataFolder makes the data folder belong to root and the group of the
// profile, mode 0750, so the members of that group can read the VM
// definitions; it also fixes a folder that already exists.
func ShareDataFolder(dir string) error {
	gid, err := profileGID()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.Chown(dir, 0, gid); err != nil {
		return err
	}
	return os.Chmod(dir, 0o750)
}

// ShareFolder makes dir and the files in it belong to root and the group of
// the profile, dir with dirMode plus setgid (new files get the group) and
// the files with fileMode, so the members of that group can read what hlabd
// writes there (the log, the updated catalog) and write the config files
// the tray writes too; it also fixes what already exists.
func ShareFolder(dir string, dirMode, fileMode os.FileMode) error {
	gid, err := profileGID()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	if err := os.Chown(dir, 0, gid); err != nil {
		return err
	}
	if err := os.Chmod(dir, dirMode|os.ModeSetgid); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		f := filepath.Join(dir, e.Name())
		if err := os.Chown(f, 0, gid); err != nil {
			return err
		}
		if err := os.Chmod(f, fileMode); err != nil {
			return err
		}
	}
	return nil
}

// profileGID is the numeric id of the group of the current profile.
func profileGID() (int, error) {
	g, err := user.LookupGroup(profile.Current().Group)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(g.Gid)
}
