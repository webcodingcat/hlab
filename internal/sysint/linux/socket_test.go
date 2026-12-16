//go:build linux

package linux

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/sysint"
)

func TestSocket(t *testing.T) {
	t.Run("LLIFE_02", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root is never refused by a socket's mode")
		}
		// A socket the caller may not write to, as the management socket
		// (root:<group> 0660) is to a user outside the group.
		path := filepath.Join(t.TempDir(), "hlab.sock")
		l, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, err := dialSocket(ctx, path)
		if err == nil {
			_ = conn.Close()
			t.Fatal("dial of a socket that refuses the caller succeeded")
		}
		if !errors.Is(err, sysint.ErrNotPermitted) {
			t.Errorf("dial of a socket that refuses the caller: error %v, want one that is sysint.ErrNotPermitted", err)
		}
	})
}
