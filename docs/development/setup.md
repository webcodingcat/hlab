# Developer setup

How to build HLab from source, register its development service and run
it from your working copy. Users install HLab with the setup program that
`task installer` builds (see [Build and test](build-and-test.md#installers)).
Before a release, the installers are checked in two Hyper-V test VMs,
which `scripts\release-check-vm.ps1` and
`scripts\release-check-dev-tools.ps1` set up; see
[Release checks](release-checks.md).
CI, the OpenAPI pins and publishing a release are described in
[Releasing](releasing.md). For a Linux system the packages do not serve, see
[Building from source](building-from-source.md).

## Tools

The versions here are minimums; newer ones of the same major version work
too, and CI uses the newest of that major version. A newer Node.js also
works for development. The tools only have to be on the `PATH`: unpacked archives in a
folder of your own do as well as an installation.

On the Windows host:

- Windows 11 Pro, Enterprise or Education (or Windows Server 2022/2025 with
  Desktop Experience), x64, hardware virtualization on, Hyper-V and its
  PowerShell module enabled, your account in "Hyper-V Administrators".
- Go 1.27.4, Node.js 24 LTS, Task v3.54.0, golangci-lint v2.15.0.
- WiX Toolset 7 (`dotnet tool install --global wix --version "7.*"`)
  and Wails v3.1.0
  (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`).
- For the installers: WiX v7 needs its license (the Open Source
  Maintenance Fee EULA) accepted once per user, then its util and
  bootstrapper extensions, in the version `wix --version` prints, in the
  global extension cache:

  ```powershell
  wix eula accept wix7
  wix extension add -g WixToolset.Util.wixext/7.0.1
  wix extension add -g WixToolset.BootstrapperApplications.wixext/7.0.1
  ```
- For the end-to-end tests: hcloud CLI v1.70.2 and OpenTofu 1.13.9 on the
  host, at least 16 GB RAM and 100 GB free disk.

In WSL2 (Ubuntu 24.04 or newer, NAT mode, `dnsTunneling` on): `uv`, then
`uv tool install "ansible-core>=2.22.0,<3" --with "hcloud>=2.27.0,<3"` and
`ansible-galaxy collection install "hetzner.hcloud:>=7.2.0,<8.0.0"`. For the
storage box tests also `rsync`, `borgbackup`, `smbclient` and `lftp`
(`sudo apt install rsync borgbackup smbclient lftp`).

Internet access for image, ISO, package and OpenAPI downloads.

## Linux development machine

This section is for CachyOS or Arch Linux, x86-64. In this version the
programs build and lint on Linux and the cloud starts and stops there with
QEMU/KVM: `hlab cloud start` boots the appliance and the servers as QEMU
processes that `hlabd` owns, joins them to a bridge and a veth pair on the
host, and adds the cloud's names to systemd-resolved. Where Linux differs
from Windows, see [Linux host](../deviations.md#linux-host). The installers need the Windows
host above.

Install the packages: `qemu-system-x86`, `qemu-img`, `gtk4`,
`webkitgtk-6.0`, `libx11`, `polkit`, `base-devel`, `go`, `nodejs`, `npm`,
`go-task`, `golangci-lint`, `github-cli`, `hcloud`, `opentofu`,
`ansible-core`, `python-hcloud`, `rsync`, `borg`, `smbclient`,
`cifs-utils` and `lftp`. Then install the Ansible collection, which pacman
does not carry (not the full `ansible` package):

```
ansible-galaxy collection install "hetzner.hcloud:>=7.2.0,<8.0.0"
```

For the `.deb` (`task package:deb`) also install `podman`; the build runs in
a `debian:13` container, so the host needs no Debian tools. The image is
built at the first run and needs internet access.

Ansible runs natively on Linux, with no WSL2 distribution. `/dev/kvm` should be usable; without it the cloud still starts, but
the VMs run in slow emulation. Arch
installs Task as `go-task`; put a link `task` on the `PATH`. Then build
as in [Build and test](build-and-test.md#build).

Once per machine, run the development setup from your own account with
`sudo`:

```
sudo scripts/dev-setup.sh
```

It writes

- the system group `hlab-dev` and adds your account to it,
- the unit `/etc/systemd/system/hlabd-dev.service`, which runs
  `bin/hlabd` of this working copy,
- a polkit rule that lets the group start, stop and restart that unit
  without a password,
- the folders `/etc/hlab-dev`, `/var/lib/hlab-dev` and `/var/log/hlab-dev`
  and, through tmpfiles, `/run/hlab-dev` with `mnt/` below it,
- the wrapper `/usr/local/libexec/hlab-dev-mount` and a sudoers rule that
  lets the group run only that wrapper, which mounts SMB (cifs) shares and
  unmounts them below `/run/hlab-dev/mnt` (Ubuntu 26.04's `sudo-rs` refuses
  wildcards in sudoers arguments, so the wrapper checks the arguments).

Log out and in again so that your account is in the group. After that
`bin/hlab cloud start` and `bin/hlab cloud stop` work without `sudo`; the
first start downloads the Debian image of the appliance and can take
several minutes. A start with something missing (QEMU,
`/dev/net/tun`, bridge VLAN filtering or nftables for bridges in the
kernel, a host address or route inside the public range, or the other
profile's cloud running) is refused with one line per item. To remove
everything it wrote, unmounting what is mounted, run
`sudo scripts/dev-setup.sh --remove`; a folder that is not empty stays and
is named.

A machine set up with an older version of the script must run it again to
get the wrapper.

**Security:** as on Windows, the unit runs a program from a folder your
account can write to, with root rights. Do this on a development machine
only.

### Kubuntu 26.04

A second Linux development machine for the full `task e2e` run is a
Kubuntu 26.04 VM in Hyper-V beside the first one (nested virtualization on,
16 GB RAM, 100 GB disk). Many tools in Ubuntu's archive are too old or
missing, so take them as follows. Versions are minimums; newer ones of the
same major version work.

| Tool | Source |
| --- | --- |
| Go 1.27 | tarball from https://go.dev/dl/, unpacked to `/usr/local/go` (apt has 1.26) |
| Node.js 24 | tarball from https://nodejs.org/dist/latest-v24.x/ (apt has 22) |
| Task 3 | the `.deb` of the GitHub release or taskfile.dev's apt repository; the binary is `task` |
| golangci-lint 2 | its install script or the `.deb` of the GitHub release |
| gh | the apt repository of cli.github.com (Ubuntu's 2.46 is too old) |
| hcloud 1.70.2 or newer | the release tarball of github.com/hetznercloud/cli (apt has 1.39) |
| OpenTofu 1.13 | the apt repository or install script of opentofu.org |
| uv, then ansible-core and the collection | `curl -LsSf https://astral.sh/uv/install.sh \| sh`, then the two commands of the WSL2 paragraph above |
| Playwright's Chromium | `npx playwright install --with-deps chromium` in `ui/frontend` (needs `sudo`) |

From apt: `build-essential` (the tray is built with cgo), `pkg-config`,
`git`, `qemu-system-x86`, `qemu-utils`, `libgtk-4-dev`,
`libwebkitgtk-6.0-dev`, `rsync`, `borgbackup`, `smbclient`, `cifs-utils`,
`lftp` and `podman`. Then run `sudo scripts/dev-setup.sh` as above and
log in again. The full `task e2e` run is for the person who owns the
machine; it needs the dev setup and a usable `/dev/kvm`.

## Build

Clone the repository and build, in a normal terminal in its root:

```powershell
task build
```

The programs land in `bin\`; [Build and test](build-and-test.md#build)
says what the build produces.

## Register the development service

hlabd runs as a Windows service under LocalSystem, because it creates
virtual switches, host routes, NAT and DNS rules. Register it once per
machine, after the first build, in an administrator PowerShell in the
repository:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\dev-setup.ps1
```

A fresh Windows does not run script files under its default execution
policy; `-ExecutionPolicy Bypass` lifts that for this one call only and
changes no setting.

The script runs `bin\hlabd.exe install --dev`, which

- registers the service `hlab-dev` (manual start, LocalSystem) running
  `bin\hlabd.exe` of this working copy,
- lets interactive users query, start and stop it, but not change it,
- creates `%ProgramData%\hlab-dev` with an empty `settings.toml` that
  interactive users may edit.

It also removes an older development service named `hlab` if that one
runs this working copy's `bin\hlabd.exe`.

From then on you build, start, stop and test without elevated rights.
`task build` replaces `bin\hlabd.exe`; stop the cloud before building so the
file is not in use.

**Security:** the service runs a program from a folder your account can
write to, with system rights. Any process of your account can therefore act
with system rights through it. Do this on a development machine only.

To remove it, run `bin\hlabd.exe uninstall-cleanup` in an administrator
terminal. It does for the dev profile what uninstalling the release does
for `hlab`: it stops and deletes the service `hlab-dev`, restores the IPv4
forwarding of the WSL adapter, removes the HLab CA from the trust stores,
removes the host routes, NAT, DNS and firewall rules tagged `hlab-dev`,
deletes the VMs `hlab-dev-appliance` and `hlab-dev-server-<n>` and the
switch `hlab-dev`, and deletes `%ProgramData%\hlab-dev`. `--keep-data`
keeps the data folder. It prints a `note:` line for what it skipped (for
example the CA in WSL with no interactive user, that is nobody at the
console and none or several active Remote Desktop sessions) and exits
non-zero naming each object it could not remove.

## Profiles

Every binary is built for one profile, set at link time in
`internal/profile`. `task build` builds `dev`; a release build uses
`release`.

| | `release` | `dev` |
|---|---|---|
| Service | `hlab` | `hlab-dev` |
| Management pipe | `\\.\pipe\hlab` | `\\.\pipe\hlab-dev` |
| Data folder | `%ProgramData%\hlab` | `%ProgramData%\hlab-dev` |
| Catalogs | `%ProgramFiles%\hlab\catalog` | `catalog\` of the working copy |
| Switch, VM prefix, NAT, NRPT and firewall tag | `hlab` | `hlab-dev` |

Both profiles may be installed side by side, but they share the public
range and `api.hetzner.internal`, so only one cloud runs at a time: each
refuses to start while the other one runs.

## Optional: access to the real Hetzner API

`task catalog` reads the real API. Create an hcloud context named `HLab`
with a read-only token (`hcloud context create HLab`), or set
`HLAB_HCLOUD_CONTEXT` to the name of another context. Without hcloud or the
context, `task catalog` asks for a token and uses it for that run only.
The storage box types come from `https://api.hetzner.com/v1`; with the
context, hcloud fetches them itself
(`hcloud --context <name> --endpoint https://api.hetzner.com/v1 api /storage_box_types`),
so the context's own `hetzner-endpoint` setting does not matter.

Next: [Build and test](build-and-test.md).
