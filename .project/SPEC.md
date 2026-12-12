# SPEC: hlab

Goals and non-goals are in IDEA.md, the requirements in REQUIREMENTS.md.

## Stack

Versions as of 2026-11-18 (reasoning and sources in DECISIONS.md, "Stack").

- Go 1.27.4 (`go.mod`: `go 1.27`, toolchain pinned) for hlabd, hlab,
  hlab-tray (Windows/amd64) and hlab-agent (Linux/amd64).
- Module or package name: Go module path `github.com/webcodingcat/hlab`;
  repository `https://github.com/webcodingcat/hlab`.
- Go modules: `golang.org/x/sys` v0.50.0 (service, SCM, ACLs, virtdisk),
  `github.com/Microsoft/go-winio` v0.6.4 (named pipe, `vhd.CreateVirtualDisk`), `modernc.org/sqlite`
  v1.62.0 (state, WAL, one writer), `github.com/BurntSushi/toml` v1.6.0 (settings),
  `github.com/lima-vm/go-qcow2reader` v0.8.0 (image conversion),
  `github.com/diskfs/go-diskfs` v1.9.4 (cidata ISO, sector size 2048, Rock Ridge), `github.com/miekg/dns`
  v1.1.73 (DNS server in hlab-agent), `github.com/google/nftables` v0.3.0
  (hlab-agent), `github.com/vishvananda/netlink` v1.3.1 (hlab-agent),
  `github.com/pb33f/libopenapi-validator` v0.16.3 (response validation in
  tests),
  `github.com/modelcontextprotocol/go-sdk` v1.8.0 (`hlab mcp`, stdio and
  in-memory transport), `github.com/coder/websocket` v1.8.15 (E22 ran with v1.8.14; server
  console WebSocket in hlabd and the tray's console proxy, phase 23;
  `research/server-console.md`); standard library `net/http`, `log/slog`, `crypto/x509`.
- Hyper-V: Hyper-V PowerShell module through one persistent Windows
  PowerShell 5.1 process; `CreateVirtualDisk` from virtdisk.dll for volume
  disks.
- Tray: Wails v3.1.0 (pinned exactly), Svelte 5.58.0, Vite 8.3.8, TypeScript
  5.9.3 (the 7.x line is not yet confirmed with `svelte-check`),
  `@lucide/svelte` 1.75.0, `@novnc/novnc` 1.7.0 (console window, phase 23;
  builds with the default target, ships no types, so the frontend declares
  the module itself; E22), Node.js 24.22.3 LTS for the frontend build (newer Node versions work for development).
- Windows icon resources: `github.com/tc-hib/winres` v0.3.1 (0BSD) in the
  icon generator `tools/icons`, which writes the committed `.syso` files.
- Storage VM: Debian 13 `generic` cloud image, cloud-init, btrfs-progs
  (data disk, quotas, snapshots), OpenSSH (ports 22 and 23), rsync,
  borgbackup, Samba, Apache 2.4 with mod_dav and libapache2-mpm-itk (WebDAV
  over HTTPS, files owned by the box, E17), vsftpd (FTP and explicit FTPS);
  Debian 13 packages pinned by version and SHA-256 in
  `catalog/storage-debs.json`, downloaded once on the host and put on the
  storage VM's cidata like the appliance's packages (no apt from the VM);
  hlab-agent in role `storage`.
- Appliance: Debian 13 `generic` cloud image, cloud-init, nftables,
  HAProxy 3.0 (Debian package), iproute2 (VRF, VLAN, netns), xfsprogs,
  e2fsprogs; hlab-agent as one static Go binary.
- Guest images: Ubuntu cloud images (`*-server-cloudimg-amd64.img`,
  qcow2) for ubuntu-22.04, 24.04, 26.04; Debian `generic` raw images for
  debian-12, 13; downloaded from cloud-images.ubuntu.com and
  cloud.debian.org with their SHA256/SHA512 sums. From phase 29 the
  GenericCloud qcow2 images of Rocky (8, 9, 10, dl.rockylinux.org) and
  AlmaLinux (8, 9, 10, repo.almalinux.org), CentOS Stream GenericCloud (9,
  10, cloud.centos.org), Fedora Cloud Base Generic (43, 44,
  download.fedoraproject.org) and openSUSE Leap 16.0 Minimal-VM Cloud
  (download.opensuse.org), with their SHA-256 files; the exact URLs are in
  `research/EXPERIMENTS.md` E30. EL10 images need a host CPU with
  x86-64-v3 (AVX2).
- Installer: WiX Toolset v7.0.1 (MSI plus Burn bundle; the OSMF EULA is
  accepted in the build, no fee for a project without revenue), WebView2
  Evergreen bootstrapper (`MicrosoftEdgeWebview2Setup.exe`, always the current online bootstrapper; it has no version of its own).
- Build and tasks: Task v3.54.0 (`Taskfile.yml`), golangci-lint v2.15.0.
- Tests: Go `testing` (unit, e2e harness in `test/e2e`, build tag `e2e`),
  Playwright Test 1.65.1 (TypeScript) for the tray over CDP.
- Clients in the e2e harness (pinned): hcloud CLI v1.70.2, OpenTofu 1.13.9
  with provider hetznercloud/hcloud 1.70.2, ansible-core 2.22.0 on Python
  3.13 or newer in WSL2 (installed with `uv` into its own environment, independent of the distro's Python) with
  collection hetzner.hcloud 7.2.0 and hcloud-python 2.27.0.
- Hetzner OpenAPI description: `https://docs.hetzner.cloud/cloud.spec.json`
  (OpenAPI 3.1.2), pinned by SHA-256 in `api/openapi.lock`. From phase B5
  on `task openapi` downloads the pinned copies from the project's own
  GitHub release `openapi-pins` (assets `<name>-<sha256>.json`; the lock
  files name the asset as `url` and Hetzner's address as `source`), so a
  file Hetzner replaces breaks nothing; see DECISIONS.md "Own copy of the
  pinned OpenAPI descriptions".

Linux host (milestone 2; versions as of 2026-12-11, sources in
`research/linux-host-reference.md`):

- hlabd, hlab and hlab-tray are also built for Linux/amd64 from the same
  module; everything Linux-only lives in files and packages built for
  `linux` only (`platform/qemu`, `hostnet/linux`, `sysint/linux`).
- Hypervisor: QEMU with KVM as the distribution packages it, started and
  controlled by hlabd itself (one `qemu-system-x86_64` process per VM, QMP
  over a Unix socket, written in the project: `digitalocean/go-qemu` has
  no release); no libvirt. Machine type `q35`. Servers start with
  legacy BIOS (SeaBIOS, part of the QEMU packages), as Hetzner's x86
  cloud servers do; every catalog image boots that way (E68). The
  appliance starts with UEFI firmware (OVMF with Secure Boot) found
  through the firmware descriptors in `/usr/share/qemu/firmware/`. On
  Windows every VM stays on UEFI, because Hyper-V's generation 2 offers
  nothing else. Disks in qcow2 made with `qemu-img`.
  Minimum QEMU version: 6.2 (E49: every QMP command hlab needs works
  on 6.2 and 7.2); `qemu-img` is a package of its own on Arch.
- Go modules added on Linux: `github.com/godbus/dbus/v5` v5.2.4
  (systemd-resolved, logind, the tray tests),
  `github.com/coreos/go-systemd/v22` v22.8.0 (service notification),
  `github.com/fsnotify/fsnotify` v1.10.1 (watching `/etc/resolv.conf`);
  `github.com/google/nftables` v0.3.0 and `github.com/vishvananda/netlink`
  v1.3.1, already used by hlab-agent, are also used by hlabd on Linux.
- Tray on Linux: the same Wails v3.1.0 program with GTK4 and WebKitGTK 6.0
  (cgo, built on Linux only); its tray icon is Wails' StatusNotifierItem
  over D-Bus.
- Packages: nfpm v2.49.1 builds `hlab_<version>_amd64.deb` and
  `hlab-<version>-1-x86_64.pkg.tar.zst` from `packaging/nfpm.yaml`.
- Supported distributions: Debian 13, Ubuntu 24.04 and 26.04, Linux Mint
  22 and LMDE 7, Arch and CachyOS, and Debian 12, Ubuntu 22.04 and Mint 21
  (E49). Desktops: KDE Plasma, GNOME, Xfce, on Wayland and X11.
- Tests on Linux: the same Go e2e harness against the dev service on the
  development machine, with the clients on the host itself (ansible-core
  through `uv` as in WSL2); Playwright Test with its Chromium against
  hlab-tray built with the tags `e2e` and `server` (Wails server mode);
  the tray icon and menu through D-Bus from a Go test.

Fixed API answers:

- Subnet `type: vswitch`: `invalid_input`, field `type`, message
  `vswitch subnets are not supported by HLab`.
- `/datacenters`: as at Hetzner since 2026-10-01 (410 Gone, per the frozen
  description).

## Server console

- `POST /servers/{id}/actions/request_console` answers as the frozen
  description says (201, a finished `request_console` action, `wss_url`,
  `password`); `wss_url` is
  `wss://console.hetzner.internal/?server_id=<id>&token=<token>`, and the
  token is valid for one minute to connect, an open connection is not cut
  when it expires. The password is the VNC password (RFB security type
  VNC Authentication).
- The console speaks RFB 3.8 over WebSocket with TLS; the certificate for
  `console.hetzner.internal` comes from the hlab CA. hlab never switches
  "Trust CA" on by itself: an own browser or VNC client accepts the URL
  only while trust is on (docs/deviations.md says so); the tray's console
  window works either way.
- Graphical or serial: phase 23 starts with an experiment on the real host
  that measures, for the graphical path (Hyper-V framebuffer and input
  through WMI), the frame rate at 1024x768, the delay until a key press is
  visible and hlabd's CPU load per open console. If it reaches about 5
  frames per second, about 0.5 s and at most one CPU core, the console is
  graphical; otherwise it shows the server's serial console (COM1, ttyS0)
  rendered as text into the RFB framebuffer, with keyboard input sent to
  the serial port. The values and the choice go to
  `research/EXPERIMENTS.md` (`decisions/server-console.md`).
  E21 already measured 7.3 to 7.7 frames per second uncapped and a steady
  5 capped at 1024x768, with hlabd at about 0.03 cores; the graphical path
  is chosen unless the key delay check of E21, still to run at the start
  of phase 23, fails. One open console costs about 0.7 cores, almost all
  in the Hyper-V service `vmms.exe`; the limit of one core counts hlabd,
  as the user set it, and the documentation names the `vmms.exe` load.
- The certificate for `console.hetzner.internal` is issued by the hlab CA
  at every cloud start, like the CRL renewal. The end-to-end test of CON-01
  trusts the certificate by loading `/ca.pem` into its own client and never
  switches "Trust CA" on.
- `hcloud server request-console` against hlab prints the URL and password
  like at Hetzner; the end-to-end test of CON-01 takes its URL from it.

## References

External descriptions the project must match, such as an API it
re-implements, a file format or a protocol. Agents read the part a phase
touches here instead of relying on memory.

- Hetzner Cloud OpenAPI description: `%LocalAppData%\hlab\openapi\cloud.spec.json`
  (on Linux `~/.cache/hlab/openapi/cloud.spec.json`, as for the second
  description; downloaded by `task openapi`, from phase B5 on from the
  release `openapi-pins`; published at `https://docs.hetzner.cloud/cloud.spec.json`),
  OpenAPI 3.1.2 pinned by SHA-256 in `api/openapi.lock`; settles the
  request and response shapes, error codes and HTTP statuses hlab serves.
- Hetzner API OpenAPI description (Storage Boxes):
  `%LocalAppData%\hlab\openapi\hetzner.spec.json` (downloaded by
  `task openapi` from the release `openapi-pins`; published at
  `https://docs.hetzner.cloud/hetzner.spec.json`, a copy from after
  2026-04-21), OpenAPI 3.1.2 pinned by SHA-256 in
  `api/hetzner-openapi.lock`; settles the same for `/hetzner/v1`.
- QEMU Machine Protocol and the QMP command reference of the installed
  QEMU (`https://www.qemu.org/docs/master/interop/qemu-qmp-ref.html`; the
  commands hlab uses exist since QEMU 6.2); the firmware descriptor format
  (`docs/interop/firmware.json` of QEMU).
- systemd-resolved's D-Bus interface `org.freedesktop.resolve1`
  (`https://www.freedesktop.org/software/systemd/man/latest/org.freedesktop.resolve1.html`).
- StatusNotifierItem and `com.canonical.dbusmenu` as Wails v3.1.0
  implements them (`v3/pkg/application/systemtray_linux.go`).
- RFB protocol 3.8 (RFC 6143) for the server console, as noVNC 1.7.0
  speaks it (`research/server-console.md`).

## Accounts and secrets

What the user has to provide before the implementation runs. Values never
appear here, only names.

- No account is needed to build, run or test HLab; API tokens are
  generated locally. The project has no environment variables with secrets
  and no `.env.example`.
- Publishing only (phase 30 and `/wcc:project`): the user's
  GitHub CLI login (`gh auth status`, account with rights to create and
  push to repositories of the organisation `webcodingcat`; git over SSH
  with the user's key). The credential stays with `gh` and git; the
  project never reads or stores it. The workflows use only the
  `GITHUB_TOKEN` GitHub provides, with `contents: write` for the release.
  Publishing needs no elevated rights.
- Optional, development and release only: an hcloud context for the real
  API (`https://api.hetzner.cloud/v1`, a read-only token is enough), named
  `HLab` by default; another name is set in the non-secret variable
  `HLAB_HCLOUD_CONTEXT`. It is always selected by name
  (`hcloud --context <name>`), never the active context, which may point
  at hlab during tests. The project never reads hcloud's configuration file
  itself, and hcloud is never required for it:
  - `task catalog` generates the shipped server type, load balancer type,
    location and pricing catalogs from the real API (raw API responses, all
    pages). With a usable context it calls
    `hcloud --context <name> api <path>`; without one it says why and asks
    for a token with a hidden prompt, uses it for this run only and calls
    the API itself. The storage box types (with prices) come from the
    Hetzner API, always `https://api.hetzner.com/v1/storage_box_types`, all
    pages: with a usable context through hcloud itself,
    `hcloud --context <name> --endpoint https://api.hetzner.com/v1 api /storage_box_types -v page=<n> -v per_page=50`,
    so the token never leaves hcloud; without one with the token of the same
    hidden prompt; the context's `hetzner-endpoint` is not read.
  - The live check of `hlab catalog update` (CAT-03) runs unattended, so it
    never prompts: with a usable context its test harness takes the token
    through hcloud
    (`hcloud --context <name> config get token --allow-sensitive`) and
    hands it to `hlab catalog update --hetzner-token-env` in the child
    process only; without one it is skipped with the reason in the test
    output, and CAT-03 is still tested against a recorded response.

  A context is usable only if hcloud is installed, `hcloud context list`
  names it and `hcloud --context <name> config get endpoint` returns
  `https://api.hetzner.cloud/v1` (a missing context only gives a warning
  and the default endpoint, so the list is checked first). Calls to hcloud
  clear `HCLOUD_TOKEN`, `HCLOUD_ENDPOINT` and `HCLOUD_CONTEXT` in the child
  environment.
- Development only, for agents: an hcloud context `hlab-docs` for the dev
  cloud, created once by the user: endpoint `http://api.hetzner.internal/v1`
  and Hetzner endpoint `http://api.hetzner.internal/hetzner/v1` set in the context
  (`hcloud --context hlab-docs config set endpoint ...` and
  `... config set hetzner-endpoint ...`, not `--global`), token of a read/write token of the hlab project `docs`.
  The `doc-writer` agent uses it to run the examples of the user
  documentation against the running dev service:
  - hcloud examples run as `hcloud --context hlab-docs <command>`, with
    `HCLOUD_TOKEN`, `HCLOUD_ENDPOINT` and `HCLOUD_CONTEXT` cleared in the
    child environment; the examples in the documents keep their
    `HCLOUD_ENDPOINT`/`HCLOUD_TOKEN` form.
  - OpenTofu and Ansible examples get the token only inside the one command
    that needs it, as
    `HCLOUD_TOKEN="$(hcloud --context hlab-docs config get token --allow-sensitive)" <command>`
    (PowerShell: set `$env:HCLOUD_TOKEN` from the same call in the same
    command and remove it afterwards); the value is never printed, written
    to a file or read by the agent.
  - Agents work only in project `docs`, never create, delete or list
    projects or tokens there, never run an example whose output contains a
    token value, and delete the resources they created before they finish.
  - The context is usable if `hcloud context list` names it and
    `hcloud --context hlab-docs config get endpoint` returns
    `http://api.hetzner.internal/v1` (and, for Storage Box examples,
    `config get hetzner-endpoint` returns
    `http://api.hetzner.internal/hetzner/v1`); otherwise the examples are
    not run and the documentation plan says why. The active context is never changed.
- Operation: the product has no dependency on hcloud. `hlab catalog
  update` and the tray ask the user for a real Hetzner token (ARCHITECTURE.md,
  "hlab"); hlab uses it for that one update and never stores it.

## Machine prerequisites

- For publishing (phase 30 on): the GitHub CLI `gh`, logged in (see
  "Accounts and secrets").
- Windows 11 Pro (or Enterprise/Education, or Windows Server 2022/2025 with
  Desktop Experience), x64, Hyper-V and its PowerShell module enabled,
  hardware virtualization on; the developer is a member of Hyper-V Administrators; for the end-to-end tests at least 16 GB RAM
  and 100 GB free disk.
- WSL2 with one Ubuntu distribution (24.04 or newer) in NAT mode with `dnsTunneling`
  on (the defaults), for Ansible and the WSL2 tests, with `rsync`,
  `borgbackup`, `smbclient` and `lftp` for the storage box tests.
- Go, Node.js, Task, WiX (as dotnet tool), hcloud, OpenTofu on the host;
  `uv`, ansible-core and the collection in WSL2 — versions as in "Stack".
- Internet access for image, ISO, package and OpenAPI downloads.
- Linux development machine (milestone 2): CachyOS or Arch, x64, with
  `/dev/kvm`, nested virtualization on, QEMU, the OVMF firmware (for the appliance), a
  desktop session with a session bus; at least 16 GB RAM and 150 GB free
  disk (the distribution runs keep one image per distribution). Tools:
  Go, Node.js, Task (the Arch package `go-task`, whose binary is
  `go-task`; `dev-setup.sh` links it as `task`), golangci-lint, nfpm
  (by `go install`), `qemu-img`, hcloud, OpenTofu, `uv` with
  ansible-core and the collection, GTK4 and WebKitGTK 6.0 with their
  headers, `xorg-server-xvfb`, `ufw` (active, for LFW-01), and `rsync`, `borg`, `smbclient`, `lftp`
  for the storage box tests; versions as in "Stack".
- Elevated rights on Linux:
  - Operation: hlabd runs as root; it creates bridges and tap devices,
    routes, firewall rules and changes the name resolution, which Linux
    allows only root. Users never get a prompt: the package installs a
    polkit action that lets users of an active local session start and
    stop the service.
  - Development: once per machine the user runs `sudo scripts/dev-setup.sh`.
    It registers the unit `hlab-dev.service` (profile `dev`) for
    `bin/hlabd` of the working copy with the same polkit action as the
    package. After that, phases build, start and stop the dev service and
    run all tests without root; Claude Code is not started as root. A
    service that runs a binary from a user-writable folder as root is
    acceptable only on a development machine.
  - The package suite (`task e2e:packages`, PKG-01, PKG-03, PKG-04,
    PKG-05) and the distribution runs (`task e2e:distros`, PKG-02, LDNS-02,
    LFW-01, LUI-03) install and remove packages. They run inside virtual
    machines the harness starts with QEMU as the developer (user-mode
    networking, nested KVM), where the test is root; the development
    machine needs no root for them.
- Elevated rights (administrator):
  - Operation: hlabd runs as `LocalSystem`; it creates virtual switches,
    host routes, forwarding, NAT and NRPT rules, which Windows allows only
    with administrator rights. This cannot be avoided. Users never get a
    prompt: the installer (elevated once) gives Interactive Users the right
    to start and stop the service and to use the management pipe.
  - Development: once per machine, `/wcc:project` asks the user to run
    `scripts/dev-setup.ps1` in an elevated terminal. It runs `hlabd install
    --dev`, which registers the service `hlab-dev` (profile `dev`, see
    ARCHITECTURE.md "Profiles") with `bin\hlabd.exe` of the working copy and
    the same security descriptor and ACLs as the installer. After that, phases build, start and stop the dev service and
    run all tests **without** elevated rights; Claude Code is not started
    elevated. Until phase 01 has built `hlabd install`, the script does the
    same with `sc.exe` and `icacls`.
  - The installer suite (`task e2e:elevated`, INST-01, 04, 05, 06) installs
    and uninstalls MSI packages and inspects Hyper-V and the host; it needs
    an elevated terminal. It runs in phase 16, in the development test VM
    (see "Test VMs for the release checks").
  - A dev service that runs a binary from a user-writable folder as SYSTEM
    is acceptable only on a development machine; the developer guide says
    so.
- The dev service (profile `dev`) and an installed hlab (profile `release`)
  may be installed on the same machine; their names, folders and host
  objects differ (ARCHITECTURE.md "Profiles"). Only one of their clouds runs
  at a time: each refuses to start while the other runs, and the end-to-end
  harness refuses to run while the release cloud runs.
- Test VMs for the release checks (phase 16), set up by the user with two
  scripts that `docs/development/release-checks.md` describes; Claude
  runs neither and creates neither VM.
  - `scripts/release-check-vm.ps1`, run elevated on the development
    machine, creates one test VM in one call: the VM, the answer-file ISO
    (Windows and Hyper-V installed without a question), waiting for setup
    to finish, removing the ISOs, the first subnet check inside the VM,
    shutting it down and the checkpoint `fresh`.
  - `scripts/release-check-dev-tools.ps1`, run elevated inside the
    development test VM, installs the development tools the installer
    suite needs and clones the repository from a `git bundle`. Both are Hyper-V VMs on the development machine with a fresh
  Windows 11 Pro and nested virtualization, so HLab can run its own VMs
  inside.
  - Development test VM: the development tools of this section and a
    checkout of the repository; runs only the elevated installer suite.
  - User test VM: no development tools; the user installs HLab with the
    setup EXE built on the development machine and goes through the
    manual checks as a user would (installation, console, shutdown,
    uninstallation).


## Repository

- Host: `https://github.com/webcodingcat/hlab`, public
- Tool: `gh` logged in with the scopes `repo` and `workflow`
- Licence: Apache-2.0
- CI: `.github/workflows/ci.yml`, on pushes to `main` and `wcc/milestone-*`
  and on pull requests against `main`: `task build`, `task test`, `task lint`, frontend unit
  tests and the installer build; end-to-end tests stay local

- Repository `https://github.com/webcodingcat/hlab`, public, Apache-2.0
  (`LICENSE` in the root).
- CI: GitHub Actions on GitHub-hosted `windows-latest` runners, workflow
  `.github/workflows/ci.yml`, on every push to `main` and to a milestone
  branch `wcc/milestone-*` and every pull request against `main`: build (`task build`), Go unit tests (`task test`), linter
  (`task lint`), frontend unit tests and the installer build, with the tool
  versions of `docs/development/setup.md` and caches for Go modules, the Go
  build and npm; independent jobs run in parallel. End-to-end tests and the
  elevated installer suite stay local (IDEA.md constraints).
- From milestone 2 the CI also has jobs on `ubuntu-24.04` runners: build
  for Linux (with GTK4 and WebKitGTK 6.0 installed by apt), `task test`,
  `task lint` and `task package`; the Linux end-to-end tests stay local.
- Workflow `.github/workflows/release.yml` on a pushed tag `vX.Y.Z`:
  `task installer VERSION=X.Y.Z`, then a GitHub release named `vX.Y.Z`
  with `hlab-X.Y.Z.msi`, `hlab-setup-X.Y.Z.exe` and `SHA256SUMS.txt`. The
  setup programs are not signed; the user guide explains the SmartScreen
  warning.
  From milestone 2 a Linux job of the same workflow runs
  `task package VERSION=X.Y.Z` and adds `hlab_X.Y.Z_amd64.deb` and
  `hlab-X.Y.Z-1-x86_64.pkg.tar.zst` to the release and to
  `SHA256SUMS.txt`. The packages are not signed.
- From milestone 2 on phases run on the branch `wcc/milestone-2` (and so
  on). Every phase pushes that branch at its close and pushes nothing
  else; only what `/wcc:project` merges reaches `main`. At its start a
  phase reads the last CI run of its milestone branch with
  `gh run list --branch wcc/milestone-<n> --limit 1` and fixes a red run
  first.

## Release

- Version tag: `vX.Y.Z`; next version: minor per milestone, the user
  confirms. The first release is `v0.1.0`, made from `main` after
  milestone 1.
- Remote: `origin` = `https://github.com/webcodingcat/hlab`
- Tools: `gh` logged in with the scopes `repo` and `workflow`
- Before the tag: the CI on the pushed `main` commit is green
  (`gh run list --commit <sha>`)
- The tag starts: the workflow `.github/workflows/release.yml` (see
  "Repository")
- Notes: the message of the annotated tag, which `/wcc:project` writes;
  `release.yml` publishes it with `gh release create --notes-from-tag`
- Done when: `gh release view vX.Y.Z` lists `hlab-X.Y.Z.msi`,
  `hlab-setup-X.Y.Z.exe` and `SHA256SUMS.txt`; from milestone 2 also
  `hlab_X.Y.Z_amd64.deb` and `hlab-X.Y.Z-1-x86_64.pkg.tar.zst`
- Before the tag of milestone 2 (v0.2.0): the user has run the full
  Windows end-to-end tests once on a Windows machine and their failures
  are fixed (DECISIONS.md "Windows end-to-end tests once before the
  release of milestone 2")

## Documentation

The documents the project delivers, from "Documentation" in IDEA.md. Every
phase brings them up to date for what it delivers, in its documentation
plan, carried out by the `doc-writer` agent. They describe what is built,
never the target vision. Their requirements are in category `DOC` of
REQUIREMENTS.md. The `doc-writer` runs the examples it writes against the
dev cloud through the hcloud context `hlab-docs` (see "Accounts and
secrets").

- D1 User guide: `README.md`, for developers testing Hetzner setups,
  compact: a banner with the application icon, "HLab" and a subtitle,
  badges and a link line; what HLab is; screenshots; prerequisites;
  installation; first steps (project, token, client cloud and Hetzner endpoint settings for
  hcloud, OpenTofu and Ansible); tray program; WSL2 prerequisites;
  uninstallation; a short note on the MCP server `hlab mcp`; links to the
  other documents. The detailed usage per
  resource, and fault injection with an example per fault kind, live in
  `docs/guide.md`. Images live in `docs/images/`;
  screenshots of the console are generated from the running tray
  program, in light and dark mode.
  From milestone 2 the README covers both hosts: prerequisites,
  installation and removal per supported distribution (deb and Arch
  package), how hlab changes the host's name resolution and firewall, and
  the tray or window per desktop.
- D2 Command reference: `docs/commands.md`, every `hlab` command and
  flag with an example, and a section `hlab mcp` with every tool and a
  configuration example for Claude Code and Claude Desktop.
- D3 Configuration reference: `docs/configuration.md`, every key of
  `settings.toml`, the custom server types file, the custom storage box types file and the catalog files.
- D4 Known deviations from Hetzner: `docs/deviations.md`, for users: short
  prose grouped by topic (servers, images and backups, volumes, networks
  and IPs, firewalls, DNS, load balancers and certificates, storage boxes,
  projects and server types, WSL2), saying what a user notices and what is not
  available, without routes or endpoint lists; about 250 lines at most.
- D5 Help inside the program: one help text per tray view in
  `ui/frontend/src/help/<view>.md`, shown by the help button.
- D6 Developer guide: `docs/development/`, for outside contributors: `setup.md`
  (tools, `dev-setup.ps1`), `build-and-test.md` (Taskfile targets, unit,
  e2e, elevated suite), `components.md` (overview linking to the code),
  `adding-a-resource.md` (a new resource module step by step),
  `release-checks.md` (setting up the two test VMs and what runs in
  which, from phase 16), `releasing.md` (CI, tagging and publishing a
  release, from phase 30),
  `api-coverage.md` (every endpoint hlab serves, every endpoint or
  behaviour that differs from Hetzner with its route, and every
  `unsupported_error`).
  From milestone 2 also `setup-linux.md` (tools, `dev-setup.sh`) and, in
  `build-and-test.md`, the Linux suites (e2e, packages, distributions,
  window and tray tests).
