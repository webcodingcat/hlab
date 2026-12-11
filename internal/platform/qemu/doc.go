//go:build linux

// Package qemu runs virtual machines on Linux with QEMU and KVM. This part
// holds the QMP client, the UEFI firmware lookup and the QEMU version check.
package qemu
