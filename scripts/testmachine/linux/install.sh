#!/usr/bin/env bash
# install.sh <system>: installs the desktop system into its VM folder (media, unattended install, first boot to
# the autologin session) and leaves the VM running; no development tools. SSH with the folder's key and sudo
# without a password work for `tester`. Exit: 0 | 1 failed | 2 refused. Env: HLAB_TM_LINUX_VMS, HLAB_TM_MEDIA.
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/systems.sh"
sys_setup "${1:-}" || { echo "usage: install.sh <system> (one of: $TM_SYSTEMS)" >&2; exit 2; }
[ -f "$here/install/$FAMILY.sh" ] || { echo "refused: no install method for $SYS yet" >&2; exit 2; }
. "$here/lib.sh"
mkdir -p "$V"; cd "$V"
[ ! -e disk.qcow2 ] || { echo "refused: $V already has a disk" >&2; exit 2; }
[ -f id_ed25519 ] || ssh-keygen -q -t ed25519 -N '' -C "hlab-$SYS" -f id_ed25519
[ -f password.txt ] || ( umask 077; openssl rand -hex 10 > password.txt )
KEY=$(cat id_ed25519.pub); HASH=$(openssl passwd -6 "$(cat password.txt)")
t0=$(date +%s)
MEDIA=$("$here/media.sh" "$SYS")
. "$here/install/$FAMILY.sh"
trap 'rc=$?; log "install of $SYS failed (line $LINENO, code $rc)"; exit 1' ERR
# a failed install leaves no QEMU running (its port would refuse the next runs)
trap 'rc=$?; [ $rc = 0 ] || { log "stopping the VM after the failure"; quit_qemu; }; exit $rc' EXIT
log "installing $SYS from $MEDIA"
"install_$FAMILY"
# the installer powers the VM off; QEMU ends with it
end=$(( $(date +%s)+5400 ))
while [ -f qemu.pid ] && kill -0 "$(cat qemu.pid)" 2>/dev/null; do
  [ "$(date +%s)" -lt "$end" ] || { "$here/vm.sh" "$SYS" qmp '{"execute":"quit"}' >/dev/null || true; log "installer did not finish in time"; exit 1; }
  sleep 10
done
log "installed; first boot"
"$here/vm.sh" "$SYS" start
up 900 || { log "no SSH after the first boot"; exit 1; }
session "$SYS" 600 || { log "no desktop session"; exit 1; }
G 'sudo -n true' || { log "sudo needs a password"; exit 1; }
[ "$(type -t post_boot)" != function ] || post_boot
log "$SYS is installed and in its autologin session"
