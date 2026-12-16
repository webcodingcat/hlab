//go:build linux

package linux

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os/exec"
)

// execRunner runs the command on the host.
type execRunner struct{}

func (execRunner) Run(ctx context.Context, stdin []byte, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %v: %w: %s", name, args, err, bytes.TrimSpace(out))
	}
	return nil
}

func (h *HostNet) runner() Runner {
	if h.opts.Resolvconf != nil {
		return h.opts.Resolvconf
	}
	return execRunner{}
}

// resolvconfAdd gives openresolv the appliance as the only name server (-x:
// exclusive) and records it, so a crash is cleaned up by the next start.
func (h *HostNet) resolvconfAdd(ctx context.Context, appliance netip.Addr) error {
	p := h.recordPath()
	if p == "" {
		return fmt.Errorf("no state folder for the restore record")
	}
	if _, ok := h.readRecord(); !ok {
		// The content is kept for DNSServers; restore does not write it back.
		content, _ := h.readResolvConf()
		b, _ := json.Marshal(restoreRecord{Resolvconf: true, Content: content})
		if err := writeAtomic(p, b, 0o600); err != nil {
			return fmt.Errorf("write restore record: %w", err)
		}
	}
	in := []byte("nameserver " + appliance.String() + "\n")
	if err := h.runner().Run(ctx, in, "resolvconf", "-x", "-a", h.hostLink()); err != nil {
		return fmt.Errorf("resolvconf add: %w", err)
	}
	return nil
}

// resolvconfDelete removes hlab's entry; -f makes a missing one no error.
func (h *HostNet) resolvconfDelete(ctx context.Context) error {
	return h.runner().Run(ctx, nil, "resolvconf", "-f", "-d", h.hostLink())
}
