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
# ser <seconds> <cmd>: runs <cmd> in the root debug shell on the serial console (installer boots with
# systemd.debug_shell=ttyS0), prints its output, returns its exit code, 124 at the deadline
ser() {
  local m="__END_$RANDOM$RANDOM" start out end rc
  start=$(stat -c %s "$V/serial.log")
  printf '%s; echo %s=$?\n' "$2" "$m" | socat - UNIX-CONNECT:"$V/serial.sock" >/dev/null || return 125
  end=$(( $(date +%s)+$1 ))
  while :; do
    out=$(tail -c +$((start+1)) "$V/serial.log" | tr -d '\r' | sed 's/\x1b\[[0-9;?]*[a-zA-Z]//g')
    if grep -qaE "^$m=[0-9]+" <<<"$out"; then
      sed -n "1,/^$m=/p" <<<"$out" | sed '1d;$d'
      rc=$(grep -aE "^$m=[0-9]+" <<<"$out" | head -1 | cut -d= -f2); return "$rc"
    fi
    [ "$(date +%s)" -lt "$end" ] || return 124
    sleep 1
  done
}
# serwait <seconds>: the serial debug shell answers
serwait() { local end=$(( $(date +%s)+$1 )); until ser 5 true >/dev/null 2>&1; do [ "$(date +%s)" -lt "$end" ] || return 1; sleep 3; done; }
# serput <local file> <path in the live system> [mode]: copies a file through the serial shell
serput() {
  local b c; b=$(base64 -w0 "$1")
  ser 20 ": > $2.b64" >/dev/null
  while [ -n "$b" ]; do c=${b:0:600}; b=${b:600}; ser 20 "printf %s '$c' >> $2.b64" >/dev/null; done
  ser 20 "base64 -d $2.b64 > $2 && rm $2.b64 && chmod ${3:-644} $2" >/dev/null
}
# ssh_access <command prefix to enter the installed system> <home dir below it> <user>: SSH key and sudoers
# for the user (KEY from install.sh); the system is mounted at /mnt of the live system
ssh_access() {
  ser 60 "install -d -m 700 /mnt$2/.ssh && printf '%s\n' '$KEY' > /mnt$2/.ssh/authorized_keys && chmod 600 /mnt$2/.ssh/authorized_keys && $1 chown -R $3:$3 $2/.ssh && echo '$3 ALL=(ALL) NOPASSWD:ALL' > /mnt/etc/sudoers.d/90-$3 && chmod 440 /mnt/etc/sudoers.d/90-$3" >/dev/null
}
# quit_qemu: ends the QEMU of the folder $V over QMP, without shutting the guest down (SIGTERM after 30 s); the
# folder and its logs stay
quit_qemu() {
  local p end
  p=$(cat "$V/qemu.pid" 2>/dev/null) && kill -0 "$p" 2>/dev/null || return 0
  HLAB_TM_LINUX_VMS=$(dirname "$V") "$here/vm.sh" "$SYS" qmp '{"execute":"quit"}' >/dev/null 2>&1 || true
  end=$(( $(date +%s)+30 ))
  while kill -0 "$p" 2>/dev/null; do
    [ "$(date +%s)" -lt "$end" ] || { kill "$p" 2>/dev/null || true; return 0; }
    sleep 1
  done
}
# finish_install: unmounts, syncs and ends QEMU (poweroff from the debug shell can hang on busy mounts)
finish_install() {
  ser 120 'umount -R /mnt; sync' >/dev/null || true
  "$here/vm.sh" "$SYS" qmp '{"execute":"quit"}' >/dev/null || true
}
