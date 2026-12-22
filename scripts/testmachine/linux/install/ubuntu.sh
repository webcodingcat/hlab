# Ubuntu: autoinstall from a NoCloud seed (E181). Sourced by install.sh (needs V, MEDIA, HASH, KEY, here).
install_ubuntu() {
  local t; t=$(<"$here/install/ubuntu-user-data.in"); t=${t//@HASH@/$HASH}; t=${t//@KEY@/$KEY}
  rm -rf seed boot; mkdir -p seed boot
  printf '%s\n' "$t" > seed/user-data
  printf 'instance-id: %s\nlocal-hostname: ubuntu-vm\n' "$SYS" > seed/meta-data
  xorriso -as mkisofs -quiet -o seed.iso -V CIDATA -J -R seed
  xorriso -osirrox on -indev "$MEDIA" -extract /casper/vmlinuz boot/kernel -extract /casper/initrd boot/initrd >/dev/null 2>&1
  chmod u+w boot/*
  INSTALL_KERNEL=$V/boot/kernel INSTALL_INITRD=$V/boot/initrd INSTALL_CDS="$MEDIA $V/seed.iso" \
    INSTALL_APPEND='autoinstall systemd.debug_shell=ttyS0 --- quiet splash' "$here/vm.sh" "$SYS" start install
}
