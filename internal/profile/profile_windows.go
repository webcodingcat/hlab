//go:build windows

package profile

import (
	"os"
	"path/filepath"
)

var (
	release = Profile{
		Name:        "release",
		ServiceName: "hlab",
		PipeName:    `\\.\pipe\hlab`,
		DataDirName: "hlab",
		Tag:         "hlab",
	}
	dev = Profile{
		Name:        "dev",
		ServiceName: "hlab-dev",
		PipeName:    `\\.\pipe\hlab-dev`,
		DataDirName: "hlab-dev",
		Tag:         "hlab-dev",
	}
)

// DefaultDataFolder is the default storage.data_folder of the current
// profile: %ProgramData%\<n>\data.
func DefaultDataFolder() string {
	d := os.Getenv("ProgramData")
	if d == "" {
		d = `C:\ProgramData`
	}
	return filepath.Join(d, Current().DataDirName, "data")
}
