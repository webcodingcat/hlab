package main

import (
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/sysint/linux"
)

var (
	hostPaths = linux.Paths
	hostDial  = linux.DialManagement
)

func hostService() sysint.ServiceControl {
	return linux.NewServiceControl(profile.Current().ServiceName)
}
