#!/usr/bin/env bash
# Builds the VM folder: answer-file ISO, OVMF variables with Microsoft keys and Secure Boot on,
# the empty sparse disk. Needs: xorriso, virt-firmware, qemu-img.
# Usage: make-media.sh <vm folder>   (expects id_ed25519.pub and password.txt there)
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
vm=${1:?vm folder}
cd "$vm"
chattr +C . 2>/dev/null || true          # no copy-on-write for the disk on btrfs
rm -rf media && mkdir -p media/hlabsetup
pw=$(cat password.txt)
sed "s/@PASSWORD@/$pw/g" "$here/autounattend.xml.in" > media/autounattend.xml
cp "$here"/guest/*.ps1 media/hlabsetup/
cp id_ed25519.pub media/hlabsetup/authorized_keys
xorriso -as mkisofs -quiet -J -R -V HLABSETUP -o unattend.iso media
rm -rf media
virt-fw-vars --input /usr/share/edk2/x64/OVMF_VARS.4m.fd --output vars.fd \
  --enroll-microsoft --microsoft-kek all --microsoft-db all --secure-boot
# 1 TiB sparse: hlab asks for 40 GB free beyond its reserve per server
[ -f disk.qcow2 ] || qemu-img create -f qcow2 disk.qcow2 1T
mkdir -p tpm
