#!/usr/bin/env bash
# desktop.sh <system> [--rebuild]: the cached installed base of one desktop system and a fresh run VM on it.
# Folders: $HLAB_TM_DESKTOP_VMS/<system> (base, default $HOME/vm/linux-desktop) and $HLAB_TM_DESKTOP_VMS/run/<system>.
# Builds the base when it is missing or with --rebuild (install.sh, 120G disk, 10G RAM, 4 CPUs, first-login screens
# off, shutdown), then replaces the run VM (overlay disk, copy of vars.fd, key, vm.env). Last line: "base: <folder>".
# Run it with HLAB_TM_LINUX_PORT_OFFSET=10 and HLAB_TM_QEMU_PREFIX=hlab-desktop. Exit: 0 | 1 failed | 2 refused.
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/systems.sh"
sys_setup "${1:-}" || { echo "usage: desktop.sh <system> [--rebuild] (one of: $TM_SYSTEMS)" >&2; exit 2; }
rebuild=0; [ "${2:-}" = --rebuild ] && rebuild=1
D=${HLAB_TM_DESKTOP_VMS:-$HOME/vm/linux-desktop}
B=$D/$SYS; RUN=$D/run/$SYS
export HLAB_TM_LINUX_VMS=$D
. "$here/lib.sh"
t0=$(date +%s)
vmenv() { printf 'CPU=host\nSMP=4\nMEM=10G\n' > "$1/vm.env"; }
# stopq <folder>: ends a QEMU left over from an earlier run of that folder
stopq() {
  local p
  [ -f "$1/qemu.pid" ] && p=$(cat "$1/qemu.pid") && kill -0 "$p" 2>/dev/null || return 0
  HLAB_TM_LINUX_VMS=$(dirname "$1") "$here/vm.sh" "$SYS" qmp '{"execute":"quit"}' >/dev/null || true
  sleep 3
}
done_base() { [ -f "$B/disk.qcow2" ] && [ "$(tail -n 1 "$B/stages.log" 2>/dev/null)" = "base: $B" ]; }

if [ $rebuild = 1 ] || ! done_base; then
  stopq "$B"
  rm -rf "$B"; mkdir -p "$B"
  exec 3>&1 4>&2
  { set -e   # (not inherited by a group on the left of ||)
    vmenv "$B"
    export DISK=120G
    log "installing $SYS"
    "$here/install.sh" "$SYS" || exit 1
    vmenv "$B"   # Mint's installer writes its own
    log "preparing $SYS"
    G 'bash -s' "$SYS" < "$here/desktop-prepare.sh" || { log "preparing failed"; exit 1; }
    G 'sync' || exit 1
    HLAB_TM_LINUX_VMS=$D "$here/vm.sh" "$SYS" stop || exit 1
    log "base ready"
    echo "base: $B"
  } 2>&1 | tee "$B/stages.log" >&3 || { echo "base of $SYS failed; see $B/stages.log" >&2; exit 1; }
  done_base || { echo "base of $SYS failed; see $B/stages.log" >&2; exit 1; }
fi

stopq "$RUN"
rm -rf "$RUN"; mkdir -p "$RUN"
qemu-img create -q -f qcow2 -b "$B/disk.qcow2" -F qcow2 "$RUN/disk.qcow2"
cp "$B/vars.fd" "$RUN/vars.fd"
cp "$B/id_ed25519" "$B/id_ed25519.pub" "$B/vm.env" "$RUN/"
echo "base: $B"
