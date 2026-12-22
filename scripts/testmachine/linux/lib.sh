# Shared by the Linux VM scripts of the test machine (sourced). Needs V (VM folder with id_ed25519) and
# PORT; handover also needs R (the checkout to hand over). Every call into the guest runs under timeout.
G() {
  timeout "${GT:-60}" ssh -i "$V/id_ed25519" -p "$PORT" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    -o ConnectTimeout=5 -o BatchMode=yes -o LogLevel=ERROR -o ServerAliveInterval=30 tester@127.0.0.1 "$@"
}
log() { echo "[$(date +%T) $(( $(date +%s)-${t0:-$(date +%s)} ))s] $*"; }
_scp() { timeout "${GT:-120}" scp -q -i "$V/id_ed25519" -P "$PORT" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR "$@"; }
# put <files...>: into the guest's home; get <name> <local path>: from there
put() { _scp "$@" tester@127.0.0.1:; }
get() { _scp "tester@127.0.0.1:$1" "$2"; }
# up <seconds>: SSH answers
up() { local end=$(( $(date +%s)+$1 )); until GT=20 G 'echo up' 2>/dev/null | grep -q up; do [ "$(date +%s)" -lt "$end" ] || return 1; sleep 5; done; }
boot_id() { GT=30 G 'cat /proc/sys/kernel/random/boot_id' 2>/dev/null | tr -d '\r'; }
# newboot <old boot id> <seconds>: wait until the guest answers with another boot
newboot() { local end=$(( $(date +%s)+$2 )) b; while :; do b=$(boot_id) || b=; [ -n "$b" ] && [ "$b" != "$1" ] && return 0; [ "$(date +%s)" -lt "$end" ] || return 1; sleep 5; done; }
# session <system> [seconds]: the autologin desktop session is up (its user manager holds DISPLAY or
# WAYLAND_DISPLAY; on Plasma the session bus also has the tray watcher)
session() {
  local end=$(( $(date +%s)+${2:-600} )) plasma=0
  case $1 in cachyos|kubuntu*) plasma=1 ;; esac
  until GT=20 G "systemctl --user show-environment | grep -qE '^(DISPLAY|WAYLAND_DISPLAY)=' && { [ $plasma = 0 ] || busctl --user list | grep -q org.kde.StatusNotifierWatcher; }" 2>/dev/null; do
    [ "$(date +%s)" -lt "$end" ] || return 1; sleep 5; done
}
# srun <name> <deadline s> <cmd>: runs <cmd> in ~/hlab in the desktop session's user manager (it has the
# session's environment and outlives the SSH connection), login-shell PATH; output appends to <name>.log in
# the guest and is copied to $V/<name>.log; returns the exit code, 124 at the deadline, 125 when the guest restarted
srun() {
  local n=$1 d=$2 c=$3 b x end
  G "rm -f $n.done" || return 202
  printf '%s\n' "$c" | G "cat > $n.cmd" || return 202
  printf 'cd "$HOME/hlab" && bash "$HOME/%s.cmd"\necho $? > "$HOME/%s.done"\n' "$n" "$n" | G "cat > $n.run" || return 202
  b=$(boot_id) || b=
  G "systemd-run --user --unit=$n --collect -p StandardOutput=append:/home/tester/$n.log -p StandardError=append:/home/tester/$n.log bash -l /home/tester/$n.run" >/dev/null 2>&1 || return 203
  end=$(( $(date +%s)+d ))
  while :; do
    x=$(G "cat $n.done 2>/dev/null" 2>/dev/null | tr -d '\r') || x=
    case $x in [0-9]*) get "$n.log" "$V/$n.log" || true; return "$x";; esac
    x=$(boot_id) || x=; [ -n "$x" ] && [ -n "$b" ] && [ "$x" != "$b" ] && return 125
    [ "$(date +%s)" -lt "$end" ] || { G "systemctl --user stop $n" >/dev/null 2>&1 || true; get "$n.log" "$V/$n.log" || true; return 124; }
    sleep 5
  done
}
# handover [build]: HEAD of the checkout $R (need not be pushed) into ~/hlab, then `task build` there when
# "build" is given
handover() {
  local sha rc; sha=$(git -C "$R" rev-parse HEAD)
  git -C "$R" bundle create -q "$V/commit.bundle" HEAD
  put "$V/commit.bundle"
  G "mkdir -p hlab && { [ -d hlab/.git ] || git -C hlab init -q; } && git -C hlab fetch -q --no-tags \$HOME/commit.bundle '+HEAD:refs/heads/handover' && git -C hlab checkout -q --force --detach $sha && git -C hlab clean -fdq" \
    || { log "handover of $sha failed"; return 1; }
  log "checked out $sha"
  [ "${1:-}" = build ] || return 0
  srun build 2400 'task build' || { rc=$?; tail -30 "$V/build.log"; log "task build failed ($rc)"; return 1; }
  log "built"
}
# aptwait [seconds]: no process holds an apt or dpkg lock (read from /proc/locks); apt-get update does not wait
aptwait() {
  local d=${1:-900}
  GT=$((d+30)) G "end=\$((\$(date +%s)+$d)); while :; do busy=0
    for f in /var/lib/dpkg/lock-frontend /var/lib/dpkg/lock /var/lib/apt/lists/lock /var/cache/apt/archives/lock; do
      i=\$(stat -c %i \$f 2>/dev/null) || continue; grep -q \":\$i \" /proc/locks && busy=1; done
    [ \$busy = 0 ] && exit 0; [ \$(date +%s) -lt \$end ] || exit 1; sleep 2; done"
}
