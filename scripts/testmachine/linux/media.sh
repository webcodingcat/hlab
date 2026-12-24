#!/usr/bin/env bash
# media.sh <system>: makes sure the installation medium of <system> is in $HLAB_TM_MEDIA (default $HOME/vm/media)
# and prints its path: the ISO file, or for debian-13 the folder with the installer's linux and initrd.gz.
# A file is accepted when its SHA-256 equals the pin below and, when the published sum file can be read, that
# sum too. Ubuntu, Kubuntu and Mint are pinned by file name with a fallback host. CachyOS snapshots are pruned
# without an archive: the pin is name and sum, and a snapshot neither cached nor downloadable stops the run.
# Debian's netboot installer changes with every point release: it is taken from `current` with its published
# SHA256SUMS at run time and cached by its sum.
set -Eeuo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/systems.sh"
M=${HLAB_TM_MEDIA:-$HOME/vm/media}
sys=${1:-}
_tm_row "$sys" >/dev/null || { echo "usage: media.sh <system> (one of: $TM_SYSTEMS)" >&2; exit 2; }
mkdir -p "$M"
msg() { echo "media: $*" >&2; }
sha() { sha256sum "$1" | cut -d' ' -f1; }
# published <sums url...> <file name>: the sum listed for the file, from the first readable sum file
published() {
  local n=${*: -1} u s
  for u in "${@:1:$#-1}"; do
    s=$(curl -fsSL --max-time 60 "$u" 2>/dev/null | awk -v n="$n" '{x=$2; sub(/^\*/,"",x); if (NF==1 || x==n) {print $1; exit}}') || s=
    [ -n "$s" ] && { echo "$s"; return; }
  done
}
# iso <file> <pinned sum> "<sum urls>" "<file urls>"
iso() {
  local f=$1 pin=$2 u pub p=$M/$1
  if [ -f "$p" ] && [ "$(sha "$p")" = "$pin" ]; then echo "$p"; return; fi
  pub=$(published $3 "$f")
  [ -z "$pub" ] || [ "$pub" = "$pin" ] || { msg "$f: the published sum $pub differs from the pin; update the pin of $f in scripts/testmachine/linux/media.sh"; exit 1; }
  for u in $4; do
    msg "downloading $u"
    timeout 3h curl -fL -C - --retry 3 --speed-limit 200000 --speed-time 120 -o "$p.part" "$u" || true
    if [ -f "$p.part" ] && [ "$(sha "$p.part")" = "$pin" ]; then mv "$p.part" "$p"; echo "$p"; return; fi
    rm -f "$p.part"
  done
  msg "$f is neither cached nor downloadable with the pinned sum; update the pin of $f in scripts/testmachine/linux/media.sh"
  exit 1
}
debian() {
  local base=https://deb.debian.org/debian/dists/trixie/main/installer-amd64/current/images sums=$M/.debian-13-SHA256SUMS d lin ini
  curl -fsSL --max-time 120 "$base/SHA256SUMS" -o "$sums" || { msg "cannot read $base/SHA256SUMS"; exit 1; }
  lin=$(awk '$2=="./netboot/debian-installer/amd64/linux"{print $1}' "$sums")
  ini=$(awk '$2=="./netboot/debian-installer/amd64/initrd.gz"{print $1}' "$sums")
  [ -n "$lin" ] && [ -n "$ini" ] || { msg "$base/SHA256SUMS lists no netboot installer"; exit 1; }
  d=$M/debian-13-netboot-${ini:0:16}
  if [ -f "$d/linux" ] && [ -f "$d/initrd.gz" ] && [ "$(sha "$d/linux")" = "$lin" ] && [ "$(sha "$d/initrd.gz")" = "$ini" ]; then echo "$d"; return; fi
  rm -rf "$d.part"; mkdir -p "$d.part"
  curl -fsSL --max-time 600 "$base/netboot/debian-installer/amd64/linux" -o "$d.part/linux"
  curl -fsSL --max-time 600 "$base/netboot/debian-installer/amd64/initrd.gz" -o "$d.part/initrd.gz"
  [ "$(sha "$d.part/linux")" = "$lin" ] && [ "$(sha "$d.part/initrd.gz")" = "$ini" ] || { msg "the downloaded installer does not match $base/SHA256SUMS"; exit 1; }
  rm -rf "$d"; mv "$d.part" "$d"; echo "$d"
}

case $sys in
  ubuntu-26.04) iso ubuntu-26.04.1-desktop-amd64.iso 601e30fbf5d97759367c632e2c33630665039b7e2158fd068403da3ccf1bda1f \
    "https://releases.ubuntu.com/26.04/SHA256SUMS https://old-releases.ubuntu.com/releases/26.04.1/SHA256SUMS" \
    "https://releases.ubuntu.com/26.04/ubuntu-26.04.1-desktop-amd64.iso https://old-releases.ubuntu.com/releases/26.04.1/ubuntu-26.04.1-desktop-amd64.iso" ;;
  kubuntu-26.04) iso kubuntu-26.04.1-desktop-amd64.iso 831e4d4bb85098339ba43d3502cd6619b27e76daf37246a084cd68a6413090b8 \
    "https://cdimage.ubuntu.com/kubuntu/releases/26.04/release/SHA256SUMS https://cdimage.ubuntu.com/kubuntu/releases/26.04.1/release/SHA256SUMS" \
    "https://cdimage.ubuntu.com/kubuntu/releases/26.04/release/kubuntu-26.04.1-desktop-amd64.iso https://cdimage.ubuntu.com/kubuntu/releases/26.04.1/release/kubuntu-26.04.1-desktop-amd64.iso" ;;
  mint-27) iso linuxmint-27-cinnamon-64bit.iso ec7a7bf20016d2fcc571f3ab677a153086d190c2a956fd15d85e822f48aabbec \
    "https://mirrors.edge.kernel.org/linuxmint/stable/27/sha256sum.txt https://mirror.csclub.uwaterloo.ca/linuxmint/stable/27/sha256sum.txt" \
    "https://mirrors.edge.kernel.org/linuxmint/stable/27/linuxmint-27-cinnamon-64bit.iso https://mirror.csclub.uwaterloo.ca/linuxmint/stable/27/linuxmint-27-cinnamon-64bit.iso" ;;
  cachyos) iso cachyos-desktop-linux-261123.iso bb9d4c4091ef6445e78f1a67052d9d3f22bdff2608f3b2e226bac99bb0b708ec \
    "https://mirror.cachyos.org/ISO/desktop/261123/cachyos-desktop-linux-261123.iso.sha256 https://cdn77.cachyos.org/ISO/desktop/261123/cachyos-desktop-linux-261123.iso.sha256" \
    "https://mirror.cachyos.org/ISO/desktop/261123/cachyos-desktop-linux-261123.iso https://cdn77.cachyos.org/ISO/desktop/261123/cachyos-desktop-linux-261123.iso" ;;
  debian-13) debian ;;
esac
