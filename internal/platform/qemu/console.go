//go:build linux

package qemu

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"path/filepath"
	"time"

	"github.com/webcodingcat/hlab/internal/platform"
)

const passwordChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// DialConsole sets a fresh 8-character VNC password of vm, valid for one
// minute (QEMU checks only 8 characters), and connects to its VNC socket.
func (p *Platform) DialConsole(ctx context.Context, vm string) (net.Conn, string, error) {
	if _, err := p.readDef("DialConsole", vm); err != nil {
		return nil, "", err
	}
	r := p.running(vm)
	if r == nil {
		return nil, "", perr(platform.InvalidState, "DialConsole", errors.New("VM is off"))
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return nil, "", perr(platform.Failed, "DialConsole", err)
	}
	for i := range b {
		b[i] = passwordChars[int(b[i])%len(passwordChars)]
	}
	pw := string(b)
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args := map[string]any{"protocol": "vnc", "password": pw, "connected": "keep"}
	if err := r.conn.Execute(cctx, "set_password", args, nil); err != nil {
		return nil, "", perr(platform.Failed, "DialConsole", err)
	}
	args = map[string]any{"protocol": "vnc", "time": "+60"}
	if err := r.conn.Execute(cctx, "expire_password", args, nil); err != nil {
		return nil, "", perr(platform.Failed, "DialConsole", err)
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", filepath.Join(p.vmDir(vm), "vnc.sock"))
	if err != nil {
		return nil, "", perr(platform.Failed, "DialConsole", err)
	}
	return conn, pw, nil
}
