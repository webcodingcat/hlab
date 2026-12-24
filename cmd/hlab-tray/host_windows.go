package main

import (
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/sysint/windows"
)

var (
	hostPaths = windows.Paths
	hostDial  = windows.DialManagement
)

func hostService() sysint.ServiceControl {
	return windows.NewServiceControl(profile.Current().ServiceName)
}

// hostMembership is nil: every user may use the service.
var hostMembership func() (group, user string, member bool)
