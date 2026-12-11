#!/bin/sh
# Registers the dev service hlab-dev (systemd unit and polkit action) for
# bin/hlabd of this working copy. Run once as root: sudo scripts/dev-setup.sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
    echo "dev-setup: run as root: sudo scripts/dev-setup.sh" >&2
    exit 1
fi
root=$(cd "$(dirname "$0")/.." && pwd)
if [ ! -x "$root/bin/hlabd" ]; then
    echo "dev-setup: bin/hlabd is missing; run 'task build' first as your user" >&2
    exit 1
fi
"$root/bin/hlabd" install --dev
echo "dev-setup: wrote /etc/systemd/system/hlab-dev.service and the polkit action io.github.webcodingcat.hlab-dev.service"
if ! command -v task >/dev/null 2>&1; then
    if gt=$(command -v go-task); then
        ln -s "$gt" /usr/local/bin/task
        echo "dev-setup: linked $gt as /usr/local/bin/task"
    fi
fi
echo "dev-setup: done"
