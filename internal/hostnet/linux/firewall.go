//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
)

// chains names the input and forward chains of the profile tag.
func chains(tag string) (input, forward string) {
	return tag + "-input", tag + "-forward"
}

// iptablesRun runs iptables with -w and returns its exit code.
func (h *HostNet) iptablesRun(ctx context.Context, args ...string) (int, error) {
	_, err := h.o.Run(ctx, "iptables", append([]string{"-w"}, args...)...)
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), err
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

func (h *HostNet) hasIptables() bool {
	_, err := h.o.LookPath("iptables")
	return err == nil
}

// rule runs one iptables command that must succeed.
func (h *HostNet) rule(ctx context.Context, args ...string) error {
	if _, err := h.iptablesRun(ctx, args...); err != nil {
		return fmt.Errorf("iptables %v: %w", args, err)
	}
	return nil
}

// jump reports whether INPUT or FORWARD already jumps to chain; exit 1 of
// -C is "absent".
func (h *HostNet) jump(ctx context.Context, parent, chain string) (bool, error) {
	code, err := h.iptablesRun(ctx, "-C", parent, "-j", chain)
	switch {
	case err == nil:
		return true, nil
	case code == 1:
		return false, nil
	}
	return false, fmt.Errorf("iptables -C %s -j %s: %w", parent, chain, err)
}

// addChain makes chain hold exactly rules (each a list of arguments) and
// enters it at position 1 of parent.
func (h *HostNet) addChain(ctx context.Context, parent, chain string, rules [][]string) error {
	if code, err := h.iptablesRun(ctx, "-S", chain); err != nil {
		if code != 1 {
			return fmt.Errorf("iptables -S %s: %w", chain, err)
		}
		if err := h.rule(ctx, "-N", chain); err != nil {
			return err
		}
	}
	if err := h.rule(ctx, "-F", chain); err != nil {
		return err
	}
	for _, r := range rules {
		if err := h.rule(ctx, append([]string{"-A", chain}, r...)...); err != nil {
			return err
		}
	}
	has, err := h.jump(ctx, parent, chain)
	if err != nil || has {
		return err
	}
	return h.rule(ctx, "-I", parent, "1", "-j", chain)
}

// removeChain removes every jump to chain, then flushes and deletes it; a
// missing chain is not an error.
func (h *HostNet) removeChain(ctx context.Context, parent, chain string) error {
	for {
		has, err := h.jump(ctx, parent, chain)
		if err != nil {
			if code, _ := h.iptablesRun(ctx, "-S", chain); code == 1 {
				return nil // no chain, no jump
			}
			return err
		}
		if !has {
			break
		}
		if err := h.rule(ctx, "-D", parent, "-j", chain); err != nil {
			return err
		}
	}
	if code, err := h.iptablesRun(ctx, "-S", chain); err != nil {
		if code == 1 {
			return nil
		}
		return fmt.Errorf("iptables -S %s: %w", chain, err)
	}
	if err := h.rule(ctx, "-F", chain); err != nil {
		return err
	}
	return h.rule(ctx, "-X", chain)
}

// addFirewall adds the entries of the host link; without iptables nothing.
func (h *HostNet) addFirewall(ctx context.Context, tag string, host netip.Addr) error {
	if !h.hasIptables() {
		return nil
	}
	chainInput, chainForward := chains(tag)
	if err := h.addChain(ctx, "INPUT", chainInput, [][]string{
		{"-i", tag + "0", "-d", host.String(), "-j", "ACCEPT"},
	}); err != nil {
		return err
	}
	return h.addChain(ctx, "FORWARD", chainForward, [][]string{
		{"-i", tag, "-o", tag, "-j", "ACCEPT"},
	})
}

func (h *HostNet) removeFirewall(ctx context.Context, tag string) error {
	if tag == "" || !h.hasIptables() {
		return nil
	}
	chainInput, chainForward := chains(tag)
	return errors.Join(
		h.removeChain(ctx, "INPUT", chainInput),
		h.removeChain(ctx, "FORWARD", chainForward),
	)
}
