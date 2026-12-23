# CachyOS: its own command-line installer in headless mode (E182). Sourced by install.sh (needs V, MEDIA, KEY, here).
install_cachyos() {
  local t end pw; pw=$(cat password.txt)
  rm -rf boot; mkdir -p boot
  xorriso -osirrox on -indev "$MEDIA" -extract /arch/boot/x86_64/vmlinuz-linux-cachyos boot/kernel -extract /arch/boot/x86_64/initramfs-linux-cachyos.img boot/initrd >/dev/null 2>&1
  chmod u+w boot/*
  INSTALL_KERNEL=$V/boot/kernel INSTALL_INITRD=$V/boot/initrd INSTALL_CDS="$MEDIA" \
    INSTALL_APPEND='archisobasedir=arch archisosearchuuid=2026-11-23-00-22-34-00 cow_spacesize=10G copytoram=n systemd.debug_shell=ttyS0' "$here/vm.sh" "$SYS" start install
  serwait 600 || { log "no serial shell"; return 1; }
  end=$(( $(date +%s)+300 ))
  until ser 15 'curl -fsI --max-time 5 https://mirror.cachyos.org >/dev/null' >/dev/null 2>&1; do [ "$(date +%s)" -lt "$end" ] || { log "the live system has no network"; return 1; }; sleep 5; done
  t=$(<"$here/install/cachyos-settings.json.in"); printf '%s\n' "${t//@PW@/$pw}" > settings.json
  t=$(<"$here/install/cachyos-post.sh.in"); printf '%s\n' "${t//@KEY@/$KEY}" > post.sh
  serput settings.json /root/settings.json 600
  serput post.sh /root/post.sh 755
  rm -f settings.json post.sh
  ser 20 'rm -f /root/inst.done; setsid sh -c "cachyos-installer --config /root/settings.json > /root/inst.log 2>&1; echo \$? > /root/inst.done" < /dev/null > /dev/null 2>&1 & true' >/dev/null
  log "the installer runs"
  end=$(( $(date +%s)+3000 ))
  until ser 10 'cat /root/inst.done 2>/dev/null' 2>/dev/null | grep -qxE '[0-9]+'; do
    [ "$(date +%s)" -lt "$end" ] || { log "the installer did not finish in time"; return 1; }; sleep 15
  done
  ser 10 'cat /root/inst.done' | grep -qx 0 || { ser 20 'tail -20 /root/inst.log'; log "the installer failed"; return 1; }
  finish_install
}
