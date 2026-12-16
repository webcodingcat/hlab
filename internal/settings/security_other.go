//go:build !windows

package settings

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// newFileMode is the mode of a new settings file off Windows: the tray
// writes it too, as a member of the folder's group.
const newFileMode = 0o664

// CopySecurity gives dst the mode and group of src; without src, dst gets
// newFileMode (chmod, so the umask does not narrow it).
func CopySecurity(src, dst string) error {
	fi, err := os.Stat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return markNew(dst)
	}
	if err != nil {
		return err
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		// Best effort: only the owner or root may change the group.
		_ = os.Chown(dst, -1, int(st.Gid))
	}
	return os.Chmod(dst, fi.Mode().Perm())
}

// markNew gives a new settings file newFileMode.
func markNew(path string) error { return os.Chmod(path, newFileMode) }
