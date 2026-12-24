# Linux Mint 27: its own live-installer engine run from a script (E180). Sourced by install.sh (needs V, MEDIA, KEY, here).
install_mint() {
  local uuid end
  rm -rf boot; mkdir -p boot
  xorriso -osirrox on -indev "$MEDIA" -extract /casper/vmlinuz boot/kernel -extract /casper/initrd.lz boot/initrd -extract /boot/grub/grub.cfg boot/grub.cfg >/dev/null 2>&1
  chmod u+w boot/*
  uuid=$(grep -o 'uuid=[0-9a-f-]*' boot/grub.cfg | head -1)
  # the live overlay is half the RAM and fills with less than 12 GB
  printf 'CPU=host\nSMP=8\nMEM=12G\n' > vm.env
  INSTALL_KERNEL=$V/boot/kernel INSTALL_INITRD=$V/boot/initrd INSTALL_CDS="$MEDIA" \
    INSTALL_APPEND="boot=casper $uuid username=mint hostname=mint quiet splash systemd.debug_shell=ttyS0 --" "$here/vm.sh" "$SYS" start install
  serwait 600 || { log "no serial shell"; return 1; }
  serput "$here/install/mint-engine.py" /root/engine.py
  serput password.txt /root/pw 600
  ser 20 'rm -f /root/engine.done; DEBIAN_FRONTEND=noninteractive setsid sh -c "python3 -O /root/engine.py /root/pw > /root/engine.log 2>&1; echo \$? > /root/engine.done" < /dev/null > /dev/null 2>&1 & true' >/dev/null
  log "the installer engine runs"
  end=$(( $(date +%s)+3000 ))
  until ser 10 'cat /root/engine.done 2>/dev/null' 2>/dev/null | grep -qxE '[0-9]+'; do
    [ "$(date +%s)" -lt "$end" ] || { log "the installer engine did not finish in time"; return 1; }; sleep 15
  done
  ser 10 'cat /root/engine.done' | grep -qx 0 || { ser 20 'tail -20 /root/engine.log'; log "the installer engine failed"; return 1; }
  ser 60 'mkdir -p /mnt && { mountpoint -q /mnt || mount /dev/vda2 /mnt; } && for d in dev proc sys run; do mount --rbind /$d /mnt/$d; done' >/dev/null
  ser 900 'chroot /mnt apt-get install -y openssh-server' >/dev/null
  ssh_access 'chroot /mnt' /home/tester tester
  finish_install
  printf 'CPU=host\nSMP=8\nMEM=24G\n' > vm.env
}
