//go:build linux

package linux_test

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	sysl "github.com/webcodingcat/hlab/internal/sysint/linux"
)

func TestManagement(t *testing.T) {
	t.Run("LLIFE-01", func(t *testing.T) {
		const uid = 1000
		for _, tc := range []struct {
			name     string
			uid      uint32
			sessions []sysl.Session
			want     bool
		}{
			{name: "root without session", uid: 0, want: true},
			{name: "user session", uid: uid, sessions: []sysl.Session{{UID: uid, Class: "user", State: "active"}}, want: true},
			{name: "user-early session", uid: uid, sessions: []sysl.Session{{UID: uid, Class: "user-early", State: "online"}}, want: true},
			{name: "user-light session", uid: uid, sessions: []sysl.Session{{UID: uid, Class: "user-light", State: "online"}}, want: true},
			{name: "only manager session", uid: uid, sessions: []sysl.Session{{UID: uid, Class: "manager", State: "active"}}},
			{name: "only background session", uid: uid, sessions: []sysl.Session{{UID: uid, Class: "background", State: "active"}}},
			{name: "closing user session", uid: uid, sessions: []sysl.Session{{UID: uid, Class: "user", State: "closing"}}},
			{name: "other uid's session", uid: uid, sessions: []sysl.Session{{UID: uid + 1, Class: "user", State: "active"}}},
			{name: "no session", uid: uid},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := sysl.PeerAllowed(tc.uid, tc.sessions); got != tc.want {
					t.Errorf("PeerAllowed(%d, %+v) = %v, want %v", tc.uid, tc.sessions, got, tc.want)
				}
			})
		}

		t.Run("socket", func(t *testing.T) {
			if os.Getuid() == 0 {
				t.Skip("root is always allowed; the refused peer needs a non-root test user")
			}
			dir, err := os.MkdirTemp("", "mgmt")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			path := filepath.Join(dir, "mgmt.sock")

			me := uint32(os.Getuid())
			var allow atomic.Bool
			l, err := sysl.ListenManagement(path, func(context.Context) ([]sysl.Session, error) {
				if allow.Load() {
					return []sysl.Session{{UID: me, Class: "user", State: "active"}}, nil
				}
				return nil, nil
			})
			if err != nil {
				t.Fatalf("ListenManagement: %v", err)
			}
			t.Cleanup(func() { _ = l.Close() })

			fi, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm() != 0o666 {
				t.Errorf("socket mode %v, want 0666", fi.Mode().Perm())
			}

			accepted := make(chan net.Conn, 2)
			go func() {
				for {
					c, err := l.Accept()
					if err != nil {
						return
					}
					accepted <- c
				}
			}()

			// Refused: the connection is closed and not handed out.
			refused, err := net.DialTimeout("unix", path, 5*time.Second)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer func() { _ = refused.Close() }()
			_ = refused.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := refused.Read(make([]byte, 1)); !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) && !errors.Is(err, syscall.ECONNRESET) {
				t.Errorf("read on the refused connection: %v, want it closed", err)
			}
			select {
			case c := <-accepted:
				_ = c.Close()
				t.Error("the refused connection was handed out")
			default:
			}

			// Allowed: the connection is handed out.
			allow.Store(true)
			ok, err := net.DialTimeout("unix", path, 5*time.Second)
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer func() { _ = ok.Close() }()
			if _, err := ok.Write([]byte("x")); err != nil {
				t.Fatalf("write: %v", err)
			}
			select {
			case c := <-accepted:
				defer func() { _ = c.Close() }()
				_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
				buf := make([]byte, 1)
				if _, err := io.ReadFull(c, buf); err != nil || buf[0] != 'x' {
					t.Errorf("read on the handed-out connection: %q, %v, want %q", buf, err, "x")
				}
			case <-time.After(5 * time.Second):
				t.Error("the allowed connection was not handed out within 5 s")
			}
		})
	})
}
