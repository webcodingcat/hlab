//go:build windows

package cloud

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// freeDisk returns the free bytes of the drive of path.
func freeDisk(path string) (uint64, error) {
	dir, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(dir, &avail, &total, &free); err != nil {
		return 0, fmt.Errorf("free space of %s: %w", path, err)
	}
	return free, nil
}
