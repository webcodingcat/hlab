#!/usr/bin/env bash
# Sets up the Linux development machine for hlab: the group hlab-dev, the
# unit hlabd-dev.service, a polkit rule, the profile folders, the runtime
# folders and a sudoers rule for SMB mounts. Run: sudo scripts/dev-setup.sh
# Remove everything it wrote: sudo scripts/dev-setup.sh --remove
set -euo pipefail

GROUP=hlab-dev
UNIT=/etc/systemd/system/hlabd-dev.service
POLKIT=/etc/polkit-1/rules.d/49-hlab-dev.rules
TMPFILES=/etc/tmpfiles.d/hlab-dev.conf
SUDOERS=/etc/sudoers.d/hlab-dev
MNT=/run/hlab-dev/mnt
WRAPPER=/usr/local/libexec/hlab-dev-mount
PROFILE_DIRS=(/etc/hlab-dev /var/lib/hlab-dev /var/log/hlab-dev)

if [[ $EUID -ne 0 ]]; then
    echo "Run this script with sudo." >&2
    exit 1
fi
if [[ -z "${SUDO_USER:-}" || "$SUDO_USER" == root ]]; then
    echo "Run it with sudo from your own account (SUDO_USER must be a non-root user)." >&2
    exit 1
fi

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

remove() {
    if [[ -d $MNT ]]; then
        while read -r m; do
            [[ -n $m ]] && umount "$m"
        done < <(findmnt -rn -o TARGET | grep "^$MNT/" | sort -r || true)
    fi
    rm -f "$UNIT" "$POLKIT" "$TMPFILES" "$SUDOERS" "$WRAPPER"
    systemctl daemon-reload
    rm -rf /run/hlab-dev
    if getent group "$GROUP" >/dev/null; then
        groupdel "$GROUP"
    fi
    for d in "${PROFILE_DIRS[@]}"; do
        if [[ -d $d ]]; then
            if rmdir "$d" 2>/dev/null; then
                :
            else
                echo "Kept $d because it is not empty; remove it yourself if you do not need it."
            fi
        fi
    done
    echo "Removed."
}

if [[ ${1:-} == --remove ]]; then
    remove
    exit 0
elif [[ $# -gt 0 ]]; then
    echo "Usage: sudo $0 [--remove]" >&2
    exit 1
fi

getent group "$GROUP" >/dev/null || groupadd --system "$GROUP"
usermod -aG "$GROUP" "$SUDO_USER"

cat >"$UNIT" <<UNITEOF
[Unit]
Description=hlab daemon (development)
After=network-online.target local-fs.target nss-lookup.target systemd-resolved.service
Wants=network-online.target

[Service]
Type=notify
KillMode=mixed
# No start limit: a systemd reload drops the extension hlabd asks for; hlabd's own steps have deadlines.
TimeoutStartSec=infinity
TimeoutStopSec=180
ExecStart=$REPO/bin/hlabd
UNITEOF
systemctl daemon-reload

mkdir -p "$(dirname "$POLKIT")"
cat >"$POLKIT" <<'POLEOF'
polkit.addRule(function(action, subject) {
    if (action.id == "org.freedesktop.systemd1.manage-units" &&
        action.lookup("unit") == "hlabd-dev.service" &&
        (action.lookup("verb") == "start" || action.lookup("verb") == "stop" ||
         action.lookup("verb") == "restart") &&
        subject.isInGroup("hlab-dev")) {
        return polkit.Result.YES;
    }
});
POLEOF
chmod 0644 "$POLKIT"

install -d -o root -g "$GROUP" -m 2775 /etc/hlab-dev
install -d -o root -g "$GROUP" -m 0750 /var/lib/hlab-dev /var/log/hlab-dev

cat >"$TMPFILES" <<TMPEOF
d /run/hlab-dev 0750 root $GROUP -
d /run/hlab-dev/mnt 0770 root $GROUP -
TMPEOF
systemd-tmpfiles --create "$TMPFILES"

# sudo-rs (Ubuntu 26.04) rejects argument wildcards, so sudoers allows one
# root-owned wrapper without arguments and the wrapper checks them.
install -d -o root -g root -m 0755 "$(dirname "$WRAPPER")"
cat >"$WRAPPER" <<'WRAPEOF'
#!/bin/sh
# Usage: hlab-dev-mount mount <options> <unc> <name> | umount <name>
# Mounts cifs only, below /run/hlab-dev/mnt.
set -eu
MNT=/run/hlab-dev/mnt
name_ok() {
    case "$1" in
        ""|.*|*/*) echo "hlab-dev-mount: invalid name" >&2; exit 2 ;;
    esac
}
case "${1:-}" in
    mount)
        [ $# -eq 4 ] || { echo "usage: mount <options> <unc> <name>" >&2; exit 2; }
        name_ok "$4"
        exec /usr/bin/mount -t cifs -o "$2" "$3" "$MNT/$4"
        ;;
    umount)
        [ $# -eq 2 ] || { echo "usage: umount <name>" >&2; exit 2; }
        name_ok "$2"
        exec /usr/bin/umount "$MNT/$2"
        ;;
    *)
        echo "usage: mount <options> <unc> <name> | umount <name>" >&2
        exit 2
        ;;
esac
WRAPEOF
chmod 0755 "$WRAPPER"

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
cat >"$tmp" <<SUDEOF
%$GROUP ALL=(root) NOPASSWD: $WRAPPER
SUDEOF
chmod 0440 "$tmp"
visudo -cf "$tmp" >/dev/null
install -m 0440 -o root -g root "$tmp" "$SUDOERS"

echo "Done. Log out and in again so that $SUDO_USER is in the group $GROUP."
