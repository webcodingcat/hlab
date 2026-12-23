#!/usr/bin/env bash
# Runs `task e2e -- -json -timeout 240m <flags>` in the Windows test VM for HEAD of this checkout
# (pushed or not), shuts the VM down and writes the report. The flags are this script's arguments.
# Env: HLAB_TM_WINDOWS_VM (default $HOME/vm/windows11), HLAB_TM_REPORTS (default $HOME/vm/reports).
# Output: <reports>/windows-<sha>.log and .txt; last line on stdout "report: <path of .txt>".
# Exit: 0 passed | 1 failed | 3 aborted (deadline, guest restart, no exit code, or a step before
# the run failed; the step is named) | 2 refused (nothing started).
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
R=$(cd "$here/../../.." && pwd)
V=${HLAB_TM_WINDOWS_VM:-$HOME/vm/windows11}
reports=${HLAB_TM_REPORTS:-$HOME/vm/reports}
refuse() { echo "refused: $*" >&2; exit 2; }

[ -f "$V/disk.qcow2" ] || refuse "no VM at $V (task tm:windows:create builds it)"
mine=
[ -f "$V/qemu.pid" ] && kill -0 "$(cat "$V/qemu.pid")" 2>/dev/null && mine=1
if [ -z "$mine" ]; then
  ! pgrep -x qemu-system-x86 >/dev/null || refuse "another QEMU VM runs"
  if (exec 3<>/dev/tcp/127.0.0.1/2222) 2>/dev/null; then refuse "port 2222 is in use"; fi
fi
! systemctl is-active --quiet hlabd-dev || refuse "hlabd-dev runs on the host"

. "$here/../lib.sh"
t0=$(date +%s)
sha=$(git -C "$R" rev-parse HEAD)
mkdir -p "$reports"
tmrdir=$(mktemp -d)
tmbin=$tmrdir/tmreport
(cd "$R" && go build -o "$tmbin" ./tools/tmreport) || refuse "tmreport does not build"
cleanup() { "$here/vm.sh" stop >/dev/null 2>&1 || true; rm -rf "$tmrdir"; }
trap cleanup EXIT
abort() { log "aborted in step \"$1\""; exit 3; }

if [ -z "$mine" ]; then
  "$here/vm.sh" start || abort "start the VM"
fi
up 600 || abort "wait for SSH"
desktop 600 || abort "wait for the desktop"
handover || abort "hand over HEAD"

# Each flag in double quotes keeps ^ and | for cmd.exe.
args=; for a in "$@"; do args="$args \"$a\""; done
rc=0
inter e2e 21600 "task e2e -- -json -timeout 240m$args" 'C:\Users\hlab\hlab' || rc=$?
log "task e2e ended, code $rc (124 deadline, 125 guest restarted)"
cp "$V/e2e.log" "$reports/windows-$sha.log" 2>/dev/null || : > "$reports/windows-$sha.log"
code=$rc; case $rc in 124|125) code=none;; esac

"$here/vm.sh" stop || log "VM did not stop"
trap 'rm -rf "$tmrdir"' EXIT
txt="$reports/windows-$sha.txt"
"$tmbin" -system windows -commit "$sha" -code "$code" -log "$reports/windows-$sha.log" -out "$txt"
trc=$?
echo "report: $txt"
exit "$trc"
