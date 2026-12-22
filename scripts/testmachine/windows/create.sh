#!/usr/bin/env bash
# Builds the Windows 11 test VM from the ISO in one command, without a person: unattended install
# with Hyper-V, tools, WSL2, checkout of this repository's HEAD, build, dev service, first cloud
# start and stop; then the VM is shut down. Stage times go to <vm folder>/stages.log.
# Env: HLAB_WINDOWS_ISO (required), HLAB_TM_WINDOWS_VM (default $HOME/vm/windows11).
# Exit: 0 ready | 1 a stage failed | 2 refused (nothing written).
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
R=$(cd "$here/../../.." && pwd)
V=${HLAB_TM_WINDOWS_VM:-$HOME/vm/windows11}
refuse() { echo "refused: $*" >&2; exit 2; }

[ -n "${HLAB_WINDOWS_ISO:-}" ] || refuse "HLAB_WINDOWS_ISO is not set (path of the Windows 11 ISO)"
[ -f "$HLAB_WINDOWS_ISO" ] || refuse "HLAB_WINDOWS_ISO=$HLAB_WINDOWS_ISO is not a file"
for c in qemu-system-x86_64 qemu-img swtpm virt-fw-vars xorriso socat ssh scp git; do
  command -v "$c" >/dev/null || refuse "missing host tool $c"
done
[ -f /usr/share/edk2/x64/OVMF_CODE.secboot.4m.fd ] || refuse "missing host package edk2-ovmf"
[ -z "$(ls "$V"/*.qcow2 2>/dev/null)" ] || refuse "$V already has a disk; not overwritten"
! pgrep -x qemu-system-x86 >/dev/null || refuse "another QEMU VM runs"
! systemctl is-active --quiet hlabd-dev || refuse "hlabd-dev runs on the host"
if (exec 3<>/dev/tcp/127.0.0.1/2222) 2>/dev/null; then refuse "port 2222 is in use"; fi

export HLAB_TM_WINDOWS_VM=$V HLAB_WINDOWS_ISO
mkdir -p "$V"; cd "$V"
. "$here/../lib.sh"
[ -f id_ed25519 ] || ssh-keygen -q -t ed25519 -N '' -C hlab-windows-vm -f id_ed25519
[ -f password.txt ] || ( umask 077; openssl rand -hex 10 > password.txt )
t0=$(date +%s); last=$t0; exec > >(tee -a stages.log) 2>&1
stage() { local n; n=$(date +%s); log "STAGE $1: $((n-last)) s"; last=$n; }
# try <times> <name> <command...>
try() { local n=$1 name=$2 i; shift 2; for i in $(seq "$n"); do "$@" && return 0; log "$name: attempt $i failed"; sleep 10; done; return 1; }
cur=start
trap 'rc=$?; log "FAILED in stage \"$cur\" (line $LINENO, code $rc)"; exit 1' ERR

cur="media and boot"
"$here/make-media.sh" "$V"
"$here/vm.sh" start install
for _ in $(seq 30); do "$here/vm.sh" sendkey spc; sleep 0.5; done   # "Press any key to boot from CD"
stage "media and boot"
cur="Windows install"
up 3600 || { log "no SSH after 60 min"; exit 1; }
stage "Windows install done, SSH answers"
cur="Hyper-V"
# the first-logon script enables the features and restarts; done when the hypervisor runs
end=$(( $(date +%s)+1500 ))
until G '(Get-CimInstance Win32_DeviceGuard -Namespace root\Microsoft\Windows\DeviceGuard).VirtualizationBasedSecurityStatus; (Get-Service vmms).Status' 2>/dev/null | tr -d '\r' | paste -sd' ' | grep -q '^2 Running'; do
  [ "$(date +%s)" -lt "$end" ] || { log "hypervisor not running"; exit 1; }; sleep 5; done
desktop 300
stage "Hyper-V runs, desktop logged on"
G 'attrib -R C:\hlabsetup\*.*' >/dev/null; put "$here"/guest/*.ps1
tools() { ps1 tools.ps1 > tools.log 2>&1 && G 'foreach ($c in "go","node","task","golangci-lint","hcloud","tofu","git","dotnet","wix") { if (-not (Get-Command $c -ErrorAction SilentlyContinue)) { "missing $c"; exit 1 } }'; }
cur="tools"; try 3 tools tools; stage "tools"
wsl() { ps1 wsl.ps1 > wsl.log 2>&1; GT=300 G 'wsl -d Ubuntu-24.04 -- bash -lc "ansible --version >/dev/null && ansible-galaxy collection list hetzner.hcloud >/dev/null && which rsync borg smbclient lftp curl >/dev/null && echo wsl-ok"' | grep -q wsl-ok; }
cur="WSL2"; try 3 WSL2 wsl; stage "WSL2"
# restart: the limited token and the desktop session then carry the PATH and the group
cur="restart"; b=$(boot_id); G 'Restart-Computer -Force' >/dev/null 2>&1 || true; newboot "$b" 600; desktop 300; stage "restart"
GT=300 G 'wsl -d Ubuntu-24.04 -- bash -lc "ansible --version | grep -q core && echo wsl-ok"' | grep -q wsl-ok || { log "WSL2 files lost in the restart"; exit 1; }
cur="checkout and task build"; handover build; stage "checkout and task build"
cur="dev service"
GT=300 G 'cd C:\Users\hlab\hlab; powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\dev-setup.ps1; exit $LASTEXITCODE'
stage "dev service registered"
cur="first cloud start and stop"
put "$here/guest/cloudcheck.ps1"
inter cloudcheck 2400 'powershell -NoProfile -ExecutionPolicy Bypass -File C:\hlabsetup\cloudcheck.ps1' || { rc=$?; cat cloudcheck.log; log "cloud check failed ($rc)"; exit 1; }
cat cloudcheck.log; stage "first cloud start and stop"
cur="shutdown"; "$here/vm.sh" stop; stage "shutdown"
log "READY"
echo "ready: $V"
