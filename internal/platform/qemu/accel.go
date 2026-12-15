//go:build linux

package qemu

import "github.com/webcodingcat/hlab/internal/platform"

var _ platform.Accelerator = (*Platform)(nil)

// ChooseAccel returns the accelerator and CPU model of a start: KVM with the
// host CPU only when /dev/kvm is usable and the setting allows it, TCG with
// the max CPU otherwise.
func ChooseAccel(kvmUsable, setting bool) (accel, cpu string) {
	if kvmUsable && setting {
		return "kvm", "host"
	}
	return "tcg", "max"
}

// UseKVM sets whether VMs may use KVM at their next start (default true).
func (p *Platform) UseKVM(on bool) { p.noKVM.Store(!on) }

// accel is the accelerator and CPU model for a start now.
func (p *Platform) accel() (string, string) { return ChooseAccel(KVMUsable(), !p.noKVM.Load()) }
