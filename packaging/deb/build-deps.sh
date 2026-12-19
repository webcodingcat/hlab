#!/bin/sh
# The apt packages the .deb build needs on Debian 13 (the tray is built with
# cgo against GTK 4 and WebKitGTK). Used by the Containerfile and the CI job;
# run as root.
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends \
    ca-certificates dpkg-dev gcc libc6-dev libgtk-4-dev libwebkitgtk-6.0-dev pkg-config
