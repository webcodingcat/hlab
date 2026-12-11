//go:build windows

package settings

import (
	"os"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/profile"
)

func defaultDataFolder() string {
	d := os.Getenv("ProgramData")
	if d == "" {
		d = `C:\ProgramData`
	}
	return filepath.Join(d, profile.Current().DataDirName, "data")
}
