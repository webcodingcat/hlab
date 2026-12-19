#!/usr/bin/env bash
# Builds the .deb of hlab inside the debian:13 container of the CI and
# release jobs. Run as root from the repository root, after Go and Node.js
# are set up by the workflow:
#   scripts/ci-deb-package.sh <version>
# It installs the build packages, builds the frontend and runs the packager
# in this system. The package lands in bin/.
set -euo pipefail

version=${1:?usage: ci-deb-package.sh <version>}

apt-get update
apt-get install -y --no-install-recommends git curl zstd
packaging/deb/build-deps.sh

(cd ui/frontend && npm ci && npm run build)
go run ./tools/package -format deb -here "$version"
ls -l bin/hlab_*_amd64.deb
