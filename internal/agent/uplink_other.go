//go:build !linux

package agent

import (
	"context"

	"github.com/webcodingcat/hlab/internal/agentapi"
)

type uplink struct{}

// NewUplink returns the uplink Applier; outside Linux it does nothing.
func NewUplink() Applier { return uplink{} }

func (uplink) Name() string { return "uplink" }

func (uplink) Apply(context.Context, agentapi.Config) error { return nil }
