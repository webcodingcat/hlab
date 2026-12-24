// Package traylaunch builds and starts the e2e build of hlab-tray (tag
// e2e) with a remote debugging port, so Playwright can drive its window
// over CDP. The UI end-to-end tests (test/e2e) and the README screenshot
// tool (tools/screenshots) share it.
package traylaunch

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

// Tray is a running e2e tray.
type Tray struct {
	Port int    // CDP port (Windows) or server port (Linux test build) on 127.0.0.1
	URL  string // "http://127.0.0.1:<port>" for StartServer, else ""
	Log  string // file with the tray's stdout and stderr

	cmd     *exec.Cmd
	exited  chan struct{}
	waitErr error
}

// Build builds cmd/hlab-tray of the repository at root with tag e2e and the
// dev profile into exe. The dev profile finds the shipped catalog next to
// bin\, so exe belongs into root\bin.
// On Windows the build has no console (-H windowsgui); on Linux it is the
// GUI build with cgo.
func Build(ctx context.Context, root, exe string) error {
	ldflags := "-X github.com/webcodingcat/hlab/internal/profile.Name=dev"
	if runtime.GOOS == "windows" {
		ldflags += " -H windowsgui"
	}
	return goBuild(ctx, root, exe, "e2e", ldflags, nil)
}

// BuildServer builds the Linux test build of cmd/hlab-tray (Wails server
// mode): tags e2e and server, CGO_ENABLED=0, the dev profile.
func BuildServer(ctx context.Context, root, exe string) error {
	return goBuild(ctx, root, exe, "e2e,server",
		"-X github.com/webcodingcat/hlab/internal/profile.Name=dev", []string{"CGO_ENABLED=0"})
}

func goBuild(ctx context.Context, root, exe, tags, ldflags string, env []string) error {
	build := exec.CommandContext(ctx, "go", "build", "-tags", tags,
		"-ldflags", ldflags, "-o", exe, "./cmd/hlab-tray")
	build.Dir = root
	build.Env = append(os.Environ(), env...)
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("go build -tags %s ./cmd/hlab-tray: %w\n%s", tags, err, out)
	}
	return nil
}

// Start starts exe (built by Build) with a free CDP port and the WebView
// user data folder webviewDir and the environment of this process, and
// waits until the CDP endpoint answers or ctx ends. The tray's output
// goes to hlab-tray-e2e.log next to webviewDir.
func Start(ctx context.Context, exe, webviewDir string) (*Tray, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	t, err := launch(exe, filepath.Join(filepath.Dir(webviewDir), "hlab-tray-e2e.log"),
		"HLAB_E2E_CDP_PORT="+strconv.Itoa(port),
		"HLAB_E2E_WEBVIEW_DIR="+webviewDir)
	if err != nil {
		return nil, err
	}
	t.Port = port
	if err := t.waitHTTP(ctx, fmt.Sprintf("http://127.0.0.1:%d/json/version", port)); err != nil {
		return nil, err
	}
	return t, nil
}

// StartServer starts exe (built by BuildServer) with HLAB_E2E_SERVER_PORT
// set to a free port and its output in hlab-tray-e2e.log in logDir, and
// waits until GET <URL>/health answers 200, the process ends or ctx ends.
func StartServer(ctx context.Context, exe, logDir string) (*Tray, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	t, err := launch(exe, filepath.Join(logDir, "hlab-tray-e2e.log"),
		"HLAB_E2E_SERVER_PORT="+strconv.Itoa(port))
	if err != nil {
		return nil, err
	}
	t.Port = port
	t.URL = fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := t.waitHTTP(ctx, t.URL+"/health"); err != nil {
		return nil, err
	}
	return t, nil
}

// Launch starts exe (built by Build) in this session without waiting for
// anything; its output goes to hlab-tray-native.log in logDir.
func Launch(exe, logDir string) (*Tray, error) {
	return launch(exe, filepath.Join(logDir, "hlab-tray-native.log"))
}

// PID is the process ID of the tray.
func (t *Tray) PID() int { return t.cmd.Process.Pid }

func launch(exe, log string, env ...string) (*Tray, error) {
	t := &Tray{Log: log, exited: make(chan struct{})}
	logf, err := os.Create(t.Log)
	if err != nil {
		return nil, err
	}
	t.cmd = exec.Command(exe)
	t.cmd.Dir = filepath.Dir(filepath.Dir(exe))
	t.cmd.Stdout = logf
	t.cmd.Stderr = logf
	t.cmd.Env = append(os.Environ(), env...)
	if err := t.cmd.Start(); err != nil {
		_ = logf.Close()
		return nil, fmt.Errorf("start %s: %w", exe, err)
	}
	go func() {
		t.waitErr = t.cmd.Wait()
		_ = logf.Close()
		close(t.exited)
	}()
	return t, nil
}

// waitHTTP polls url until it answers 200, the process ends or ctx ends;
// in the last two cases it stops the tray and returns the error.
func (t *Tray) waitHTTP(ctx context.Context, url string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-t.exited:
			return fmt.Errorf("the e2e tray ended at start (%v); its log: %s", t.waitErr, t.Log)
		default:
		}
		if resp, err := client.Get(url); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("tray endpoint %s: %w", url, ctx.Err())
		case <-tick.C:
		}
	}
}

// Done is closed when the tray process has ended.
func (t *Tray) Done() <-chan struct{} { return t.exited }

// Err is how the tray process ended; valid once Done is closed.
func (t *Tray) Err() error { return t.waitErr }

// Stop ends the tray process and waits up to a minute for it.
func (t *Tray) Stop() {
	select {
	case <-t.exited:
		return
	default:
	}
	_ = t.cmd.Process.Kill()
	select {
	case <-t.exited:
	case <-time.After(time.Minute):
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}
