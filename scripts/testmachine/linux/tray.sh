#!/usr/bin/env bash
# Runs the tray check of HEAD of this checkout (pushed or not) on the desktop VMs, two at a time, and writes one sheet.
# (task tm:linux:tray [-- --rebuild])  --rebuild builds the bases anew.
# Per desktop: the base (desktop.sh), a fresh run VM, the package from `task package` installed with apt or pacman,
# the tray started with systemd-run --user, notice; then group, reboot, cloud, project, token, server web1, tray steps;
# on debian-13 the names step; shutdown. At the end `tmscreen sheet`.
# Env: HLAB_TM_LINUX_SYSTEMS (default all five), HLAB_TM_DESKTOP_VMS (default $HOME/vm/linux-desktop),
#      HLAB_TM_REPORTS (default $HOME/vm/reports).
# Output: "<time> start <system>" and "<time> end <system> <passed|failed|aborted>", last line "sheet: <path>".
# Files: <reports>/tray-<sha>/<system>/{run.log,steps.txt,package.txt,<step>.png,names.txt}, <reports>/tray-<sha>.html.
# Exit: 0 all passed | 1 a step failed | 2 refused (nothing started) | 3 aborted (package build, base install, boot or SSH).
set -uo pipefail
here=$(cd "$(dirname "$0")" && pwd)
R=$(cd "$here/../../.." && pwd)
export HLAB_TM_LINUX_PORT_OFFSET=10 HLAB_TM_QEMU_PREFIX=hlab-desktop
. "$here/systems.sh"
D=${HLAB_TM_DESKTOP_VMS:-$HOME/vm/linux-desktop}
export HLAB_TM_DESKTOP_VMS=$D HLAB_TM_LINUX_VMS=$D/run   # the run VMs; desktop.sh sets the base folder itself
reports=${HLAB_TM_REPORTS:-$HOME/vm/reports}
systems=${HLAB_TM_LINUX_SYSTEMS:-$TM_SYSTEMS}
rebuild=; [ "${1:-}" = --rebuild ] && rebuild=--rebuild
refuse() { echo "refused: $*" >&2; exit 2; }

for s in $systems; do sys_setup "$s" || refuse "unknown system '$s'; the systems are: $TM_SYSTEMS"; done
for t in qemu-system-x86_64 qemu-img socat ssh scp go task podman tar; do command -v "$t" >/dev/null || refuse "$t is missing on the host"; done
! systemctl is-active --quiet hlabd-dev || refuse "hlabd-dev runs on the host"
other=$(pgrep -af '^qemu-system' | grep -v -E -- " -name hlab-desktop-($(echo $systems | tr ' ' '|')) " || true)
[ -z "$other" ] || refuse "another QEMU VM runs"
for s in $systems; do
  sys_setup "$s"
  if (exec 3<>/dev/tcp/127.0.0.1/"$PORT") 2>/dev/null; then refuse "port $PORT of $s is in use"; fi
done

sha=$(git -C "$R" rev-parse HEAD)
title="Tray run of ${sha:0:12}"
[ -z "$(git -C "$R" status --porcelain --untracked-files=no)" ] || title="$title with local changes"
out=$reports/tray-$sha
mkdir -p "$reports"
rm -rf "$out"; mkdir -p "$out"
work=$(mktemp -d)
stopall() {
  for s in $systems; do sys_setup "$s"; [ -f "$V/qemu.pid" ] && "$here/vm.sh" "$s" stop >/dev/null 2>&1; done
  rm -rf "$work"
}
trap 'stopall' EXIT
trap 'exit 3' INT TERM

fail3() { echo "aborted: $*" >&2; exit 3; }
(cd "$R" && go build -o "$work/tmscreen" ./tools/tmscreen) || fail3 "tmscreen does not build"
(cd "$R" && rm -f bin/hlab_*.deb bin/hlab-*.pkg.tar.zst && task package) > "$out/package.log" 2>&1 || fail3 "task package failed (see $out/package.log)"
deb=$(ls "$R"/bin/hlab_*.deb 2>/dev/null | head -1); arch=$(ls "$R"/bin/hlab-*.pkg.tar.zst 2>/dev/null | head -1)
[ -n "$deb" ] && [ -n "$arch" ] || fail3 "task package left no .deb or Arch package in bin/"

# The seed of the release data folder: the images of the servers and the rescue base (E195), made once.
seed=$HOME/vm/cache/tray-seed.tar; mode=
mkdir -p "$HOME/vm/cache"
if [ ! -f "$seed" ]; then
  (
    flock 9
    [ -f "$seed" ] && exit 0
    src=/var/lib/hlab-dev/data; w=$HOME/vm/cache/tray-seed.d
    sudo -n test -d "$src/images" || exit 1
    sudo -n rm -rf "$w"; mkdir -p "$w/images" "$w/cache"
    for i in debian-13 ubuntu-24.04 rescue-v3; do sudo -n cp --reflink=auto "$src/images/$i.qcow2" "$w/images/" || exit 1; done
    sudo -n cp -r --reflink=auto "$src/cache/debs" "$w/cache/" || exit 1
    sudo -n qemu-img rebase -u -F qcow2 -b /var/lib/hlab/data/images/debian-13.qcow2 "$w/images/rescue-v3.qcow2" || exit 1
    sudo -n tar --owner=0 --group=0 -C "$w" -cf "$seed.tmp" images cache || exit 1
    sudo -n chown "$(id -u):$(id -g)" "$seed.tmp" && mv -f "$seed.tmp" "$seed" && sudo -n rm -rf "$w"
  ) 9>"$HOME/vm/cache/tray-seed.lock" || echo "seed: not made; the first cloud start downloads its images" >&2
fi
[ -f "$seed" ] && { export HLAB_TM_SEED_TAR=$seed; mode=seed; }

# one_system <system>: exit 0 passed, 1 failed, 3 aborted
one_system() {
  sys_setup "$1"
  local s=$1 d="$out/$1" t0 pm up_rc=0 bid have pkg
  t0=$(date +%s)
  mkdir -p "$d"
  . "$here/lib.sh"
  exec >"$d/run.log" 2>&1
  trap '"$here/vm.sh" "$s" stop >/dev/null 2>&1 || true' EXIT
  local cur=package nrc=0
  abort() { log "aborted in step \"$1\""; echo "$cur failed aborted in: $1" >> "$d/steps.txt"; exit 3; }
  rm -f "$d/steps.txt"
  "$here/desktop.sh" "$s" $rebuild || abort "base and run VM"
  "$here/vm.sh" "$s" start $mode || abort "start the VM"
  up 600 || abort "wait for SSH"
  session "$s" 600 || abort "wait for the desktop session"

  # package
  have=$(G 'bash -lc '"'"'for c in go node task; do command -v "$c" >/dev/null && echo "found $c"; done; true'"'"'') || abort "look for go, node and task"
  if [ -n "$have" ]; then echo "package failed development tools in the VM: $have" | tr '\n' ' ' >> "$d/steps.txt"; echo >> "$d/steps.txt"; exit 1; fi
  if [ "$FAMILY" = cachyos ]; then pkg=$arch; else pkg=$deb; fi
  put "$pkg" || abort "copy the package"
  if [ "$FAMILY" = cachyos ]; then
    G "sudo -n pacman -U --noconfirm ./$(basename "$pkg")" || abort "pacman -U"; pm="pacman -U"
  else
    aptwait 900 || abort "wait for the apt lock"
    G "sudo -n env DEBIAN_FRONTEND=noninteractive apt-get install -y ./$(basename "$pkg")" || abort "apt-get install"; pm="apt-get install"
  fi
  printf 'go: absent\nnode: absent\ntask: absent\ninstalled with: %s %s\n' "$pm" "$(basename "$pkg")" > "$d/package.txt"
  echo "package passed" >> "$d/steps.txt"; cur=notice
  [ -z "$mode" ] || G 'sudo -n install -d -o root -g hlab -m 0750 /var/lib/hlab/data && sudo -n tar -C /var/lib/hlab/data --no-same-permissions --same-owner -xf /dev/disk/by-id/virtio-hlabseed && sudo -n chmod 0750 /var/lib/hlab/data/images /var/lib/hlab/data/cache /var/lib/hlab/data/cache/debs' || abort "unpack the seed"
  local qmp="$V/qmp.sock"
  trayrun() { G 'systemd-run --user --unit=hlabtray --collect /usr/bin/hlab-tray' >/dev/null || abort "start the tray"; }
  trayrun
  "$work/tmscreen" notice -qmp "$qmp" -desktop "$DESKTOP" -out "$d" || { log "notice step failed"; nrc=1; }; cur=icon

  # group, reboot
  bid=$(boot_id)
  G 'sudo -n usermod -aG hlab tester' || abort "usermod"
  G 'sudo -n systemctl reboot' >/dev/null 2>&1 || true
  newboot "$bid" 600 || abort "reboot"
  up 600 || abort "wait for SSH after the reboot"
  session "$s" 600 || abort "wait for the desktop session after the reboot"
  G 'id -nG | tr " " "\n" | grep -qx hlab' || abort "group hlab after the reboot"

  # cloud, project, token, server
  put "$here/desktop-guest.py" || abort "copy desktop-guest.py"
  [ "$s" != debian-13 ] || G 'python3 desktop-guest.py before' || abort "names before"
  GT=900 G 'hlab cloud start' || abort "hlab cloud start"
  G 'hlab project create demo' || abort "hlab project create"
  G 'umask 077; hlab token create --project demo --name t > tok' >/dev/null || abort "hlab token create"
  GT=600 G "python3 desktop-guest.py server $s" || abort "server web1"
  trayrun
  rc=$nrc
  "$work/tmscreen" tray -qmp "$qmp" -desktop "$DESKTOP" -out "$d" || rc=1
  if [ "$s" = debian-13 ]; then
    if GT=300 G 'python3 desktop-guest.py names' && get names.txt "$d/names.txt"; then echo "names passed" >> "$d/steps.txt"
    else echo "names failed the names step did not finish" >> "$d/steps.txt"; rc=1; fi
  fi
  "$here/vm.sh" "$s" stop || log "VM did not stop"
  trap - EXIT
  exit "$rc"
}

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

worst=0
for s in $systems; do
  rc=$(cat "$work/$s.rc" 2>/dev/null || echo 3)
  case $rc in 0) ;; 1) [ "$worst" = 3 ] || worst=1;; *) worst=3;; esac
done
sheet=$reports/tray-$sha.html
"$work/tmscreen" sheet -out "$sheet" -title "$title" "$out" $systems >/dev/null || worst=3
echo "sheet: $sheet"
exit "$worst"
