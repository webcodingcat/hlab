//go:build e2e && windows

package e2e

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

// The harness runs against the dev profile: service hlab-dev, data folder
// %ProgramData%\hlab-dev, binaries in bin\ of this working copy.
const (
	devService     = "hlab-dev"
	releaseService = "hlab"
	vmPrefix       = "hlab-dev"
	hlabExe        = "hlab.exe"
	sshExe         = "ssh.exe"
	sshKeygenExe   = "ssh-keygen.exe"
	// managementPipe is the management API of the dev profile.
	managementPipe = `\\.\pipe\hlab-dev`
)

// hostSnapshot is only taken on Linux.
type hostSnapshot struct{}

func takeHostSnapshot() (hostSnapshot, error) { return hostSnapshot{}, nil }

// rowSkipped: every row runs on Windows.
func rowSkipped(string) (string, bool) { return "", false }

// The Linux rows do not exist on Windows.
func linuxSerialRows(*testing.T)   {}
func linuxParallelRows(*testing.T) {}

// hostCheckUser refuses elevated rights.
func hostCheckUser() error {
	elevated, err := isElevated()
	if err != nil {
		return err
	}
	if elevated {
		return errors.New("the end-to-end tests must run without elevated rights; start the terminal normally")
	}
	return nil
}

// systemTool prefers the Windows OpenSSH tools over others on PATH.
func systemTool(name string) string {
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

func guardProfiles() error {
	svcs, err := services(releaseService, devService)
	if err != nil {
		return err
	}
	if rel, ok := svcs[releaseService]; ok && rel.State != "Stopped" {
		return fmt.Errorf("the release cloud (service %q) is %s; stop it before running the end-to-end tests", releaseService, rel.State)
	}
	dev, ok := svcs[devService]
	if !ok {
		return fmt.Errorf("service %q is not installed; run scripts\\dev-setup.ps1 once in an administrator terminal", devService)
	}
	want := filepath.Join(harness.root, "bin", "hlabd.exe")
	got := serviceExe(dev.PathName)
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(want)) {
		return fmt.Errorf("service %q runs %q, not %q of this working copy; run scripts\\dev-setup.ps1 from this working copy", devService, got, want)
	}
	return nil
}

// serviceExe extracts the program from a service command line.
func serviceExe(pathName string) string {
	p := strings.TrimSpace(pathName)
	if strings.HasPrefix(p, `"`) {
		if i := strings.Index(p[1:], `"`); i >= 0 {
			return p[1 : i+1]
		}
	}
	if i := strings.Index(strings.ToLower(p), ".exe"); i >= 0 {
		return p[:i+4]
	}
	return p
}

// reloadSettings sends POST /mgmt/v1/settings/reload through the pipe.
func reloadSettings() error {
	client := &http.Client{
		Timeout: time.Minute,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return winio.DialPipeContext(ctx, managementPipe)
		}},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Post("http://hlab/mgmt/v1/settings/reload", "application/json", nil)
	if err != nil {
		return fmt.Errorf("POST /mgmt/v1/settings/reload: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("POST /mgmt/v1/settings/reload: status %d", resp.StatusCode)
	}
	return nil
}
