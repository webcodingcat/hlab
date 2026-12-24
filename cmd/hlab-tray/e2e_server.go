//go:build e2e && server

package main

import (
	"os"
	"strconv"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/webcodingcat/hlab/internal/bridge"
)

// The Linux test build runs in Wails server mode: no window, the pages are
// served on 127.0.0.1 and the port the harness picked, and Playwright's
// own browser opens them. The console proxy admits that origin, and the
// cloud poll starts directly, because ApplicationStarted never fires in
// server mode.
func init() {
	port := os.Getenv("HLAB_E2E_SERVER_PORT")
	if p, err := strconv.Atoi(port); err == nil && p > 0 {
		consoleOrigins = []string{"127.0.0.1:" + port}
	}
	next := e2eOptions
	e2eOptions = func(o *application.Options) {
		next(o)
		o.Server.Host = "127.0.0.1"
		if p, err := strconv.Atoi(port); err == nil && p > 0 {
			o.Server.Port = p
		}
	}
	var mu sync.Mutex
	var clip string
	clipboardText = func() (string, bool) {
		mu.Lock()
		defer mu.Unlock()
		return clip, true
	}
	setClipboard = func(text string) {
		mu.Lock()
		defer mu.Unlock()
		clip = text
	}
	trayProbe = func() bridge.TrayHost {
		return bridge.TrayHost{SessionBus: true, Watcher: true, HostRegistered: true}
	}
	startPoll = func(_ *application.App, run func()) { go run() }
}
