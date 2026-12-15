//go:build linux

package linux

import (
	"context"
	"errors"

	"github.com/webcodingcat/hlab/internal/sysint"
)

// ErrNoCloud is returned where the cloud would have to run on Linux.
var ErrNoCloud = errors.New("the cloud cannot run on Linux in this version yet")

type serviceControl struct{ unit string }

// NewServiceControl returns the ServiceControl of unit. In this version
// Start and Stop return ErrNoCloud and State reports StateStopped.
func NewServiceControl(unit string) sysint.ServiceControl {
	return serviceControl{unit: unit}
}

func (serviceControl) Start(context.Context, ...string) error { return ErrNoCloud }

func (serviceControl) Stop(context.Context) error { return ErrNoCloud }

func (serviceControl) State(context.Context) (string, error) { return sysint.StateStopped, nil }
