# Shared by the test machine's Windows VM scripts. Needs V=<vm folder> (with id_ed25519).
# Every call into the guest runs under timeout, so a stuck ssh cannot hang a script.
G() {
  timeout "${GT:-60}" ssh -i "$V/id_ed25519" -p 2222 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    -o ConnectTimeout=5 -o BatchMode=yes -o LogLevel=ERROR -o ServerAliveInterval=30 hlab@127.0.0.1 "$@"
}
log() { echo "[$(date +%T) $(( $(date +%s)-${t0:-$(date +%s)} ))s] $*"; }
# up <seconds>: SSH answers
up() { local end=$(( $(date +%s)+$1 )); until GT=20 G 'echo up' 2>/dev/null | grep -q up; do [ "$(date +%s)" -lt "$end" ] || return 1; sleep 5; done; }
# the guest's boot time (ticks), empty when it does not answer
boot_id() { GT=30 G '(Get-CimInstance Win32_OperatingSystem).LastBootUpTime.Ticks' 2>/dev/null | tr -d '\r'; }
# newboot <old boot id> <seconds>: wait until the guest answers with another boot
newboot() { local end=$(( $(date +%s)+$2 )) b; while :; do b=$(boot_id) || b=; [ -n "$b" ] && [ "$b" != "$1" ] && return 0; [ "$(date +%s)" -lt "$end" ] || return 1; sleep 5; done; }
_scp() { timeout "${GT:-120}" scp -q -i "$V/id_ed25519" -P 2222 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$@"; }
# put <files...>: into C:\hlabsetup; get <name> <local path>: from there
put() { _scp "$@" hlab@127.0.0.1:C:/hlabsetup/; }
get() { _scp "hlab@127.0.0.1:C:/hlabsetup/$1" "$2"; }
# ps1 <script> [args]: runs C:\hlabsetup\<script> in the guest
ps1() { GT=${GT:-3600} G "powershell -NoProfile -ExecutionPolicy Bypass -File C:\\hlabsetup\\$*"; }
# desktop <seconds>: the auto-logon desktop is there (explorer runs)
desktop() { local end=$(( $(date +%s)+$1 )); until G '[bool](Get-Process explorer -ErrorAction SilentlyContinue)' 2>/dev/null | grep -q True; do [ "$(date +%s)" -lt "$end" ] || return 1; sleep 3; done; }
# inter <name> <deadline s> <cmd line> [dir]: runs in the desktop session, not elevated;
# returns the command's exit code (124 = deadline, 125 = the guest restarted)
inter() {
  local n=$1 d=$2 c=$3 dir=${4:-C:\\Users\\hlab} end b x
  printf '@echo off\r\n%s\r\n' "$c" > "$V/$n.body.cmd"; put "$V/$n.body.cmd"
  b=$(boot_id) || b=; ps1 "run-interactive.ps1 -Name $n -Dir $dir -Command C:\\hlabsetup\\$n.body.cmd" >/dev/null || return 202
  end=$(( $(date +%s)+d ))
  while :; do
    x=$(G "if (Test-Path C:\\hlabsetup\\$n.done) { 'rc=' + (Get-Content C:\\hlabsetup\\$n.done).Trim() }" 2>/dev/null | tr -d '\r') || x=
    case $x in rc=*) get "$n.log" "$V/$n.log"; return "${x#rc=}";; esac
    x=$(boot_id) || x=; [ -n "$x" ] && [ -n "$b" ] && [ "$x" != "$b" ] && { get "$n.log" "$V/$n.log"; return 125; }
    [ "$(date +%s)" -lt "$end" ] || { get "$n.log" "$V/$n.log"; return 124; }
    sleep 5
  done
}
# handover [build]: HEAD of the checkout $R (need not be pushed) into C:\Users\hlab\hlab, then
# `task build` there when "build" is given. Needs V and R.
handover() {
  local sha here rc; here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
  sha=$(git -C "$R" rev-parse HEAD)
  git -C "$R" bundle create -q "$V/commit.bundle" HEAD
  put "$V/commit.bundle" "$here/windows/guest/checkout.ps1"
  inter checkout 900 "powershell -NoProfile -ExecutionPolicy Bypass -File C:\\hlabsetup\\checkout.ps1 -Sha $sha" || { rc=$?; cat "$V/checkout.log"; log "checkout failed ($rc)"; return 1; }
  tail -4 "$V/checkout.log"; log "checked out $sha"
  [ "${1:-}" = build ] || return 0
  inter build 2400 'task build' 'C:\Users\hlab\hlab' || { rc=$?; tail -30 "$V/build.log"; log "task build failed ($rc)"; return 1; }
  log "built"
}
