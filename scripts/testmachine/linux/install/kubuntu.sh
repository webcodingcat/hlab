# Kubuntu 26.04: its own Calamares, configured over the serial shell and operated with one double-click and a
# few key presses through QMP (E179). Sourced by install.sh (needs V, MEDIA, KEY, here).
install_kubuntu() {
  local pw w end c; pw=$(cat password.txt)
  rm -rf boot; mkdir -p boot
  xorriso -osirrox on -indev "$MEDIA" -extract /casper/vmlinuz boot/kernel -extract /casper/initrd boot/initrd >/dev/null 2>&1
  chmod u+w boot/*
  INSTALL_KERNEL=$V/boot/kernel INSTALL_INITRD=$V/boot/initrd INSTALL_CDS="$MEDIA" \
    INSTALL_APPEND='systemd.debug_shell=ttyS0 --- quiet splash' "$here/vm.sh" "$SYS" start install
  serwait 600 || { log "no serial shell"; return 1; }
  # Calamares reads its configuration at start
  ser 30 "sed -i 's/^doAutologin: false/doAutologin: true/' /etc/calamares/modules/users.conf
    printf '%s\n' 'presets:' '  fullName: {value: tester, editable: false}' '  loginName: {value: tester, editable: false}' 'hostname: {location: EtcFile, writeHostsFile: true, template: kubuntu-vm}' >> /etc/calamares/modules/users.conf
    printf '%s\n' 'initialPartitioningChoice: erase' >> /etc/calamares/modules/partition.conf" >/dev/null
  # the live session first asks "Try or Install": try it
  end=$(( $(date +%s)+600 ))
  until ser 10 'pgrep -f kubuntu-installer-prompt' >/dev/null 2>&1; do [ "$(date +%s)" -lt "$end" ] || { log "no installer prompt"; return 1; }; sleep 5; done
  end=$(( $(date +%s)+300 ))
  while ser 10 'pgrep -f kubuntu-installer-prompt' >/dev/null 2>&1; do
    [ "$(date +%s)" -lt "$end" ] || { log "the installer prompt stays"; return 1; }
    ser 10 'pkill -f "[k]ubuntu-installer-prompt"' >/dev/null 2>&1 || true; sleep 10
  done
  # the desktop is up when the Welcome Center runs; close it
  end=$(( $(date +%s)+600 ))
  until ser 10 'pkill -f "[p]lasma-welcome"' >/dev/null 2>&1; do [ "$(date +%s)" -lt "$end" ] || { log "no Welcome Center"; return 1; }; sleep 5; done
  # the installer icon on the desktop
  end=$(( $(date +%s)+300 ))
  until ser 10 'pgrep -f bin/calamares' >/dev/null 2>&1; do
    [ "$(date +%s)" -lt "$end" ] || { log "Calamares did not start"; return 1; }
    "$here/vm.sh" "$SYS" click 174 50 double; sleep 30
  done
  sleep 20
  for c in 1 2 3 4 5; do "$here/vm.sh" "$SYS" key alt-n; sleep 3; done   # Welcome, Location, Keyboard, Customize, Partitions
  "$here/vm.sh" "$SYS" click 295 256; sleep 1
  "$here/vm.sh" "$SYS" key $(sed 's/./& /g' <<<"$pw"); "$here/vm.sh" "$SYS" key tab; "$here/vm.sh" "$SYS" key $(sed 's/./& /g' <<<"$pw")
  "$here/vm.sh" "$SYS" key alt-n; sleep 5
  "$here/vm.sh" "$SYS" key alt-i; sleep 3
  "$here/vm.sh" "$SYS" key ret
  log "Calamares is installing"
  end=$(( $(date +%s)+3000 ))
  until ser 10 'grep -q "completion: succeeded" /root/.cache/calamares/session.log' >/dev/null 2>&1; do
    [ "$(date +%s)" -lt "$end" ] || { log "Calamares did not finish in time"; return 1; }; sleep 15
  done
  ser 60 'mkdir -p /mnt && mount /dev/vda2 /mnt && for d in dev proc sys run; do mount --rbind /$d /mnt/$d; done' >/dev/null
  ser 900 'chroot /mnt apt-get install -y openssh-server' >/dev/null
  ssh_access 'chroot /mnt' /home/tester tester
  finish_install
}
# the installed system opens the Welcome Center at its first login
post_boot() { G 'pkill -f "[p]lasma-welcome" || true'; }
