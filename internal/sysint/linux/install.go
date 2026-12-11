//go:build linux

package linux

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
)

var _ sysint.Installer = (*Installer)(nil)

// Installer writes the systemd unit and the polkit action of the dev
// profile.
type Installer struct{}

// NewInstaller returns the installer of the current profile.
func NewInstaller() sysint.Installer { return &Installer{} }

// Install registers the service of the current profile for the running
// hlabd. Only the dev profile is installed this way; the package installs
// the release service.
func (*Installer) Install(dev bool) error {
	if !dev {
		return errors.New("only --dev is supported: the package installs the release service")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	name := profile.Current().ServiceName
	files := map[string]string{
		"/etc/systemd/system/" + name + ".service":                               unit(name, exe),
		"/usr/share/polkit-1/actions/io.github.webcodingcat." + name + ".policy": policy(name, exe),
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %w: %s", err, out)
	}
	return nil
}

func unit(name, exe string) string {
	return fmt.Sprintf(`[Unit]
Description=%s cloud

[Service]
Type=notify
NotifyAccess=main
ExecStart=%s
ExecStopPost=%s cleanup
KillMode=mixed
TimeoutStartSec=75min
TimeoutStopSec=15min
RuntimeDirectory=%[1]s
RuntimeDirectoryMode=0755
StateDirectory=%[1]s
StateDirectoryMode=0755
LogsDirectory=%[1]s
LogsDirectoryMode=0755
ConfigurationDirectory=%[1]s
ConfigurationDirectoryMode=0755
`, name, exe, exe)
}

func policy(name, exe string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE policyconfig PUBLIC "-//freedesktop//DTD PolicyKit Policy Configuration 1.0//EN" "http://www.freedesktop.org/standards/PolicyKit/1/policyconfig.dtd">
<policyconfig>
  <action id="io.github.webcodingcat.%s.service">
    <description>Start and stop the %[1]s service</description>
    <message>Authentication is required to start or stop the %[1]s service</message>
    <defaults>
      <allow_any>auth_admin</allow_any>
      <allow_inactive>auth_admin</allow_inactive>
      <allow_active>yes</allow_active>
    </defaults>
    <annotate key="org.freedesktop.policykit.exec.path">%s</annotate>
  </action>
</policyconfig>
`, name, exe)
}
