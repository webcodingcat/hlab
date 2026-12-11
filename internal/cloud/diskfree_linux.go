//go:build linux

package cloud

import (
	"fmt"
	"syscall"
)

// freeDisk returns the free bytes of the file system of path.
func freeDisk(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, fmt.Errorf("free space of %s: %w", path, err)
	}
	return st.Bavail * uint64(st.Bsize), nil
}
