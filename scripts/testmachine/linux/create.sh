#!/usr/bin/env bash
# Builds the development VM of one Linux system from nothing, without a person: media, unattended install,
# the setup blocks of docs/development/setup.md, checkout of this repository's HEAD and build, the seeded
# image cache, dev service and first cloud start, shutdown. Stage times go to <vm folder>/stages.log.
#   create.sh <system>      (task tm:linux:create -- <system>)
# Env: HLAB_TM_LINUX_VMS (default $HOME/vm/linux), HLAB_TM_MEDIA (default $HOME/vm/media).
# Exit: 0 ready (last line "ready: <vm folder>") | 1 a stage failed | 2 refused (nothing written).
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
R=$(cd "$here/../../.." && pwd)
. "$here/systems.sh"
refuse() { echo "refused: $*" >&2; exit 2; }
sys_setup "${1:-}" || refuse "unknown system '${1:-}'; the systems are: $TM_SYSTEMS"
for c in qemu-system-x86_64 qemu-img xorriso socat ssh scp git flock go; do command -v "$c" >/dev/null || refuse "missing host tool $c"; done
[ ! -e "$V/disk.qcow2" ] || refuse "$V already has a disk; not overwritten"
! systemctl is-active --quiet hlabd-dev || refuse "hlabd-dev runs on the host"
! pgrep -f '^qemu-system.* -name hlab-windows' >/dev/null || refuse "the Windows VM runs"
if (exec 3<>/dev/tcp/127.0.0.1/"$PORT") 2>/dev/null; then refuse "port $PORT is in use"; fi

mkdir -p "$V"; cd "$V"
. "$here/lib.sh"
t0=$(date +%s); last=$t0; exec > >(tee -a stages.log) 2>&1
stage() { local n; n=$(date +%s); log "STAGE $1: $((n-last)) s"; last=$n; }
# try <times> <name> <command...>
try() { local n=$1 name=$2 i; shift 2; for i in $(seq "$n"); do "$@" && return 0; log "$name: attempt $i failed"; sleep 10; done; return 1; }
cur=start
trap 'rc=$?; log "FAILED in stage \"$cur\" (line $LINENO, code $rc)"; exit 1' ERR
# a failed create leaves no QEMU running (its port would refuse the next runs); the folder and its logs stay
trap 'rc=$?; [ $rc = 0 ] || { log "stopping the VM after the failure"; "$here/vm.sh" "$SYS" stop >/dev/null 2>&1 || quit_qemu; }; exit $rc' EXIT

cur="media"
MEDIA=$("$here/media.sh" "$SYS")
stage "media ($MEDIA)"

cur="install"
"$here/install.sh" "$SYS"
stage "install"

cur="setup"
mkdir -p blocks; rm -f blocks/*
(cd "$R" && go run ./tools/tmguide "$SYS") | awk -v d=blocks 'BEGIN{RS="";n=0} {n++; f=sprintf("%s/%02d.sh",d,n); print > f; close(f)}'
blocks=(blocks/*.sh); nb=${#blocks[@]}
[ "$nb" -ge 2 ] || { log "the guide has $nb marked blocks for $SYS"; exit 1; }
runblock() { { echo 'set -eo pipefail; export LANG=C.UTF-8 LC_ALL=C.UTF-8'; cat "$1"; } | GT=2400 G 'bash -l -s' >> setup.log 2>&1; }
for b in "${blocks[@]:0:nb-1}"; do
  grep -q apt "$b" && aptwait 900
  try 2 "setup block $b" runblock "$b" || { tail -30 setup.log; log "setup block $b failed"; exit 1; }
done
stage "setup (${#blocks[@]} blocks, the last is the build)"

cur="checkout and build"
R=$R handover
last_block=${blocks[nb-1]}
grep -q apt "$last_block" && aptwait 900
srun build 2400 "export LC_ALL=C.UTF-8; $(cat "$last_block")" || { rc=$?; tail -30 build.log; log "build block failed ($rc)"; exit 1; }
stage "checkout and build"

cur="seed"
tar=$HOME/vm/cache/seed.tar
data=/var/lib/hlab-dev/data
if [ -d "$data" ] && sudo -n true 2>/dev/null; then
  mkdir -p "$HOME/vm/cache"
  ( flock 9; sudo -n tar --owner=0 --group=0 -C "$data" -cf "$tar.tmp" images isos cache/debs && sudo -n chown "$(id -u):$(id -g)" "$tar.tmp" && mv -f "$tar.tmp" "$tar" ) 9>"$HOME/vm/cache/seed.lock"
  export HLAB_TM_SEED_TAR=$tar mode=seed
else
  log "seed: no host data folder or no sudo -n; the first cloud start downloads its images"; mode=
fi
"$here/vm.sh" "$SYS" stop
"$here/vm.sh" "$SYS" start $mode
up 900 || { log "no SSH after the restart"; exit 1; }
session "$SYS" 600 || { log "no desktop session after the restart"; exit 1; }
G 'id -nG | grep -qw hlab-dev' || { log "tester is not in hlab-dev after the restart"; exit 1; }
if [ -n "$mode" ]; then
  GT=1800 G 'sudo -n install -d -o root -g hlab-dev -m 0750 /var/lib/hlab-dev/data && sudo -n tar -C /var/lib/hlab-dev/data --same-owner -xf /dev/disk/by-id/virtio-hlabseed' || { log "seed unpack failed"; exit 1; }
fi
stage "seed"

cur="dev service and first cloud start"
srun cloud 2400 'set -e; export LC_ALL=C.UTF-8
h=bin/hlab
$h cloud start
end=$(( $(date +%s)+1200 ))
until $h cloud status --output json | grep -Eq "\"state\": *\"running\""; do [ "$(date +%s)" -lt "$end" ] || { echo "cloud did not start"; exit 1; }; sleep 3; done
c=$(curl -s -o /dev/null -w "%{http_code}" http://api.hetzner.internal/v1/servers); echo "API without token: HTTP $c"
$h cloud stop
[ "$c" = 401 ]' || { rc=$?; cat cloud.log; log "cloud check failed ($rc)"; exit 1; }
tail -5 cloud.log; stage "dev service and first cloud start"

cur="shutdown"; "$here/vm.sh" "$SYS" stop; stage "shutdown"
log "READY"
echo "ready: $V"
