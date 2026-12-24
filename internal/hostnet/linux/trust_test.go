//go:build linux

package linux

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// lookPathOf finds exactly the given tools, in /usr/bin.
func lookPathOf(tools ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		if slices.Contains(tools, name) {
			return "/usr/bin/" + name, nil
		}
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
}

// sameCommand reports whether got is want, its first word given as the
// tool name or the path lookPath found for it.
func sameCommand(got, want []string) bool {
	if len(got) != len(want) || len(got) == 0 {
		return false
	}
	if filepath.Base(got[0]) != want[0] {
		return false
	}
	return slices.Equal(got[1:], want[1:])
}

func TestTrust(t *testing.T) {
	t.Run("DEB_06", func(t *testing.T) {
		for _, c := range []struct {
			name    string
			tools   []string
			dir     string
			add     []string
			remove  []string
			wantErr bool
		}{
			{
				name:   "update-ca-certificates",
				tools:  []string{"update-ca-certificates"},
				dir:    "/usr/local/share/ca-certificates",
				add:    []string{"update-ca-certificates"},
				remove: []string{"update-ca-certificates", "--fresh"},
			},
			{
				name:   "update-ca-trust",
				tools:  []string{"update-ca-trust"},
				dir:    "/etc/ca-certificates/trust-source/anchors",
				add:    []string{"update-ca-trust"},
				remove: []string{"update-ca-trust"},
			},
			{
				name:    "neither",
				wantErr: true,
			},
		} {
			t.Run(c.name, func(t *testing.T) {
				got, err := trustStoreFor(lookPathOf(c.tools...))
				if c.wantErr {
					if err == nil {
						t.Fatalf("trustStoreFor without a tool = %+v, want an error", got)
					}
					for _, tool := range []string{"update-ca-trust", "update-ca-certificates"} {
						if !strings.Contains(err.Error(), tool) {
							t.Errorf("trustStoreFor error %q does not name %s", err, tool)
						}
					}
					return
				}
				if err != nil {
					t.Fatalf("trustStoreFor with %v: %v", c.tools, err)
				}
				if got.Dir != c.dir {
					t.Errorf("Dir = %q, want %q", got.Dir, c.dir)
				}
				if !sameCommand(got.Add, c.add) {
					t.Errorf("Add = %q, want %q", got.Add, c.add)
				}
				if !sameCommand(got.Remove, c.remove) {
					t.Errorf("Remove = %q, want %q", got.Remove, c.remove)
				}
			})
		}
	})
}
