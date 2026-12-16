package main

import (
	"os/user"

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

// hostMembership reports whether the user may use the service of the profile.
var hostMembership = func() (group, name string, member bool) {
	group = profile.Current().Group
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	ok, err := linux.InGroup()
	return group, name, ok || err != nil
}
