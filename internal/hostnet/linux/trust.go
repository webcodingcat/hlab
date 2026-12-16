//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const anchorDir = "/etc/ca-certificates/trust-source/anchors"

// TrustCA adds (on) or removes the CA as an anchor of the system store.
func (h *HostNet) TrustCA(ctx context.Context, pem []byte, on bool) error {
	file := filepath.Join(anchorDir, h.opts.Tag+"-ca.crt")
	if on {
		if err := os.WriteFile(file, pem, 0o644); err != nil {
			return fmt.Errorf("write trust anchor: %w", err)
		}
	} else if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove trust anchor: %w", err)
	}
	if out, err := exec.CommandContext(ctx, "update-ca-trust").CombinedOutput(); err != nil {
		return fmt.Errorf("update-ca-trust: %w: %s", err, out)
	}
	return nil
}
