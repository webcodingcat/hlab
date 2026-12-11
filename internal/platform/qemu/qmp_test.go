//go:build linux

package qemu_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform/qemu"
)

// qmpCommand is a command as the fake server reads it.
type qmpCommand struct {
	Execute   string          `json:"execute"`
	Arguments json.RawMessage `json:"arguments"`
	ID        json.RawMessage `json:"id"`
}

// fakeQMP is one QMP connection of a fake QEMU on a Unix socket.
type fakeQMP struct {
	conn net.Conn
	in   *bufio.Scanner
}

func (f *fakeQMP) read() (qmpCommand, error) {
	var c qmpCommand
	if !f.in.Scan() {
		if err := f.in.Err(); err != nil {
			return c, err
		}
		return c, errors.New("connection closed")
	}
	err := json.Unmarshal(f.in.Bytes(), &c)
	return c, err
}

func (f *fakeQMP) write(line string) error {
	_, err := f.conn.Write([]byte(line + "\n"))
	return err
}

// reply answers c with "return" (or "error" when errClass is set), echoing its id.
func reply(c qmpCommand, ret, errClass, errDesc string) string {
	id := ""
	if len(c.ID) > 0 {
		id = `, "id": ` + string(c.ID)
	}
	if errClass != "" {
		return fmt.Sprintf(`{"error": {"class": %q, "desc": %q}%s}`, errClass, errDesc, id)
	}
	return fmt.Sprintf(`{"return": %s%s}`, ret, id)
}

func event(name, data string) string {
	return fmt.Sprintf(`{"event": %q, "data": %s, "timestamp": {"seconds": 1765450000, "microseconds": 1}}`, name, data)
}

func TestQMP(t *testing.T) {
	t.Run("LNX-01", func(t *testing.T) {
		dir, err := os.MkdirTemp("", "qmp")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		path := filepath.Join(dir, "qmp.sock")
		l, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })

		// The server's script; its failures arrive on serverErr.
		serverErr := make(chan error, 1)
		go func() {
			serverErr <- func() error {
				conn, err := l.Accept()
				if err != nil {
					return err
				}
				defer func() { _ = conn.Close() }()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				f := &fakeQMP{conn: conn, in: bufio.NewScanner(conn)}
				if err := f.write(`{"QMP": {"version": {"qemu": {"micro": 2, "minor": 2, "major": 8}, "package": ""}, "capabilities": ["oob"]}}`); err != nil {
					return err
				}
				c, err := f.read()
				if err != nil {
					return fmt.Errorf("read capabilities: %w", err)
				}
				if c.Execute != "qmp_capabilities" {
					return fmt.Errorf("first command %q, want qmp_capabilities", c.Execute)
				}
				if err := f.write(reply(c, `{}`, "", "")); err != nil {
					return err
				}
				// Two concurrent commands, answered in reverse order with events in between.
				first, err := f.read()
				if err != nil {
					return err
				}
				second, err := f.read()
				if err != nil {
					return err
				}
				for _, line := range []string{
					event("STOP", `{}`),
					reply(second, fmt.Sprintf(`{"for": %q}`, second.Execute), "", ""),
					event("RESUME", `{"n": 2}`),
					reply(first, fmt.Sprintf(`{"for": %q}`, first.Execute), "", ""),
				} {
					if err := f.write(line); err != nil {
						return err
					}
				}
				c, err = f.read()
				if err != nil {
					return err
				}
				if err := f.write(reply(c, "", "GenericError", "no such thing")); err != nil {
					return err
				}
				// Keep the connection until the client closes it.
				_, _ = f.read()
				return nil
			}()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		q, err := qemu.DialQMP(ctx, path)
		if err != nil {
			t.Fatalf("DialQMP: %v", err)
		}
		defer func() { _ = q.Close() }()

		var wg sync.WaitGroup
		got := map[string]string{}
		var mu sync.Mutex
		for _, cmd := range []string{"query-status", "query-name"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var r struct {
					For string `json:"for"`
				}
				err := q.Execute(ctx, cmd, nil, &r)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					t.Errorf("Execute(%s): %v", cmd, err)
				}
				got[cmd] = r.For
			}()
		}
		wg.Wait()
		for _, cmd := range []string{"query-status", "query-name"} {
			if got[cmd] != cmd {
				t.Errorf("Execute(%s) got the reply for %q", cmd, got[cmd])
			}
		}

		err = q.Execute(ctx, "query-nothing", map[string]any{"a": 1}, nil)
		var qe *qemu.QMPError
		if !errors.As(err, &qe) {
			t.Fatalf("Execute(query-nothing) = %v, want *qemu.QMPError", err)
		}
		if qe.Class != "GenericError" || qe.Desc != "no such thing" {
			t.Errorf("QMPError = %+v, want class GenericError, desc %q", qe, "no such thing")
		}

		for _, want := range []struct{ name, data string }{{"STOP", `{}`}, {"RESUME", `{"n": 2}`}} {
			select {
			case ev, ok := <-q.Events():
				if !ok {
					t.Fatalf("Events closed, want %s", want.name)
				}
				if ev.Name != want.name || !sameJSON(ev.Data, want.data) {
					t.Errorf("event %s %s, want %s %s", ev.Name, ev.Data, want.name, want.data)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("no event %s within 5 s", want.name)
			}
		}

		_ = q.Close()
		select {
		case err := <-serverErr:
			if err != nil {
				t.Errorf("fake QMP server: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("fake QMP server still running 5 s after Close")
		}
	})
}

func sameJSON(a json.RawMessage, b string) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return false
	}
	xs, _ := json.Marshal(x)
	ys, _ := json.Marshal(y)
	return string(xs) == string(ys)
}
