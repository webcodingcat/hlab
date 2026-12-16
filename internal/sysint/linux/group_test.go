//go:build linux

package linux

import (
	"os"
	"os/user"
	"testing"

	"github.com/webcodingcat/hlab/internal/profile"
)

func TestGroup(t *testing.T) {
	t.Run("LLIFE_02", func(t *testing.T) {
		const gid = 954
		for _, c := range []struct {
			name string
			uid  int
			gids []int
			want bool
		}{
			{"member", 1000, []int{1000, 10, gid}, true},
			{"not a member", 1000, []int{1000, 10}, false},
			{"root", 0, []int{0}, true},
		} {
			t.Run(c.name, func(t *testing.T) {
				if got := member(c.uid, c.gids, gid); got != c.want {
					t.Errorf("member(%d, %v, %d) = %v, want %v", c.uid, c.gids, gid, got, c.want)
				}
			})
		}

		t.Run("group missing", func(t *testing.T) {
			// The release profile's group hlab, which a machine without the
			// package does not have.
			old := profile.Name
			profile.Name = "release"
			t.Cleanup(func() { profile.Name = old })
			if _, err := user.LookupGroup(profile.Current().Group); err == nil {
				t.Skipf("the group %s exists on this machine", profile.Current().Group)
			}
			want := os.Geteuid() == 0
			got, err := InGroup()
			if got != want {
				t.Errorf("InGroup() with the group %s missing = %v (error %v), want %v", profile.Current().Group, got, err, want)
			}
		})
	})
}
