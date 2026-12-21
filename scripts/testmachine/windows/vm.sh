#!/usr/bin/env bash
# The test machine's Windows VM. VM folder: $HLAB_TM_WINDOWS_VM, default $HOME/vm/windows11.
#   vm.sh start [install]   starts QEMU headless (daemonized; VNC 127.0.0.1:5901, SSH 127.0.0.1:2222);
#                           "install" attaches the ISO ($HLAB_WINDOWS_ISO) and the answer-file ISO
#   vm.sh stop              shuts the guest down over SSH and waits until QEMU has ended
#   vm.sh sendkey <key>     sends one key to the guest (HMP sendkey)
set -Eeuo pipefail
V=${HLAB_TM_WINDOWS_VM:-$HOME/vm/windows11}
here=$(cd "$(dirname "$0")" && pwd)
. "$here/../lib.sh"
cd "$V"

mon() { echo "$*" | socat - UNIX-CONNECT:"$V/monitor.sock" >/dev/null; }
running() { [ -f qemu.pid ] && kill -0 "$(cat qemu.pid)" 2>/dev/null; }

start() {
  local mode=${1:-run} k v
  if (exec 3<>/dev/tcp/127.0.0.1/2222) 2>/dev/null; then echo "port 2222 is in use" >&2; exit 2; fi
  # settings of this VM (written once); the CPU line is SPEC.md "Machine prerequisites"
  [ -f vm.env ] || cat > vm.env <<'EOT'
CPU=host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_time,hv_vpindex,hv_synic,hv_stimer,hv_tlbflush,hv_ipi,hv_frequencies,hv_runtime,hv_evmcs,hv_emsr_bitmap,hv_tlbflush_direct,hv_tlbflush_ext,hv_stimer_direct,hv_xmm_input,hv_apicv,hv_reenlightenment,-vmx-mbec
PIN=0-11
TOPO=12,sockets=1,cores=6,threads=2
MEM=48G
TPMDEV=tpm-crb
EOT
  while IFS== read -r k v; do [ -n "$k" ] && export "$k=$v"; done < <(grep -E '^[A-Z]+=' vm.env)
  swtpm socket --tpm2 --tpmstate dir="$V/tpm" --ctrl type=unixio,path="$V/tpm/sock" \
    --terminate --daemon --log file="$V/tpm/swtpm.log"
  for _ in $(seq 50); do [ -S "$V/tpm/sock" ] && break; sleep 0.1; done
  local media=()
  if [ "$mode" = install ]; then
    media=(-drive if=none,id=win,media=cdrom,readonly=on,file="${HLAB_WINDOWS_ISO:?HLAB_WINDOWS_ISO}"
           -device ide-cd,drive=win,bus=ide.0,bootindex=1
           -drive if=none,id=ans,media=cdrom,readonly=on,file="$V/unattend.iso"
           -device ide-cd,drive=ans,bus=ide.1)
  fi
  taskset -c "$PIN" qemu-system-x86_64 -name hlab-windows \
    -machine q35,smm=on,accel=kvm -global driver=cfi.pflash01,property=secure,value=on \
    -cpu "$CPU" -smp "$TOPO" -m "$MEM" \
    -drive if=pflash,format=raw,readonly=on,file=/usr/share/edk2/x64/OVMF_CODE.secboot.4m.fd \
    -drive if=pflash,format=raw,file="$V/vars.fd" \
    -chardev socket,id=chrtpm,path="$V/tpm/sock" -tpmdev emulator,id=tpm0,chardev=chrtpm \
    -device "$TPMDEV",tpmdev=tpm0 \
    -drive if=none,id=disk,file="$V/disk.qcow2",format=qcow2,cache=none,aio=native,discard=unmap \
    -device nvme,drive=disk,serial=hlabwin11,bootindex=0 \
    "${media[@]}" \
    -netdev user,id=n0,hostfwd=tcp:127.0.0.1:2222-:22 -device e1000e,netdev=n0 \
    -device qemu-xhci -device usb-tablet \
    -vga std -display none -vnc 127.0.0.1:1 \
    -monitor unix:"$V/monitor.sock",server,nowait \
    -rtc base=localtime \
    -daemonize -pidfile "$V/qemu.pid"
}

stop() {
  running || { echo "not running"; return 0; }
  local pid end; pid=$(cat qemu.pid); end=$(( $(date +%s)+300 ))
  G 'shutdown /s /t 0' >/dev/null 2>&1 || true
  while kill -0 "$pid" 2>/dev/null; do
    [ "$(date +%s)" -lt "$end" ] || { mon quit; sleep 3; break; }
    sleep 3
  done
  kill -0 "$pid" 2>/dev/null && { echo "QEMU $pid did not end" >&2; return 1; }
  return 0
}

case ${1:-} in
  start) start "${2:-run}" ;;
  stop) stop ;;
  sendkey) mon sendkey "${2:?key}" ;;
  *) echo "usage: vm.sh start [install] | stop | sendkey <key>" >&2; exit 2 ;;
esac
