# Debian 13: netboot installer with a preseed appended to its initrd, UEFI (E158, E183). Sourced by install.sh
# (needs V, MEDIA = the folder with linux and initrd.gz, HASH, KEY, here).
install_debian() {
  local t; t=$(<"$here/install/debian-preseed.cfg.in"); t=${t//@HASH@/$HASH}; t=${t//@KEY@/$KEY}
  rm -rf pre boot; mkdir -p pre boot
  printf '%s\n' "$t" > pre/preseed.cfg
  cp "$MEDIA/linux" boot/kernel
  cp "$MEDIA/initrd.gz" boot/initrd
  (cd pre && echo preseed.cfg | cpio -H newc -o --quiet | gzip) >> boot/initrd
  INSTALL_KERNEL=$V/boot/kernel INSTALL_INITRD=$V/boot/initrd \
    INSTALL_APPEND='auto=true priority=critical locale=en_US.UTF-8 keymap=us hostname=debian domain= console=ttyS0,115200n8 DEBIAN_FRONTEND=text systemd.debug_shell=ttyS0' \
    "$here/vm.sh" "$SYS" start install
}
# The user network's DNS server 10.0.2.3 is also the one of the appliance's own user network, so with the
# host's resolver file taken over the appliance would ask itself: the guest names a public server instead.
post_boot() {
  G 'c=$(nmcli -t -f NAME connection show --active | head -1) && sudo nmcli connection modify "$c" ipv4.ignore-auto-dns yes ipv4.dns 1.1.1.1 && sudo nmcli device reapply "$(nmcli -t -f DEVICE connection show --active | head -1)" && sudo nmcli general reload dns-rc'
}
