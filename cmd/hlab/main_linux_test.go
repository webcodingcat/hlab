package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/user"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/internal/cli"
	"github.com/webcodingcat/hlab/internal/profile"
	"github.com/webcodingcat/hlab/internal/sysint"
)

func TestHLab(t *testing.T) {
	t.Run("LLIFE_02", func(t *testing.T) {
		u, err := user.Current()
		if err != nil {
			t.Fatal(err)
		}
		hint := sysint.GroupHint(profile.Current().Group, u.Username)

		var stdout, stderr bytes.Buffer
		sys := newIO(strings.NewReader(""), &stdout, &stderr)
		// Only the answer of the host is replaced: polkit refuses the
		// start as it does for a user outside the group.
		sys.Service = notPermittedService{}
		sys.Dial = func(context.Context) (net.Conn, error) {
			return nil, fmt.Errorf("dial unix /run/hlab/hlab.sock: %w", sysint.ErrNotPermitted)
		}

		code := cli.Run(context.Background(), []string{"cloud", "start"}, sys)
		if code != 1 {
			t.Errorf("hlab cloud start refused by the host: exit %d, want 1", code)
		}
		want := "sudo usermod -aG " + profile.Current().Group + " " + u.Username
		for _, s := range []string{hint, want} {
			if !strings.Contains(stderr.String(), s) {
				t.Errorf("hlab cloud start refused by the host: stderr %q does not contain %q", stderr.String(), s)
			}
		}
		if strings.Contains(stderr.String(), "interactive authentication") {
			t.Errorf("hlab cloud start refused by the host: stderr %q shows the raw refusal", stderr.String())
		}
	})
}

// notPermittedService answers every start and stop the way polkit refuses
// a user outside the group.
type notPermittedService struct{}

func (notPermittedService) Start(context.Context, ...string) error { return refusal() }

func (notPermittedService) Stop(context.Context) error { return refusal() }

func (notPermittedService) State(context.Context) (string, error) { return sysint.StateStopped, nil }

func refusal() error {
	return fmt.Errorf("access denied as the requested operation requires interactive authentication. "+
		"However, interactive authentication has not been enabled by the calling program: %w", sysint.ErrNotPermitted)
}
