//go:build linux

package linux

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/webcodingcat/hlab/internal/sysint"
)

const extendEvery = 30 * time.Second

type serviceHost struct{}

// NewServiceHost returns the ServiceHost for a systemd unit of Type=notify.
func NewServiceHost() sysint.ServiceHost { return serviceHost{} }

// extendWhile asks systemd for more time every 30 s until the returned
// function is called.
func extendWhile() (done func()) {
	_ = notify(notifyExtend)
	quit := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		t := time.NewTicker(extendEvery)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				_ = notify(notifyExtend)
			case <-quit:
				return
			}
		}
	}()
	return func() { close(quit); <-finished }
}

func (serviceHost) Run(start func(ctx context.Context, params []string) error, stop func(ctx context.Context, reason sysint.StopReason) error) error {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigs)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := extendWhile()
	err := start(ctx, nil)
	done()
	if err != nil {
		return err
	}
	_ = notify(notifyReady)

	<-sigs
	_ = notify(notifyStopping)
	done = extendWhile()
	defer done()
	return stop(context.Background(), sysint.StopRequested)
}
