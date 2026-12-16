//go:build linux

package linux

import (
	"os"
	"os/user"
	"slices"
	"strconv"

	"github.com/webcodingcat/hlab/internal/profile"
)

// InGroup reports whether the calling process may use the service of the
// profile: root, or the profile's group among the process's groups
// (os.Getgroups, i.e. as of the last login; polkit sees a new member at
// once, the socket only after a new login, so the process groups decide).
func InGroup() (bool, error) {
	uid := os.Geteuid()
	if uid == 0 {
		return true, nil
	}
	g, err := user.LookupGroup(profile.Current().Group)
	if err != nil {
		return false, err
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return false, err
	}
	gids, err := os.Getgroups()
	if err != nil {
		return false, err
	}
	return member(uid, append(gids, os.Getegid()), gid), nil
}

// member is the pure part of InGroup.
func member(uid int, gids []int, gid int) bool {
	return uid == 0 || slices.Contains(gids, gid)
}
