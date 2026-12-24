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

// trustStore is the CA store of a distribution family: the folder for the
// anchor file and the commands that apply an added or removed anchor.
type trustStore struct {
	Dir    string
	Add    []string
	Remove []string
}

// trustStoreFor chooses the store by the tool present: update-ca-trust first.
func trustStoreFor(lookPath func(string) (string, error)) (trustStore, error) {
	if p, err := lookPath("update-ca-trust"); err == nil {
		return trustStore{
			Dir:    "/etc/ca-certificates/trust-source/anchors",
			Add:    []string{p},
			Remove: []string{p},
		}, nil
	}
	if p, err := lookPath("update-ca-certificates"); err == nil {
		return trustStore{
			Dir:    "/usr/local/share/ca-certificates",
			Add:    []string{p},
			Remove: []string{p, "--fresh"},
		}, nil
	}
	return trustStore{}, errors.New("no trust store tool found: neither update-ca-trust nor update-ca-certificates is installed")
}

// TrustCA adds (on) or removes the CA as an anchor of the system store.
func (h *HostNet) TrustCA(ctx context.Context, pem []byte, on bool) error {
	store, err := trustStoreFor(exec.LookPath)
	if err != nil {
		return err
	}
	file := filepath.Join(store.Dir, h.opts.Tag+"-ca.crt")
	cmd := store.Add
	if on {
		if err := os.WriteFile(file, pem, 0o644); err != nil {
			return fmt.Errorf("write trust anchor: %w", err)
		}
	} else {
		cmd = store.Remove
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove trust anchor: %w", err)
		}
	}
	if out, err := exec.CommandContext(ctx, cmd[0], cmd[1:]...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(cmd[0]), err, out)
	}
	return nil
}
