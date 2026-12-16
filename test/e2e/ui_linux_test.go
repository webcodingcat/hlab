//go:build e2e && linux

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"
)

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
