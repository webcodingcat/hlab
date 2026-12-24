//go:build linux

package qemu

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/qemu/qmp"
)

// endDelay is the time between the end of the QMP connection and the end of
// the process in testStateAtEnd.
const endDelay = 200 * time.Millisecond

// endingQMP answers QMP on the socket sock like a QEMU that ends: it greets,
// accepts every command and closes the connection on query-status. The
// returned channel is closed after that.
func endingQMP(t *testing.T, sock string) <-chan struct{} {
	t.Helper()
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		_, _ = fmt.Fprintln(c, `{"QMP": {"version": {}, "capabilities": []}}`)
		lines := bufio.NewScanner(c)
		for lines.Scan() {
			var cmd struct {
				Execute string          `json:"execute"`
				ID      json.RawMessage `json:"id"`
			}
			if err := json.Unmarshal(lines.Bytes(), &cmd); err != nil || cmd.Execute == "query-status" {
				return
			}
			_, _ = fmt.Fprintf(c, "{\"return\": {}, \"id\": %s}\n", cmd.ID)
		}
	}()
	return closed
}

// testStateAtEnd: a VM whose QEMU has closed its QMP connection and ends a
// moment later is off, and its disk can be detached at once although the
// ended process is still listed.
func testStateAtEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := New(Options{DataDir: t.TempDir(), Tag: "hlabtest"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	def := baseDef()
	dir := p.vmDir(def.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	disk := filepath.Join(dir, "volume.qcow2")
	def.Disks = []DiskDev{{ID: "disk1", Path: disk, LUN: 1}}
	if err := WriteVMDef(dir, def); err != nil {
		t.Fatalf("WriteVMDef: %v", err)
	}

	sock := filepath.Join(dir, "qmp.sock")
	closed := endingQMP(t, sock)
	conn, err := qmp.Dial(ctx, sock)
	if err != nil {
		t.Fatalf("dial QMP: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	r := &vmRun{conn: conn, done: make(chan struct{})}
	p.mu.Lock()
	p.run[def.Name] = r // stays listed, as between the end and its cleanup
	p.mu.Unlock()
	go func() {
		<-closed
		time.Sleep(endDelay) // the process outlives its connection
		close(r.done)
	}()

	if st, err := p.State(ctx, def.Name); err != nil || st != platform.StateOff {
		t.Errorf("State of a VM that is ending = %v, %v; want %v", st, err, platform.StateOff)
	}
	select {
	case <-r.done:
	case <-ctx.Done():
		t.Fatal("the process did not end")
	}
	if err := p.DetachDisk(ctx, def.Name, disk); err != nil {
		t.Errorf("DetachDisk right after the end: %v", err)
	}
}
