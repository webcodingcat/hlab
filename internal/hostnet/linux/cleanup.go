//go:build linux

package linux

import (
	"context"
	"errors"
)

// cleanup runs the steps of Down and Cleanup; revert may be nil.
func cleanup(ctx context.Context, h *HostNet, tag string, revert func() error) error {
	var errs []error
	if revert != nil {
		errs = append(errs, revert())
	}
	errs = append(errs, h.removeFirewall(ctx, tag))
	if tag != "" {
		errs = append(errs, deleteVeth(tag))
	}
	return errors.Join(errs...)
}

// Cleanup removes the firewall entries and the veth of tag left by a
// crash. Tap devices and the bridge belong to qemu.Cleanup.
func Cleanup(tag string) error {
	return cleanup(context.Background(), New(Options{}), tag, nil)
}
