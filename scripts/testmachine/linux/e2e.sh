#!/usr/bin/env bash
# Runs `task e2e:suite -- -json -timeout 240m <flags>` for HEAD of this checkout (pushed or not) in the Linux
# development VMs, two at a time, and writes one report per system and a combined one. The flags are this
# script's arguments.   (task tm:linux:e2e -- <flags>)
# Env: HLAB_TM_LINUX_SYSTEMS (space separated, default all five), HLAB_TM_LINUX_VMS (default $HOME/vm/linux),
#      HLAB_TM_REPORTS (default $HOME/vm/reports).
# Output: "<time> start <system>" and "<time> end <system> <passed|failed|aborted>" per system, then
#         "report: <reports>/linux-<sha>.txt". Per system <reports>/<system>-<sha>.log, .txt and .out (the steps).
# Exit: 0 all passed | 1 a system failed, none aborted | 3 a system aborted (a step before the run failed
#       or the run did not end; no report of that system) | 2 refused (nothing started).
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
R=$(cd "$here/../../.." && pwd)
. "$here/systems.sh"
reports=${HLAB_TM_REPORTS:-$HOME/vm/reports}
systems=${HLAB_TM_LINUX_SYSTEMS:-$TM_SYSTEMS}
refuse() { echo "refused: $*" >&2; exit 2; }

for s in $systems; do
  sys_setup "$s" || refuse "unknown system '$s'; the systems are: $TM_SYSTEMS"
  [ -f "$V/disk.qcow2" ] || refuse "no VM for $s at $V (task tm:linux:create -- $s builds it)"
done
! systemctl is-active --quiet hlabd-dev || refuse "hlabd-dev runs on the host"
other=$(pgrep -af '^qemu-system' | grep -v -E -- " -name hlab-linux-($(echo $systems | tr ' ' '|')) " || true)
[ -z "$other" ] || refuse "another QEMU VM runs"
for s in $systems; do
  sys_setup "$s"
  if (exec 3<>/dev/tcp/127.0.0.1/"$PORT") 2>/dev/null; then refuse "port $PORT of $s is in use"; fi
done

sha=$(git -C "$R" rev-parse HEAD)
mkdir -p "$reports"
work=$(mktemp -d)
(cd "$R" && go build -o "$work/tmreport" ./tools/tmreport) || refuse "tmreport does not build"
flags=; for a in "$@"; do flags="$flags $(printf '%q' "$a")"; done

# one_system <system>: everything for one system; exit 0 passed, 1 failed, 3 aborted
one_system() {
  sys_setup "$1"
  local t0 txt="$reports/$1-$sha.txt" out="$reports/$1-$sha.out" rc code
  t0=$(date +%s)
  . "$here/lib.sh"
  rm -f "$txt" "$reports/$1-$sha.log"
  exec >"$out" 2>&1
  trap '"$here/vm.sh" "$1" stop >/dev/null 2>&1 || true' EXIT
  abort() { log "aborted in step \"$1\""; exit 3; }
  "$here/vm.sh" "$1" start || abort "start the VM"
  up 600 || abort "wait for SSH"
  session "$1" 600 || abort "wait for the desktop session"
  handover || abort "hand over HEAD"
  G 'rm -f e2e.log e2e.done e2e.cmd e2e.run' || abort "clean the guest"
  rc=0
  srun e2e 18000 "task e2e:suite -- -json -timeout 240m$flags" || rc=$?
  log "task e2e:suite ended, code $rc (124 deadline, 125 guest restarted)"
  cp "$V/e2e.log" "$reports/$1-$sha.log" 2>/dev/null || : > "$reports/$1-$sha.log"
  code=$rc; case $rc in 124|125|202|203) code=none;; esac
  "$here/vm.sh" "$1" stop || log "VM did not stop"
  trap - EXIT
  "$work/tmreport" -system "$1" -commit "$sha" -code "$code" -log "$reports/$1-$sha.log" -out "$txt"
}

stopall() { for s in $systems; do sys_setup "$s"; [ -f "$V/qemu.pid" ] && "$here/vm.sh" "$s" stop >/dev/null 2>&1; done; rm -rf "$work"; }
trap 'stopall' EXIT
trap 'exit 3' INT TERM

stamp() { date +%T; }
running=0
for s in $systems; do
  while [ "$running" -ge 2 ]; do wait -n; running=$((running-1)); done
  echo "$(stamp) start $s"
  ( ( one_system "$s" ); rc=$?; echo "$rc" > "$work/$s.rc"
    case $rc in 0) r=passed;; 1) r=failed;; *) r=aborted;; esac
    echo "$(stamp) end $s $r" ) &
  running=$((running+1))
done
wait

args=(); worst=0
for s in $systems; do
  rc=$(cat "$work/$s.rc" 2>/dev/null || echo 3)
  case $rc in 0) ;; 1) [ "$worst" = 3 ] || worst=1;; *) worst=3;; esac
  args+=("$s=$reports/$s-$sha.txt")
done
combined="$reports/linux-$sha.txt"
"$work/tmreport" -combine -commit "$sha" -out "$combined" "${args[@]}" >/dev/null
echo "report: $combined"
exit "$worst"
