//go:build linux

package storageagent

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"
)

// applySSHDGroups makes the members of every group in groups what it says:
// a missing group is created as a system group, and the member list is set
// with gpasswd -M only where /etc/group differs. sshd reads the groups at
// every login, so this needs no reload.
func applySSHDGroups(ctx context.Context, groups map[string][]string) error {
	file, err := os.ReadFile("/etc/group")
	if err != nil {
		return err
	}
	have := map[string][]string{}
	for line := range strings.Lines(string(file)) {
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) < 4 {
			continue
		}
		members := []string{}
		if f[3] != "" {
			members = strings.Split(f[3], ",")
			slices.Sort(members)
		}
		have[f[0]] = members
	}
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		cur, ok := have[name]
		if !ok {
			if _, err := run(ctx, "groupadd", "-r", name); err != nil {
				return err
			}
		}
		if ok && slices.Equal(cur, groups[name]) {
			continue
		}
		if _, err := run(ctx, "gpasswd", "-M", strings.Join(groups[name], ","), name); err != nil {
			return err
		}
	}
	return nil
}
