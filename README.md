<p align="center">
  <img src="docs/images/banner.svg" alt="HLab: Hetzner-compatible cloud on Hyper-V and QEMU" width="720">
</p>

<p align="center">
  <a href="https://github.com/webcodingcat/hlab/actions/workflows/ci.yml"><img src="https://github.com/webcodingcat/hlab/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8" alt="Go 1.27">
  <img src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux-0078D4" alt="Platform: Windows and Linux">
</p>

<p align="center">
  <a href="docs/guide.md">Guide</a> ·
  <a href="docs/commands.md">Commands</a> ·
  <a href="docs/configuration.md">Configuration</a> ·
  <a href="docs/deviations.md">Deviations</a> ·
  <a href="docs/development/setup.md">Development</a>
</p>

HLab is a local Hetzner Cloud on Hyper-V under Windows and on QEMU/KVM
under Linux (Arch Linux, CachyOS, Debian, Ubuntu). Unmodified
Hetzner clients (hcloud CLI, OpenTofu provider hetznercloud/hcloud,
Ansible collection hetzner.hcloud) talk to it as if it were the real API,
and the servers they create are real VMs (Hyper-V or QEMU) you can reach
with SSH from the host and, on Windows, from WSL2. Use it to try out a Hetzner setup on your own
machine before you run it at Hetzner.

HLab offers projects and API tokens, SSH keys, servers with snapshots,
backups, rescue system and ISOs, volumes, placement groups, private
networks, primary and floating IPs, firewalls, DNS zones with reverse DNS,
load balancers and certificates, and storage boxes with subaccounts and
snapshots that you reach with SFTP, scp, rsync, BorgBackup, SMB, WebDAV
and FTP. Other parts of the Hetzner API answer
`not_found`; what else differs is in [Known deviations](docs/deviations.md).
A [tray program](#the-tray-program) starts and stops the cloud and manages
projects, tokens, every resource of a project, server types and settings.
With [fault injection](docs/guide.md#fault-injection) you make a project's
API answer with errors or rate limits, crash or freeze a server, cut,
thin out or delay its network, take away or slow down a disk, or make a
storage box unreachable, to test how your setup copes.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/projects-dark.png">
    <img src="docs/images/projects-light.png" alt="The HLab window with the project list" width="420">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/tokens-dark.png">
    <img src="docs/images/tokens-light.png" alt="The API tokens of a project in the HLab window" width="420">
  </picture>
</p>

## Prerequisites

HLab runs on Windows or on Linux; you need one of the two.

**On Windows**

- Windows 11 Pro, Enterprise or Education (or Windows Server 2022/2025 with
  Desktop Experience), x64, with hardware virtualization on.
- Hyper-V and its PowerShell module enabled.
- For access from WSL2: WSL2 in NAT networking mode with `dnsTunneling`
  on, which are the defaults (see [WSL2](#wsl2)).

**On Linux**

- x86-64 with systemd. The packages are made for Arch Linux and CachyOS
  (`.pkg.tar.zst`) and for Debian 13 and Ubuntu 26.04 (`.deb`). Their
  installation pulls in the components below.
- `/dev/kvm` should be usable; without it the servers run in slow
  emulation.
- A desktop that shows tray icons for the tray program. Checked by an
  automated run on the test machine (the package installed in a fresh VM,
  then icon, menu, window, console and group notice operated): CachyOS with
  KDE Plasma, Kubuntu 26.04 with KDE Plasma, Ubuntu 26.04 with GNOME,
  Debian 13 with Xfce and Linux Mint 27 with Cinnamon. On a desktop without tray icons the
  tray program still works through its window (see
  [The tray program](#the-tray-program)).

| Component | Needed | Checked with |
| --- | --- | --- |
| QEMU | 9.0 (the cloud refuses to start with an older one and names both versions) | 10.0 (Debian 13), 10.2 (Ubuntu 26.04) |
| GTK 4 | 4.14 | 4.18 (Debian 13), 4.22 (Ubuntu 26.04) |
| WebKitGTK 6.0 | 2.40, the lowest one tried is 2.50 | 2.54 (Debian 13), 2.52 (Ubuntu 26.04) |
| polkit | 122 | 126 (Debian 13), 127 (Ubuntu 26.04) |
| glibc | 2.34 | 2.41, 2.43 |
| systemd, nftables, kernel | no minimum known | systemd 257, nftables 1.1.3, kernel 6.12 (the lowest checked) |

The `.deb` declares QEMU, GTK 4, WebKitGTK, polkit and the others as
dependencies, so `apt` installs them. The `.deb` is checked by an
installation, a start of the cloud, the HLab CA in the system trust store,
an upgrade, removal and purge on Debian 13 and Ubuntu 26.04. Other Debian-family systems that meet the
versions should work but are not checked; HLab does not refuse a system by
its name. For a system the packages do not serve, see
[Building from source](docs/development/building-from-source.md).

**On both**

- The clients you want to use. HLab is tested with hcloud CLI v1.70.2,
  OpenTofu 1.13.9 with the provider hetznercloud/hcloud 1.70.2, and
  ansible-core 2.22.0 with hcloud-python 2.27.0 and the collection
  hetzner.hcloud 7.2.0. On Windows Ansible runs in WSL2:
  `uv tool install ansible-core==2.22.0 --with hcloud==2.27.0` and
  `ansible-galaxy collection install hetzner.hcloud:==7.2.0`. On Linux it
  runs natively: on Arch-family systems install `ansible-core` and `python-hcloud` with
  pacman; on Debian and Ubuntu install uv
  (`curl -LsSf https://astral.sh/uv/install.sh | sh`) and run the `uv tool
  install` command above. Then install the collection with
  `ansible-galaxy collection install hetzner.hcloud:==7.2.0`.
- Internet access: HLab downloads system images, ISOs and packages when it
  first needs them.
- Free disk space and memory: HLab keeps 50 GB of disk and 4 GB of memory
  free for the host. Creating or starting a server that would use more
  answers `resource_unavailable`; `reserve_disk_gb` and `reserve_ram_mb`
  in [settings.toml](docs/configuration.md#settingstoml) change both.

## Installation

### Windows

Download `hlab-setup-X.Y.Z.exe` and `SHA256SUMS.txt` of a release from
<https://github.com/webcodingcat/hlab/releases> into one folder, and check
the download in PowerShell in that folder (with the version you
downloaded):

```powershell
$line = Select-String -Path SHA256SUMS.txt -Pattern 'hlab-setup-X.Y.Z.exe'
(Get-FileHash hlab-setup-X.Y.Z.exe).Hash -eq $line.Line.Split(' ')[0]
```

`True` means the file is intact; on `False`, download it again.

Run `hlab-setup-X.Y.Z.exe` and confirm the administrator prompt. The
setup program is not signed, so Windows SmartScreen may show "Windows
protected your PC"; choose **More info**, then **Run anyway**.

Setup first checks the [prerequisites](#prerequisites). When something is
missing, it lists each missing item (for example Hyper-V not enabled, or a
restart pending after enabling it) and ends without changing anything;
the list is also in `%TEMP%\hlab-setup-prerequisites.log`. Otherwise it

- installs the WebView2 runtime if it is missing,
- installs the programs into `%ProgramFiles%\hlab` and adds that folder to
  the system `PATH`, so `hlab` works in every terminal opened afterwards,
- registers the service `hlab` (manual start) and creates the data folder
  `%ProgramData%\hlab` with an empty `settings.toml`,
- adds the shortcut "HLab" to the Start menu and the desktop; it opens the
  [tray program](#the-tray-program).

**Launch** on the last page opens the tray program. Neither the service
nor the tray program starts with Windows.

To update, run the setup program of the newer version. Projects, servers
and settings stay. Setup closes the tray program and stops a running
cloud, which stays stopped until you start it again. Setup refuses to
install an older version over a newer one; uninstall first.

### Linux (Arch, CachyOS)

Download `hlab-X.Y.Z-1-x86_64.pkg.tar.zst` and `SHA256SUMS.txt` of a
release from <https://github.com/webcodingcat/hlab/releases> into one
folder, check the package and install it:

```
sha256sum -c --ignore-missing SHA256SUMS.txt
sudo pacman -U hlab-X.Y.Z-1-x86_64.pkg.tar.zst
```

The package installs `hlab`, `hlabd` and `hlab-tray` into `/usr/bin`, the
systemd unit `hlabd.service`, a polkit rule, the catalogs, and the menu
entry "HLab" for the [tray program](#the-tray-program). It creates the
group `hlab` and the folders `/etc/hlab` (settings), `/var/lib/hlab` (state
and data) and `/var/log/hlab` (logs). The service does not start with the
machine; `hlab cloud start` starts it.

Members of the group `hlab` use `hlab`, start and stop the cloud, and use
the tray program without `sudo`. Add your user and log in again; the
change reaches your session only at the next login:

```
sudo usermod -aG hlab $USER
```

Until you have done that, `hlab` says so instead of a bare error, and the
tray program shows the same command in a banner, with the state "Not in
group hlab" in the top bar:

```
hlab: you are not in the group hlab; run `sudo usermod -aG hlab <user>` and log in again
```

To update, install the newer package the same way. A running cloud keeps
using the old version until it is stopped; the next start uses the new
one. Projects, servers and settings stay.

To build the package yourself from a working copy, see
[Arch package](docs/development/build-and-test.md#arch-package).

### Linux (Debian, Ubuntu)

Download `hlab_X.Y.Z-1_amd64.deb` and `SHA256SUMS.txt` of a release from
<https://github.com/webcodingcat/hlab/releases> into one folder, check the
package and install it:

```
sha256sum -c --ignore-missing SHA256SUMS.txt
sudo apt install ./hlab_X.Y.Z-1_amd64.deb
```

`apt` installs the dependencies with it. The package puts the same files in
the same places as the Arch package and creates the group `hlab`; add
yourself to it as shown above and log in again. It also tells `needrestart`
not to restart `hlabd.service`, so an `apt upgrade` does not stop a running
cloud. To update, install the newer `.deb` the same way.

To build the package yourself, see
[Debian package](docs/development/build-and-test.md#debian-package).

To build the setup program yourself from a working copy, see
[Installers](docs/development/build-and-test.md#installers) in the
developer guide.

## First steps

Start the cloud. The first start creates the virtual switch (Windows
only; Linux joins the servers to a bridge) and the
appliance VM and takes a few minutes. The command shows its steps and
returns when the cloud runs:

```
> hlab cloud start
checking the host
opening the state
creating the network
starting the appliance
setting up the host network
starting the API
restoring the servers
starting the management API
the cloud is running
> hlab cloud status
state: running
version: <the installed version>
```

On the first start a step "downloading <name>" shows its progress while
the appliance image downloads.

Create a project and a token for it. `project create` takes a display
name and prints the project's name, which the other commands use. The
token is printed once and cannot be shown again:

```
> hlab project create demo
project demo created
> hlab token create --project demo --name ci
<64-character token>
```

Point hcloud at HLab with three environment variables. On Windows
(PowerShell):

```powershell
$env:HCLOUD_ENDPOINT = "http://api.hetzner.internal/v1"
$env:HETZNER_ENDPOINT = "http://api.hetzner.internal/hetzner/v1"
$env:HCLOUD_TOKEN = "<the token>"
```

On Linux (bash or zsh):

```bash
export HCLOUD_ENDPOINT=http://api.hetzner.internal/v1
export HETZNER_ENDPOINT=http://api.hetzner.internal/hetzner/v1
export HCLOUD_TOKEN=<the token>
```

`HCLOUD_ENDPOINT` is the Cloud API. `HETZNER_ENDPOINT` is the Hetzner API
that serves storage boxes; without it, hcloud sends storage box requests,
`hcloud all list` included, with your HLab token to `api.hetzner.com`. In
an hcloud context the same settings are `endpoint` and `hetzner-endpoint`
(`hcloud config set endpoint ...` and `hcloud config set hetzner-endpoint ...`).

The OpenTofu provider and the Ansible collection read the same three
variables; see [OpenTofu and Ansible](docs/guide.md#opentofu-and-ansible).
Ansible also takes the Hetzner endpoint as the module option
`api_endpoint_hetzner`. The OpenTofu provider 1.70.2 ignores its attribute
`endpoint_hetzner`, so set `HETZNER_ENDPOINT` for it.
Then use hcloud as with the real cloud:

```
> hcloud ssh-key create --name demo --public-key-from-file $HOME\.ssh\id_ed25519.pub
SSH Key 94 created
> hcloud server create --name web1 --type cx23 --location fsn1 --image ubuntu-24.04 --ssh-key demo
Waiting for create_server (server: 281) ...
Waiting for create_server (server: 281) ... done
Server 281 created
IPv4: 198.19.1.49
IPv6: 2001:db8:0:119::1
IPv6 Network: 2001:db8:0:119::/64
> ssh root@198.19.1.49
root@web1:~# uname -sr
Linux 6.8.0-147-generic
```

The server gets the CPUs, memory and disk of its server type. The system
images are Hetzner's: Ubuntu 22.04, 24.04 and 26.04, Debian 12 and 13,
Rocky Linux and AlmaLinux 8, 9 and 10, CentOS Stream 9 and 10, Fedora 43
and 44, and openSUSE Leap 16 (see [Choosing an image](docs/guide.md#choosing-an-image)).
The first server with an image downloads that image from its official
source, so it takes longer; later servers reuse the cached copy. `server create` returns
when the VM runs; a fresh server needs about a minute more until
cloud-init has finished and SSH accepts the key.

Clean up with `hlab project delete demo`, which deletes the
server, the SSH key and the project's actions with the project, and
`hlab cloud stop`.

The [guide](docs/guide.md) shows every resource with hcloud and in the
window: servers, placement groups, snapshots and backups, ISOs, volumes, networks, IPs, firewalls, DNS, load balancers,
certificates, storage boxes, OpenTofu and Ansible, fault injection, and stopping and starting the cloud.

## The tray program

The shortcut "HLab" in the Start menu or on the desktop, or

```
> hlab-tray
```

opens the HLab window and puts the HLab icon in the notification area.
The icon shows the state of the cloud with a coloured dot; its tooltip
reads, for example, `HLab: Cloud running`. Right-click the icon for its
menu:

- the state line, for example `Cloud running`;
- **Open HLab** shows the window, as a click on the icon does;
- **Start cloud** while the cloud is stopped, **Stop cloud** while it
  runs; while it starts or stops the item is disabled and reads
  "Starting cloud…" or "Stopping cloud…";
- **End all faults** while any project has an active
  [fault](docs/guide.md#fault-injection); it ends them all without asking;
- **Quit** ends the tray program; the cloud keeps running.

Closing the window only hides it. Starting `hlab-tray.exe` again shows
the window of the tray that already runs. The tray program does not start
with Windows.

On Linux the tray program is `hlab-tray`; it does not start with the
machine either. It is checked on KDE Plasma; the other desktops are listed under
[Prerequisites](#prerequisites). Start it from
the menu entry "HLab" of the package, or run `hlab-tray` in a terminal
(the program built from a working copy has no menu entry); the icon appears in the system tray
with the same tooltip and menu. The window opens with the same content as
on Windows, but the desktop places it. A second start shows the window of the tray that already runs. On GNOME a single click on the
icon is expected to open its menu; choose **Open HLab** there (a double click opens the window).
The
tray reads and writes the settings and the custom catalog files in
`/etc/hlab` (`/etc/hlab-dev` for a development build) and reads the logs, so
your user must be in the group `hlab` (`hlab-dev`); hlabd gives these
folders to that group at every start. A user outside the group sees the
state "Not in group hlab" and a banner with the command that adds the
user; after it, log in again.

On a desktop that shows no tray icons (GNOME without an extension, for
example) the window opens at start and a notice on top says what to
install: the AppIndicator extension
(`gnome-shell-extension-appindicator`, then log in again and turn it on in
Extensions) on GNOME, the packages `xapp-sn-watcher` and
`mate-xapp-status-applet` on MATE, a tray that shows StatusNotifierItem
icons elsewhere. Closing the window keeps HLab running; the menu entry
"HLab" opens it again. The close button of the notice hides it until the
next start. Other desktops than the checked ones are not tested.

The top bar of the window holds **HLab** (back to the project list), the
breadcrumb, the cloud state with **Start cloud** or **Stop cloud**, and
the gear **Administration**; a second click on the gear returns to the
page shown before. While any project has an active fault, a pill
"N faults active" stands left of the cloud state; it opens **Active
faults**, the faults of all projects with **End** per fault and **End
all**. A banner reports a lost connection to the
service or a failed start; when the cloud refused to start because of its
state, it offers **Discard state and start**, which does what
`hlab cloud start --discard-state` does (see
[Discarding the state](docs/guide.md#discarding-the-state)) after you
confirm.

- **Projects**, the start page: the projects as cards with their display
  name, name and number of resources, in a grid or a list, with a search
  field and sorting by display name or creation time. The number opens a
  menu of the project's sections; **+ New project** asks for a display
  name and shows the name HLab derives from it (see
  [Projects](docs/guide.md#projects)); **Delete** is in each card's menu
  (`…`) and asks you to type the display name. Click a card to open the
  project's console; the window opens the last project you used when it
  starts again.
- The **project console** opens on **Servers**. Its sidebar groups the
  entries like the Hetzner Cloud Console: **Cloud** with **Servers**,
  **Volumes**, **Storage Boxes** and **Firewalls**; **Networking** with **Load Balancers**,
  **Networks**, **IPs** and **DNS**; and, below a line, **Security** and
  **Faults**. A
  click on a group heading collapses or expands it, and the window
  remembers the collapsed groups. An entry with several views shows them
  as tabs above the page:

  | Entry | Tabs |
  |---|---|
  | Servers | Servers, Snapshots, Backups, Placement Groups |
  | IPs | Primary IPs, Floating IPs |
  | DNS | DNS Zones |
  | Security | SSH Keys, API tokens, Certificates |

  The project's display name in the breadcrumb opens a menu to switch to
  another project.
  - Each resource section has a list with a search field (a name, or a
    label selector such as `env=dev`), a create button that opens a form,
    and a detail page with an actions menu (`…`) and tabs such as Labels
    and Protection. Labels are entered as chips: type `key=value` (or
    just `key`) and press Enter, Space or a comma. **Snapshots** and
    **Backups** have no create form; they are made on a server's page.
    A toast follows each action and names the resource, for example
    "Network test: Delete". See
    [Servers in the window](docs/guide.md#servers-in-the-window) and the
    paragraph "In the window" under each resource of the
    [guide](docs/guide.md).
  - **Servers**: the list with **Create server** and power actions in the
    row menu, the create form, and a detail page per server with an
    actions menu (power, rebuild, change type, rename, console, delete)
    and the tabs Overview, Networking, Firewalls, Volumes, Backups,
    Snapshots, Rescue, ISO, Graphs, Labels and Protection. **Console**
    opens a window with the server's screen, keyboard and mouse, also
    while the HLab CA is not trusted; see
    [Server console](docs/guide.md#server-console).
  - **Storage Boxes**: the list with **Create Storage Box**, and a page
    per box with the tabs Overview (host name, user name, usage and a
    folder browser), Subaccounts, Snapshots (with the snapshot plan),
    Settings and Labels. See
    [Storage boxes in the window](docs/guide.md#storage-boxes-in-the-window).

    <p align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/storage-boxes-dark.png">
        <img src="docs/images/storage-boxes-light.png" alt="The storage boxes of a project in the HLab window" width="420">
      </picture>
    </p>

  - **API tokens**: **Create token** asks for a name and whether the
    token is read only, and shows the token once with a copy button;
    **Revoke** is in the row menu.
  - **Faults**: the project's active faults with **Create fault**, **End**
    per fault and **End all**. See
    [Faults in the window](docs/guide.md#faults-in-the-window).
- **Administration** has its own sidebar:
  - **Server Types**: the catalog and your own types, also while the
    cloud is stopped. **Add server type** adds an own type for all or
    selected locations, **Edit** and **Remove** in an own type's row menu
    change or remove it; **Update from Hetzner** asks for a Hetzner token
    in a dialog and uses it once, without storing it. See
    [Custom server types](docs/configuration.md#custom-server-types).
  - **Storage Box Types**: the catalog and your own storage box types,
    also while the cloud is stopped. **Add storage box type** adds an own
    type with its size and limits for all or selected locations; **Edit**
    and **Remove** are in an own type's row menu. See
    [Own storage box types](docs/guide.md#own-storage-box-types).
  - **ISOs**: the ISOs of the catalog and your own ISOs, also while the
    cloud is stopped. **Add ISO** adds an own ISO from a URL or a local
    `.iso` file; **Edit** and **Remove** are in an own ISO's row menu.
    See [Own ISOs](docs/guide.md#own-isos).
  - **Settings**: every key of `settings.toml`, the switch
    **Trust the HLab CA** and **Save CA certificate** (see
    [Trusting the HLab CA](docs/guide.md#trusting-the-hlab-ca)).
  - **Logs**: the service log as it is written, with a level filter, a
    search over all log files and **Load older lines**.

Projects and their sections need the running cloud; while it is stopped,
the project pages show "Start the cloud to manage projects" with a
**Start cloud** button. The `?` button of each page opens its help.

## MCP server

`hlab mcp` lets an AI agent such as Claude Code or Claude Desktop start
and stop the cloud and manage projects, tokens, the log, the HLab CA and
faults through the Model Context Protocol. Register it with your client, for
example:

```
> claude mcp add --transport stdio --scope user hlab -- "C:\Program Files\hlab\hlab.exe" mcp
```

On Linux the package installs `/usr/bin/hlab`; in a working copy use
`bin/hlab`:

```
$ claude mcp add --transport stdio --scope user hlab -- /usr/bin/hlab mcp
```

The tools and the configuration for Claude Desktop are in the
[command reference](docs/commands.md#mcp-server).

## WSL2

hcloud, OpenTofu and Ansible in a WSL2 distribution reach
`api.hetzner.internal` and the servers' addresses as on Windows, with the
same endpoint and token. This needs WSL2 in NAT networking mode with
`dnsTunneling` on, which are the WSL defaults. In
`%UserProfile%\.wslconfig`, section `[wsl2]`, leave `networkingMode` unset
or set it to `nat`, and leave `dnsTunneling` unset or set it to `true`.

At every `hlab cloud start`, HLab reads the `.wslconfig` of the
interactive user: the user logged on at the console, else the user of the
single active Remote Desktop session (Hyper-V's enhanced session counts as
one). When it finds `networkingMode` set to
`mirrored`, `virtioproxy`, `bridged` or `none`, or `dnsTunneling=false`,
the cloud starts anyway and `hlab cloud status` shows a `problem:` line
saying what to change. Change `.wslconfig`, run `wsl --shutdown`, and stop
and start the cloud. HLab only reads the file; it does not notice when WSL
falls back to another mode on its own.

HLab enables IPv4 forwarding for the WSL adapter when the cloud starts and
restores the previous setting when it stops. It does not yet notice when
WSL recreates its adapter (after `wsl --shutdown`); stop and start the
cloud again in that case.

## Uninstallation

### Windows

Open **Settings > Apps > Installed apps**, choose **Uninstall** at
"HLab", and confirm the administrator prompt. The setup page that opens
has the checkbox **Keep projects, servers and settings**, unchecked by
default; then choose **Uninstall**.

Uninstalling stops the cloud and removes the service, every VM of HLab,
its virtual switch, its host routes, NAT, DNS rules and firewall rules,
restores the IPv4 forwarding of the WSL adapter, and removes the HLab CA
from the Windows trust store. It then deletes `%ProgramFiles%\hlab` with
its `PATH` entry and the shortcuts, `%ProgramData%\hlab`, and your own tray
data (`%AppData%\hlab-tray.exe`, `%LocalAppData%\hlab`). With a
`data_folder` outside `%ProgramData%\hlab`, only the folders HLab created
there are deleted.

- **Keep projects, servers and settings** keeps `%ProgramData%\hlab`,
  with the data of the storage boxes, and your tray data. The servers are shut down first so their disks stay
  consistent; the VMs, the switch and the host settings are removed all
  the same. After a new installation, the next cloud start recreates the
  VMs and the servers boot fresh from their kept disks; a CA trust that
  was on returns at that start.
- Other Windows accounts keep their own tray data folders; delete them in
  those accounts if you want them gone.
- The CA is removed from the WSL2 distributions of the interactive user
  only: the user at the console, else the user of the single active Remote
  Desktop session. With no such user (nobody at the console and none or
  several active Remote Desktop sessions), or when a distribution fails,
  the uninstall still completes and the CA file
  `/usr/local/share/ca-certificates/hlab-ca.crt` stays in those
  distributions; delete it there and run `sudo update-ca-certificates
  --fresh`.

When an existing object cannot be removed, the uninstall is rolled back
and HLab stays installed; the setup log names the object.

Without the window, in an administrator terminal:

```
hlab-setup-<version>.exe /uninstall /quiet
hlab-setup-<version>.exe /uninstall /quiet KeepData=1
```

The first deletes everything as described; only `KeepData=1` keeps the
data. Use the setup program of the installed version; Windows keeps a copy
of it in `%ProgramData%\Package Cache`.

### Linux (Arch, CachyOS)

```
sudo pacman -R hlab
```

Before pacman removes the files, `hlabd uninstall-cleanup` stops the cloud
(a running cloud is shut down cleanly), deletes every VM of HLab and its
bridge, removes the host network and the names of the cloud, the HLab CA from the
system trust store and `/run/hlab`. Removal always keeps your projects,
servers and settings, and prints the one command that deletes them:

```
To delete the kept settings, state and logs of HLab, run:
sudo rm -rf /etc/hlab /var/lib/hlab /var/log/hlab ~/.cache/hlab-tray ~/.local/share/hlab-tray
```

The command also names the data folder when `data_folder` in
`settings.toml` lies outside `/var/lib/hlab`. Run it as your own user, so
that `~` is your home; other users delete their own tray folders
(`~/.cache/hlab-tray`, `~/.local/share/hlab-tray`). The group `hlab` stays
on the machine, and the pacman log and the journal keep their entries. When
a step of the cleanup fails, it names it, and the removal continues; run
`sudo rm -rf` as printed afterwards.

### Linux (Debian, Ubuntu)

```
sudo apt remove hlab
sudo apt purge hlab
```

`apt remove` does what the pacman removal does (it stops the cloud, deletes
the VMs and their bridge, the host network, the names of the cloud and the
HLab CA from the system trust store) and keeps your projects, servers and
settings. `apt purge` then deletes them too: `/etc/hlab`, `/var/lib/hlab`,
`/var/log/hlab`, the tray folders of the user who removed the package and
of the members of the group `hlab`. With a `data_folder` outside
`/var/lib/hlab`, only the folders HLab created there are deleted, and the
folder itself only when it is empty. `sudo apt purge hlab` on its
own, without a removal before, deletes everything in one step. The group
`hlab` stays on the machine.

## More documentation

- [Guide](docs/guide.md): every resource with hcloud, OpenTofu and
  Ansible, and fault injection.
- [Command reference](docs/commands.md): every `hlab` command and flag,
  and the tools of the MCP server `hlab mcp`.
- [Configuration reference](docs/configuration.md): `settings.toml`, own
  server types and the catalogs.
- [Known deviations](docs/deviations.md): what differs from Hetzner.
- [Developer guide](docs/development/setup.md): setup, build and tests,
  components, adding a resource,
  [building from source](docs/development/building-from-source.md), and the
  [release checks](docs/development/release-checks.md) in the test VMs.
- [Releasing](docs/development/releasing.md): the CI, the OpenAPI pins,
  making a release and the secret scan.

## Licence

HLab is licensed under the Apache License 2.0; see [LICENSE](LICENSE).
