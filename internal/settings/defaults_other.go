//go:build !windows

package settings

import (
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/profile"
)

func defaultDataFolder() string {
	return filepath.Join("/var/lib", profile.Current().DataDirName, "data")
}
