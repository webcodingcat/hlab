//go:build linux

package linux

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/coreos/go-systemd/v22/daemon"

	"github.com/webcodingcat/hlab/internal/sysint"
)

type serviceHost struct{}

// NewServiceHost runs hlabd as a Type=notify systemd service.
func NewServiceHost() sysint.ServiceHost { return serviceHost{} }

// Run follows the protocol of sysint.ServiceHost: STATUS=starting, start,
// READY=1, wait for SIGTERM or SIGINT, STOPPING=1, stop. A signal during the
// start cancels the context given to start.
func (serviceHost) Run(start func(ctx context.Context, params []string) error, stop func(ctx context.Context, reason sysint.StopReason) error) error {
	// Children (QEMU and others) must not inherit the notify socket.
	sock := os.Getenv("NOTIFY_SOCKET")
	_ = os.Unsetenv("NOTIFY_SOCKET")
	notify := func(state string) {
		if sock == "" {
			return
		}
		// Not daemon.SdNotify: it reads the environment, which is cleared.
		_ = os.Setenv("NOTIFY_SOCKET", sock)
		_, _ = daemon.SdNotify(false, state)
		_ = os.Unsetenv("NOTIFY_SOCKET")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	notify("STATUS=starting")
	if err := start(ctx, readStartParams()); err != nil {
		return err
	}
	notify(daemon.SdNotifyReady + "\nSTATUS=running")
	<-ctx.Done()
	notify(daemon.SdNotifyStopping + "\nSTATUS=stopping")
	return stop(context.Background(), sysint.StopRequested)
}

// readStartParams reads and removes the file `hlabd service start` wrote
// into the state folder: one start parameter per line.
func readStartParams() []string {
	paths, err := Paths()
	if err != nil {
		return nil
	}
	f := filepath.Join(paths.State, "start-params")
	data, err := os.ReadFile(f)
	if err != nil {
		return nil
	}
	_ = os.Remove(f)
	var params []string
	for _, l := range strings.Split(string(data), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			params = append(params, l)
		}
	}
	return params
}
