//go:build e2e && linux

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/test/traylaunch"
)

// startTray builds the Linux test build of the tray (Wails server mode)
// next to the other dev binaries and starts it.
func startTray() (*traylaunch.Tray, error) {
	exe := filepath.Join(harness.root, "bin", "hlab-tray-e2e")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := traylaunch.BuildServer(ctx, harness.root, exe); err != nil {
		return nil, err
	}
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return traylaunch.StartServer(ctx, exe, harness.tmp)
}

// specEnv is what the Playwright specs need to reach the tray: the URL of
// its server.
func specEnv(p *traylaunch.Tray) []string {
	return []string{"HLAB_E2E_SERVER_URL=" + p.URL}
}

// trayCall calls a bound method of the shared test build by a POST to
// <URL>/wails/runtime and returns the JSON result; an error answer fails t.
func trayCall(t *testing.T, fqn string, args ...any) json.RawMessage {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"object": 0, "method": 0,
		"args": map[string]any{"call-id": fmt.Sprint(time.Now().UnixNano()), "methodName": fqn, "args": args},
	})
	if err != nil {
		t.Fatalf("tray call %s: %v", fqn, err)
	}
	req, err := http.NewRequest(http.MethodPost, sharedTray(t).URL+"/wails/runtime", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("tray call %s: %v", fqn, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-wails-client-id", "e2e")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("tray call %s: %v", fqn, err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		t.Fatalf("tray call %s: HTTP %d: %s", fqn, resp.StatusCode, out)
	}
	return out
}
