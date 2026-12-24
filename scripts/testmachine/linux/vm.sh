#!/usr/bin/env bash
# One Linux VM of the test machine (QEMU name prefix $HLAB_TM_QEMU_PREFIX, default hlab-linux; disk size $DISK, default 1T). VM folder: $HLAB_TM_LINUX_VMS/<system> (default $HOME/vm/linux/<system>).
#   vm.sh <system> start [install|seed]   QEMU headless and daemonized (SSH 127.0.0.1:<port>, QMP and serial sockets
#                                         in the folder); "install" boots $INSTALL_KERNEL with $INSTALL_INITRD and
#                                         $INSTALL_APPEND, with the files of $INSTALL_CDS attached as CDs;
#                                         "seed" attaches the cache tar $HLAB_TM_SEED_TAR (default <folder>/seed.tar)
#   vm.sh <system> stop                   powers the guest off over SSH, quits QEMU after a deadline
#   vm.sh <system> qmp <json>             one QMP command, prints the reply
#   vm.sh <system> key <qcode...>         key presses; "shift-a" presses the keys together
#   vm.sh <system> click <x> <y> [double] left click at a pixel of the 1280x800 screen
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/systems.sh"
usage() { echo "usage: vm.sh <system> start [install|seed] | stop | qmp <json> | key <qcode...> | click <x> <y> [double]; systems: $TM_SYSTEMS" >&2; exit 2; }
[ $# -ge 2 ] || usage
sys_setup "$1" || usage
shift
. "$here/lib.sh"
mkdir -p "$V"; cd "$V"

running() { [ -f qemu.pid ] && kill -0 "$(cat qemu.pid)" 2>/dev/null; }
# qmp_send <json...>: the commands on one connection, replies on stdout
qmp_send() { { echo '{"execute":"qmp_capabilities"}'; for c in "$@"; do echo "$c"; done; } | socat -t 1 - UNIX-CONNECT:"$V/qmp.sock"; }

start() {
  local mode=${1:-run} k v cd i=0
  if (exec 3<>/dev/tcp/127.0.0.1/"$PORT") 2>/dev/null; then echo "port $PORT is in use" >&2; exit 2; fi
  # settings of this VM (written once): SPEC.md "Machine prerequisites"
  [ -f vm.env ] || printf 'CPU=host\nSMP=8\nMEM=24G\n' > vm.env
  while IFS== read -r k v; do [ -n "$k" ] && export "$k=$v"; done < <(grep -E '^[A-Z]+=' vm.env)
  [ -f vars.fd ] || cp /usr/share/edk2/x64/OVMF_VARS.4m.fd vars.fd
  [ -f disk.qcow2 ] || qemu-img create -q -f qcow2 disk.qcow2 "${DISK:-1T}"
  local extra=()
  if [ "$mode" = install ]; then
    extra+=(-kernel "${INSTALL_KERNEL:?INSTALL_KERNEL}" -initrd "${INSTALL_INITRD:?INSTALL_INITRD}" -append "${INSTALL_APPEND:?INSTALL_APPEND}" -no-reboot)
    for cd in ${INSTALL_CDS:-}; do
      extra+=(-drive "if=none,id=cd$i,media=cdrom,readonly=on,file=$cd" -device "ide-cd,drive=cd$i,bus=ide.$i"); i=$((i+1))
    done
  elif [ "$mode" = seed ]; then
    extra+=(-drive "if=none,id=seed,file=${HLAB_TM_SEED_TAR:-$V/seed.tar},format=raw,readonly=on,cache=none,aio=native"
            -device virtio-blk-pci,drive=seed,serial=hlabseed)
  fi
  qemu-system-x86_64 -name "${HLAB_TM_QEMU_PREFIX:-hlab-linux}-$SYS" -machine q35,accel=kvm -cpu "$CPU" -smp "$SMP" -m "$MEM" \
    -drive if=pflash,format=raw,readonly=on,file=/usr/share/edk2/x64/OVMF_CODE.4m.fd \
    -drive if=pflash,format=raw,file="$V/vars.fd" \
    -drive if=none,id=hd,file="$V/disk.qcow2",format=qcow2,cache=none,aio=native,discard=unmap \
    -device virtio-blk-pci,drive=hd \
    "${extra[@]}" \
    -netdev user,id=n0,hostfwd=tcp:127.0.0.1:"$PORT"-:22 -device virtio-net-pci,netdev=n0 \
    -device VGA -device qemu-xhci -device usb-tablet -device usb-kbd \
    -display none \
    -chardev socket,id=s0,path="$V/serial.sock",server=on,wait=off,logfile="$V/serial.log" -serial chardev:s0 \
    -qmp unix:"$V/qmp.sock",server,nowait \
    -daemonize -pidfile "$V/qemu.pid"
}

stop() {
  running || { echo "not running"; return 0; }
  local pid end; pid=$(cat qemu.pid); end=$(( $(date +%s)+300 ))
  G 'sudo -n systemctl poweroff' >/dev/null 2>&1 || true
  while kill -0 "$pid" 2>/dev/null; do
    [ "$(date +%s)" -lt "$end" ] || { qmp_send '{"execute":"quit"}' >/dev/null || true; sleep 3; break; }
    sleep 3
  done
  kill -0 "$pid" 2>/dev/null && { echo "QEMU $pid did not end" >&2; return 1; }
  return 0
}

key() {
  local a k keys
  for a in "$@"; do
    keys=; for k in ${a//-/ }; do keys+="${keys:+,}{\"type\":\"qcode\",\"data\":\"$k\"}"; done
    qmp_send "{\"execute\":\"send-key\",\"arguments\":{\"keys\":[$keys]}}" >/dev/null
  done
}

click() {
  local ax=$(( $1*32767/1280 )) ay=$(( $2*32767/800 )) n=1 i
  [ "${3:-}" = double ] && n=2
  # one connection per click: a double click sent in one batch is not taken as one
  qmp_send "{\"execute\":\"input-send-event\",\"arguments\":{\"events\":[{\"type\":\"abs\",\"data\":{\"axis\":\"x\",\"value\":$ax}},{\"type\":\"abs\",\"data\":{\"axis\":\"y\",\"value\":$ay}}]}}" >/dev/null
  sleep 0.5   # the pointer arrives before the button
  for i in $(seq "$n"); do
    qmp_send '{"execute":"input-send-event","arguments":{"events":[{"type":"btn","data":{"down":true,"button":"left"}}]}}' \
      '{"execute":"input-send-event","arguments":{"events":[{"type":"btn","data":{"down":false,"button":"left"}}]}}' >/dev/null
    [ "$i" = "$n" ] || sleep 0.2
  done
}

case ${1:-} in
  start) start "${2:-run}" ;;
  stop) stop ;;
  qmp) qmp_send "${2:?json}" ;;
  key) shift; key "$@" ;;
  click) click "${2:?x}" "${3:?y}" "${4:-}" ;;
  *) usage ;;
esac
