#!/usr/bin/env bash
# Builds the Arch package of hlab inside the archlinux:base-devel container
# of the CI and release jobs. Run as root from the repository root:
#   scripts/ci-arch-package.sh <version>
# It installs the build tools, then runs `task package:arch VERSION=<version>` as
# the unprivileged user builder (makepkg refuses to run as root). The Go and
# npm caches live under the workspace. The package lands in bin/.
set -euo pipefail

version=${1:?usage: ci-arch-package.sh <version>}

pacman -Syu --noconfirm --needed git go nodejs npm go-task gtk4 webkitgtk-6.0 libx11

# The Arch package installs the binary as go-task; the Taskfile calls task.
ln -sf /usr/bin/go-task /usr/bin/task

id builder >/dev/null 2>&1 || useradd --create-home builder
workspace=$(pwd)
git config --system --add safe.directory "$workspace"
mkdir -p "$workspace/.ci-cache/go" "$workspace/.ci-cache/gomod" "$workspace/.ci-cache/npm" "$workspace/bin"
chown -R builder: "$workspace"

run_as_builder() { runuser -u builder -- env \
  "GOCACHE=$workspace/.ci-cache/go" \
  "GOMODCACHE=$workspace/.ci-cache/gomod" \
  "npm_config_cache=$workspace/.ci-cache/npm" \
  "$@"; }

cd "$workspace"
run_as_builder task package:arch "VERSION=$version"
ls -l bin/hlab-*.pkg.tar.zst
