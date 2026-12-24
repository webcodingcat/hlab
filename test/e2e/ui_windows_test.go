//go:build e2e && windows

package e2e

import (
	"context"
	"path/filepath"
	"strconv"
	"time"

	"github.com/webcodingcat/hlab/test/traylaunch"
)

// startTray builds cmd/hlab-tray with tag e2e next to the other dev
// binaries and starts it with a user data folder of this run.
func startTray() (*traylaunch.Tray, error) {
	exe := filepath.Join(harness.root, "bin", "hlab-tray-e2e.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := traylaunch.Build(ctx, harness.root, exe); err != nil {
		return nil, err
	}
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return traylaunch.Start(ctx, exe, filepath.Join(harness.tmp, "webview"))
}

// specEnv is what the Playwright specs need to reach the tray: its CDP port.
func specEnv(p *traylaunch.Tray) []string {
	return []string{"HLAB_E2E_CDP_PORT=" + strconv.Itoa(p.Port)}
}
