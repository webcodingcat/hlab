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

Install the packages and the `task` link (Arch installs Task as
`go-task`), then the Ansible collection, which pacman does not carry (not
the full `ansible` package):

<!-- tm: cachyos -->
```
sudo pacman -Syu --needed --noconfirm qemu-system-x86 qemu-img gtk4 webkitgtk-6.0 libx11 polkit base-devel go nodejs npm go-task golangci-lint github-cli hcloud opentofu ansible-core python-hcloud rsync borg smbclient cifs-utils lftp git
sudo ln -sf /usr/bin/go-task /usr/local/bin/task
ansible-galaxy collection install "hetzner.hcloud:>=7.2.0,<8.0.0"
```

For the `.deb` (`task package:deb`) also install `podman`; the build runs in
a `debian:13` container, so the host needs no Debian tools. The image is
built at the first run and needs internet access.

Ansible runs natively on Linux, with no WSL2 distribution. `/dev/kvm` should be usable; without it the cloud still starts, but
the VMs run in slow emulation. Then
build as in [Build and test](build-and-test.md#build).

Clone the repository:

```
git clone https://github.com/webcodingcat/hlab.git
cd hlab
```

Build, install Playwright's Chromium (after the build: without
`ui/frontend/node_modules`, `npx` fetches another Playwright version,
whose browser build the tests do not find; `--with-deps` is for apt
systems only) and, once per machine, run the development setup from your
own account with `sudo`:

<!-- tm: cachyos -->
```
task build
(cd ui/frontend && npx playwright install chromium)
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

### Kubuntu 26.04, Ubuntu 26.04, Linux Mint 27 and Debian 13

A second Linux development machine for the full `task e2e` run is a
Kubuntu 26.04 VM in Hyper-V beside the first one (nested virtualization on,
16 GB RAM, 100 GB disk). Ubuntu 26.04, Linux Mint 27 and Debian 13
(Xfce) work the same way; the blocks below marked for several systems are
the same on all of them. Debian's install has no `curl` or `git`: the first block installs them.

Many tools in Ubuntu's archive are too old or missing, so most come from
their makers. The commands install the newest version of each series; the
versions named are minimums, and newer ones of the same major version work.
Run the blocks in this order in a terminal.

Debian 13 only, first, `curl` and what the downloads below need:

<!-- tm: debian-13 -->
```
sudo apt-get update
sudo apt-get install -y curl git xz-utils ca-certificates gnupg
```

From apt, with `curl`, which the other blocks need
(`build-essential` because the tray is built with cgo; the `podman` of
these systems is recent enough):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
sudo apt-get update
sudo apt-get install -y curl build-essential pkg-config git qemu-system-x86 qemu-utils libgtk-4-dev libwebkitgtk-6.0-dev rsync borgbackup smbclient cifs-utils lftp podman
```

Go 1.27 (apt has 1.26):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
GOVER=$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -1)
curl -fsSLO "https://go.dev/dl/${GOVER}.linux-amd64.tar.gz"
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "${GOVER}.linux-amd64.tar.gz"
rm "${GOVER}.linux-amd64.tar.gz"
```

Node.js 24 (apt has 22):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
NODETAR=$(curl -fsSL https://nodejs.org/dist/latest-v24.x/SHASUMS256.txt | grep -o 'node-v[0-9.]*-linux-x64.tar.xz' | head -1)
curl -fsSLO "https://nodejs.org/dist/latest-v24.x/${NODETAR}"
sudo rm -rf /usr/local/lib/nodejs
sudo mkdir -p /usr/local/lib/nodejs
sudo tar -C /usr/local/lib/nodejs --strip-components=1 -xJf "${NODETAR}"
rm "${NODETAR}"
```

The PATH for both, for the tools Go installs below and for uv (the line
goes into `~/.profile` too, so that a login shell finds it; the last line
is for the terminal you are in):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
echo 'export PATH="/usr/local/go/bin:$HOME/go/bin:/usr/local/lib/nodejs/bin:$HOME/.local/bin:$PATH"' | tee -a ~/.bashrc >> ~/.profile
export PATH="/usr/local/go/bin:$HOME/go/bin:/usr/local/lib/nodejs/bin:$HOME/.local/bin:$PATH"
```

Task 3 (the binary is `task`):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
curl -fsSL https://taskfile.dev/install.sh | sudo sh -s -- -d -b /usr/local/bin
```

golangci-lint 2:

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s -- -b "$(go env GOPATH)/bin"
```

gh, from the apt repository of cli.github.com (Ubuntu's 2.46 is too old):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
sudo mkdir -p -m 755 /etc/apt/keyrings
curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg | sudo tee /etc/apt/keyrings/githubcli-archive-keyring.gpg > /dev/null
sudo chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" | sudo tee /etc/apt/sources.list.d/github-cli.list > /dev/null
sudo apt-get update
sudo apt-get install -y gh
```

hcloud 1.70.2 or newer (apt has 1.39):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
curl -fsSL https://github.com/hetznercloud/cli/releases/latest/download/hcloud-linux-amd64.tar.gz | sudo tar -xz -C /usr/local/bin hcloud
```

OpenTofu 1.13, from its install script as a `.deb`:

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
curl --proto '=https' --tlsv1.2 -fsSL https://get.opentofu.org/install-opentofu.sh -o install-opentofu.sh
chmod +x install-opentofu.sh
./install-opentofu.sh --install-method deb
rm -f install-opentofu.sh
```

uv, then ansible-core and the collection (the same two commands as in the
WSL2 paragraph above):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
curl -LsSf https://astral.sh/uv/install.sh | sh
uv tool install "ansible-core>=2.22.0,<3" --with "hcloud>=2.27.0,<3"
ansible-galaxy collection install "hetzner.hcloud:>=7.2.0,<8.0.0"
```

Check the tools:

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
go version; node --version; task --version; golangci-lint --version; gh --version | head -1; hcloud version; tofu version | head -1; ansible --version | head -1; podman --version
```

`ansible --version` may first print a CryptographyDeprecationWarning about
DSA; it is harmless.

Then clone:

```
git clone https://github.com/webcodingcat/hlab.git
cd hlab
```

Build, install Playwright's Chromium and set up the dev service
(Chromium only after `task build` or `task frontend:install`, as in
the CachyOS section above):

<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 debian-13 -->
```
task build
(cd ui/frontend && npx playwright install --with-deps chromium)
sudo scripts/dev-setup.sh
```

Then log in again so that your account is in the group the script made.
The full `task e2e` run is for the person who owns the machine; it needs
the dev setup and a usable `/dev/kvm`.

## The Linux VMs on a Linux test machine

`task tm:linux:create` builds the development VM of one Linux system from
nothing, without anyone at the keyboard, and `task tm:linux:e2e` runs the
end-to-end suite in them ([Build and test](build-and-test.md#linux-run-on-the-test-machine)).
The systems are `cachyos`, `kubuntu-26.04`, `ubuntu-26.04`, `debian-13` and
`mint-27`:

```
task tm:linux:create -- debian-13
```

The VM installs the system unattended from its ISO (the command downloads
it into `~/vm/media` and checks its sum; Debian boots its netboot
installer), runs the blocks of the sections above that are marked for the
system (the lines `<!-- tm: ... -->`), checks out the repository's `HEAD`
and builds it, fills the image cache from the host's dev service data
where it can, starts the dev service and the cloud once, and shuts the VM
down. A system took 15 to 35 minutes. The VM lives in `~/vm/linux/<system>`
(`HLAB_TM_LINUX_VMS` for another folder); `stages.log` there has the time of
each stage and ends with `ready: <folder>`. Exit codes: 0 ready, 1 a stage
failed, 2 refused.

What it needs: the host packages `qemu-system-x86`, `qemu-img`, `xorriso`,
`socat`, `openssh`, `git` and `go`, a usable `/dev/kvm`, internet access,
and per VM 24 GB of memory and 8 threads (`tm:linux:e2e` runs two at a
time; the disk is a sparse 1 TB file that grows as it is used). A
test machine of your own is a CachyOS PC with these packages and
`sudo` without a password, which the seeding of the image cache uses. It
refuses, writing nothing, when a host tool is missing, when the VM folder
already has a disk, when `hlabd-dev` or the Windows VM runs on the host, or
when the SSH port of the system (2241 to 2245, in the order above) is in
use. The guest user and its key are kept in the VM folder; do not copy it
elsewhere.

## The desktop VMs for the tray check

`task tm:linux:tray` ([Release checks](release-checks.md#the-tray-check-lui-04-dui-01-to-dui-04))
needs a fresh desktop VM of each system, with no development tools, as a
user's machine. It builds them itself, the first time, and keeps them: per
system one installed base in `~/vm/linux-desktop/<system>`
(`HLAB_TM_DESKTOP_VMS` for another folder). Each base is the system
installed unattended from its ISO as for the development VMs, with 10 GB
of memory, 4 threads and a sparse 120 GiB disk (the disk file grows as it
is used), the screen lock and the first-login screens switched off, and a
1280x800 screen. `stages.log` in the folder ends with `base: <folder>`
when it is complete. Building the five bases once took about 35 minutes;
a run is then about 450 s.

Every run starts a new VM on a throw-away overlay of the base, in
`~/vm/linux-desktop/run/<system>`; the run VMs of the last run stay, shut
down, until the next run. To build the bases again, after a system or the
installer scripts changed:

```
task -x tm:linux:tray -- --rebuild
```

The host needs what the development VMs need (see above), and also `go`,
`task`, `podman` and `tar`, to build the packages. The run uses SSH ports
2251 to 2255. The desktop VMs live beside the development VMs on disk
(`~/vm/linux-desktop` and `~/vm/linux`), but a run needs those shut down:
it refuses when `hlabd-dev` runs or when any QEMU VM other than its own
`hlab-desktop-*` VMs runs. Two VMs run at a time, 10 GB each.

## The Windows VM on a Linux test machine

A Linux machine with KVM can run the Windows end-to-end tests in a
Windows 11 VM of its own. `task tm:windows:create` builds that VM from
nothing, without anyone at the keyboard:

```
HLAB_WINDOWS_ISO=/path/to/Win11_x64.iso task tm:windows:create
```

Instead of the variable you can put `HLAB_WINDOWS_ISO=/path/to/Win11_x64.iso`
into `.env` (the line is listed in `.env.example`). The task reads `.env`;
the environment wins.

What it needs:

- A Windows 11 ISO that contains Pro. The licence and the activation are
  yours; the setup does not activate Windows.
- The host packages `qemu-system-x86`, `swtpm`, `edk2-ovmf`,
  `virt-firmware` (for `virt-fw-vars`), `xorriso`, `socat`, `openssh` and
  `git`. The command refuses, and writes nothing, when one is missing, when
  the ISO is not a file, when the VM folder already has a disk, when
  another QEMU VM or `hlabd-dev` runs on the host, or when port 2222 is
  in use.
- 48 GB of free memory for the guest, 12 host threads (6 cores with 2
  threads, pinned) and room on the disk: the VM grows to roughly 110 GB.

The VM lives in `~/vm/windows11` (set `HLAB_TM_WINDOWS_VM` for another
folder). The command installs Windows unattended, enables Hyper-V,
installs the tools and WSL2 with Ubuntu 24.04, restarts, checks out the
repository's `HEAD` and builds it, registers the dev service, starts and
stops the cloud once, and shuts the VM down. It takes about 50 to 56
minutes. The time of each stage goes to `stages.log` in the VM folder; the
last line of a good run is `ready: <folder>`. Exit codes: 0 ready, 1 a
stage failed, 2 refused.

The guest user is `hlab`. Its password is generated and kept in
`password.txt` in the VM folder, next to the SSH key `id_ed25519` the
host uses (the guest listens on `127.0.0.1:2222`, its screen on VNC
`127.0.0.1:5901`). Do not copy the folder anywhere else.

Next, run the tests in it: [Windows run on the test machine](build-and-test.md#windows-run-on-the-test-machine).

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
