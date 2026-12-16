//go:build linux

package linux

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"time"
)

const restoreFile = "hostnet-restore.json"

// restoreRecord is what /etc/resolv.conf was before hlab took it over.
type restoreRecord struct {
	Exists  bool        `json:"exists"`
	Target  string      `json:"target,omitempty"`  // symlink target; "" for a regular file
	Content []byte      `json:"content,omitempty"` // content, also read through a symlink
	Perm    fs.FileMode `json:"perm,omitempty"`

	Resolvconf bool `json:"resolvconf,omitempty"` // names were added through resolvconf; nothing else to put back
}

func (h *HostNet) recordPath() string {
	if h.opts.StateDir == "" {
		return ""
	}
	return filepath.Join(h.opts.StateDir, restoreFile)
}

// readRecord returns the record of a takeover that is still in place.
func (h *HostNet) readRecord() (restoreRecord, bool) {
	var rec restoreRecord
	p := h.recordPath()
	if p == "" {
		return rec, false
	}
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &rec) != nil {
		return rec, false
	}
	return rec, true
}

// writeAtomic puts a regular file at path with mode perm, replacing whatever
// is there (a symlink included).
func writeAtomic(path string, content []byte, perm fs.FileMode) error {
	tmp := path + ".hlab-tmp"
	if err := os.WriteFile(tmp, content, perm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// takeOver records the resolver file and replaces it with one that names the
// appliance only.
func (h *HostNet) takeOver(appliance netip.Addr) error {
	p := h.recordPath()
	if p == "" {
		return errors.New("no state folder for the restore record")
	}
	if _, ok := h.readRecord(); !ok {
		var rec restoreRecord
		if fi, err := os.Lstat(h.opts.ResolvConf); err == nil {
			rec.Exists = true
			rec.Perm = fi.Mode().Perm()
			rec.Target, _ = os.Readlink(h.opts.ResolvConf)
			rec.Content, _ = os.ReadFile(h.opts.ResolvConf)
		}
		b, _ := json.Marshal(rec)
		if err := writeAtomic(p, b, 0o600); err != nil {
			return fmt.Errorf("write restore record: %w", err)
		}
	}
	if err := h.writeOurs(appliance); err != nil {
		return fmt.Errorf("take over %s: %w", h.opts.ResolvConf, err)
	}
	return nil
}

func (h *HostNet) writeOurs(appliance netip.Addr) error {
	return writeAtomic(h.opts.ResolvConf, []byte("nameserver "+appliance.String()+"\n"), 0o644)
}

// restore puts back what the record holds and deletes the record.
func (h *HostNet) restore(ctx context.Context) error {
	rec, ok := h.readRecord()
	if !ok {
		return nil
	}
	var err error
	switch {
	case rec.Resolvconf:
		err = h.resolvconfDelete(ctx)
	case !rec.Exists:
		err = os.Remove(h.opts.ResolvConf)
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	case rec.Target != "":
		tmp := h.opts.ResolvConf + ".hlab-tmp"
		_ = os.Remove(tmp)
		if err = os.Symlink(rec.Target, tmp); err == nil {
			if err = os.Rename(tmp, h.opts.ResolvConf); err != nil {
				_ = os.Remove(tmp)
			}
		}
	default:
		err = writeAtomic(h.opts.ResolvConf, rec.Content, rec.Perm)
	}
	if err != nil {
		return fmt.Errorf("restore %s: %w", h.opts.ResolvConf, err)
	}
	if err := os.Remove(h.recordPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// originalServers returns the IPv4 nameservers of conf: 127.0.0.1 as 10.0.2.2
// (the host as the user network sees it), other loopback and IPv6 left out.
func originalServers(conf []byte) []netip.Addr {
	var out []netip.Addr
	for _, a := range nameservers(conf) {
		switch {
		case a == netip.MustParseAddr("127.0.0.1"):
			out = append(out, netip.MustParseAddr("10.0.2.2"))
		case a.Is4() && !a.IsLoopback():
			out = append(out, a)
		}
	}
	return out
}

// keepOurs rewrites the resolver file whenever another program has replaced
// it, every RewriteEvery, until ctx ends.
func (h *HostNet) keepOurs(ctx context.Context, appliance netip.Addr) {
	every := h.opts.RewriteEvery
	if every <= 0 {
		every = 5 * time.Second
	}
	want := "nameserver " + appliance.String() + "\n"
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		// Down cancels ctx under the lock, so no rewrite follows the restore.
		h.mu.Lock()
		if ctx.Err() == nil {
			if b, _ := os.ReadFile(h.opts.ResolvConf); string(b) != want {
				_ = h.writeOurs(appliance)
			}
		}
		h.mu.Unlock()
	}
}
