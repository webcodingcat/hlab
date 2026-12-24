# SPEC: hlab

Goals and non-goals are in IDEA.md, the requirements in REQUIREMENTS.md.

## Stack

Versions as of 2026-11-18 (reasoning and sources in DECISIONS.md, "Stack").
Tool versions (Go, Node.js, Task, golangci-lint, WiX, the e2e clients) are
pinned to the major version: the version named is the minimum, newer ones of
the same major are accepted, and CI uses the newest of that major (Go 1,
Node.js 24, Task 3, golangci-lint 2, WiX 7). Libraries stay fixed by `go.mod` and the npm lock file.

- Go 1.27.4 (`go.mod`: `go 1.27`, toolchain line as minimum) for hlabd, hlab,
  hlab-tray (Windows/amd64 and, from milestone 2, Linux/amd64) and
  hlab-agent (Linux/amd64).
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
- Clients in the e2e harness (minimums the harness checks): hcloud CLI v1.70.2, OpenTofu 1.13.9
  with provider hetznercloud/hcloud 1.70.2, ansible-core 2.22.0 on Python
  3.13 or newer in WSL2 (installed with `uv` into its own environment, independent of the distro's Python) with
  collection hetzner.hcloud 7.2.0 and hcloud-python 2.27.0.
- Hetzner OpenAPI description: `https://docs.hetzner.cloud/cloud.spec.json`
  (OpenAPI 3.1.2), pinned by SHA-256 in `api/openapi.lock`; see
  DECISIONS.md "OpenAPI copy not committed".

Fixed API answers:

- Subnet `type: vswitch`: `invalid_input`, field `type`, message
  `vswitch subnets are not supported by HLab`.
- `/datacenters`: as at Hetzner since 2026-10-01 (410 Gone, per the frozen
  description).

### Linux host (milestone 2)

Versions as of 2026-12-14 (`research/linux-host.md`, DECISIONS.md
"Linux stack").

- QEMU 11.1.4 (`qemu-system-x86` and `qemu-img` of Arch Linux and
  CachyOS; SeaBIOS comes with it), driven over QMP by a
  client of our own; no libvirt. KVM of the running kernel when
  available.
- Go modules added for the Linux host: `github.com/godbus/dbus/v5`
  v5.2.4 (systemd-resolved, systemd, logind); `vishvananda/netlink`
  v1.3.1 and `google/nftables` v0.3.0, already used by hlab-agent, now
  also in hlabd on Linux.
- Tray: the same Wails v3.1.0, on Linux with GTK4 4.24 and WebKitGTK 6.0
  2.54 (cgo, so the Linux tray is built on Linux).
- Service integration of the package: systemd 262 unit, polkit 128 rule,
  sysusers and tmpfiles entries; hlabd itself needs none of them.
- Package: `PKGBUILD` with `makepkg` (pacman 7.1); in CI in the
  `archlinux:base-devel` container on a GitHub-hosted Ubuntu runner.
- Package test VM: the official Arch Linux cloud image
  (`Arch-Linux-x86_64-cloudimg.qcow2`), downloaded and cached by the test.

### Debian family (milestone 2, phases 39 to 41)

Versions as of 2026-12-18 (`research/linux-distributions.md`,
`decisions/linux-releases.md`).

- Checked releases: Debian 13 (QEMU 10.0.13, GTK4 4.18.6, WebKitGTK 6.0
  2.54.3, systemd 257, polkit 126, glibc 2.41), Ubuntu and Kubuntu 26.04
  (QEMU 10.2.1, GTK4 4.22.4, WebKitGTK 6.0 2.52.6, systemd 259, polkit
  127, glibc 2.43; Plasma 6.6 on Kubuntu), Linux Mint 27 (on Ubuntu
  26.04, Cinnamon 6.8).
- Minimum versions of the components: QEMU 9.0 (`mapped-ram`), GTK4 4.14
  (the tray does not compile against 4.8, E132) and WebKitGTK 6.0 2.40
  (Wails v3.1.0; 2.50 is the lowest one tried), polkit 122 (JavaScript
  rules), glibc 2.34 (the build below, E135). For systemd, nftables and the kernel no
  minimum is known; the documentation names the lowest checked ones
  (systemd 257, nftables 1.1.3, kernel 6.12) and says so.
- Package: one file `hlab_X.Y.Z-1_amd64.deb` for all of them, built with
  `dpkg-deb --build --root-owner-group` in a `debian:13` container (glibc
  2.41, GTK4 4.18.6, `libwebkitgtk-6.0-dev` 2.54.3; Go from go.dev in the
  version of `go.mod`; Node.js as in "Stack"). A tray built there starts
  on Debian 13 and Ubuntu 26.04 (E135). The container runs with podman on a development machine and
  as a container job in CI. The dependencies carry the minimum versions
  (`qemu-system-x86 (>= 1:9.0)`, `qemu-utils`, `libgtk-4-1 (>= 4.14)`,
  `libwebkitgtk-6.0-4 (>= 2.40)`, `polkitd (>= 122)`, `systemd`,
  `ca-certificates`, and what `dpkg-shlibdeps` adds for the tray, glibc
  included; no dependency on NetworkManager, systemd-resolved or
  nftables, E135).
- Package test VMs: the official cloud images
  `cloud.debian.org/images/cloud/trixie/latest/debian-13-genericcloud-amd64.qcow2`
  (with `SHA512SUMS`) and
  `cloud-images.ubuntu.com/resolute/current/resolute-server-cloudimg-amd64.img`
  (with `SHA256SUMS`), downloaded and cached by the test.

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
  (downloaded by `task openapi` from `https://docs.hetzner.cloud/cloud.spec.json`),
  OpenAPI 3.1.2 pinned by SHA-256 in `api/openapi.lock`; settles the
  request and response shapes, error codes and HTTP statuses hlab serves.
- Hetzner API OpenAPI description (Storage Boxes):
  `%LocalAppData%\hlab\openapi\hetzner.spec.json` (downloaded by
  `task openapi` from `https://docs.hetzner.cloud/hetzner.spec.json`, a
  copy from after 2026-04-21), OpenAPI 3.1.2 pinned by SHA-256 in
  `api/hetzner-openapi.lock`; settles the same for `/hetzner/v1`.
- RFB protocol 3.8 (RFC 6143) for the server console, as noVNC 1.7.0
  speaks it (`research/server-console.md`).

## Accounts and secrets

What the user has to provide before the implementation runs. Values never
appear here, only names.

- No account is needed to build, run or test HLab; API tokens are
  generated locally. The project has no environment variables with secrets
  and no `.env.example`.
- Publishing (phase 30 and `/wcc:project`) and, from milestone 2, the
  push of the milestone branch at the close of a phase: the user's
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
- Linux development machine (milestone 2): CachyOS or Arch Linux, x86-64,
  KDE Plasma 6 under Wayland, `/dev/kvm` usable and nested virtualization
  on (for the package test VM), at least 16 GB RAM and 100 GB free disk;
  packages `qemu-system-x86`, `qemu-img`, `gtk4`,
  `webkitgtk-6.0`, `libx11`, `polkit`, `base-devel`, `go`, `nodejs`, `npm`, `go-task`,
  `golangci-lint`, `github-cli`, `hcloud`, `opentofu`, `ansible-core`
  with the collection, `rsync`, `borg`, `smbclient`, `cifs-utils`,
  `lftp`, and Playwright's Chromium. On this machine the tools come
  from pacman and may be newer than the versions in "Stack"
  (checked 2026-12-15: Go 1.27.5, Task 3.55.0, golangci-lint 2.16.0,
  hcloud 1.72.1, OpenTofu 1.13.11, uv 0.13.15). Arch installs Task as `go-task`; a link `task` on the PATH
  points to it.
  Build targets on Linux: `bin/hlabd`, `bin/hlab`, `bin/hlab-tray`,
  `bin/hlab-agent`; the Windows programs are cross-compiled for the
  build check only (the Windows tray needs no cgo).
  From phase 39 also `podman` (rootless, as the distribution packages
  it), which builds the `.deb` in its
  container; the user installs it before phase 39 starts.
- Test machine (its Windows VM from phase 44, its Linux VMs from phase
  42; TM-01 to TM-08, DEB-10): a physical PC
  with an Intel processor and 64 GB RAM that belongs to Claude alone,
  with CachyOS and KDE Plasma installed by the user, hardware
  virtualization and nested virtualization on. Claude Code runs on it
  under an account of its own that may use `sudo` without a password,
  so no step on this machine waits for the user; the machine holds
  nothing else of the user's. It is also the Linux development machine:
  phases run on it, and it replaces the two development machines that
  were Hyper-V VMs on the user's Windows host (CachyOS, Kubuntu 26.04)
  and the hand-made release-check VMs for Linux. It needs the packages of
  the Linux development machine above and the installation media of the
  checked systems, which the commands of TM-01 and TM-03 download and
  cache. Once, the user logs it in: Claude Code, the GitHub CLI and git
  over SSH with a key of this machine (phases push the milestone branch
  and read CI from here; publishing stays with `/wcc:project`), and the
  hcloud contexts of "Accounts and secrets" where the user wants them
  used. For the Windows VM the user puts a Windows 11 ISO (x64, with
  the edition Pro) on its disk; its path is the environment variable
  `HLAB_WINDOWS_ISO` (no secret; `.env.example` lists the name), and
  without the file the commands of the Windows VM stop and say so.
  Licence and activation are the user's.
  - Development VMs (TM-01, TM-02): one per checked system (CachyOS with
    KDE Plasma, Kubuntu 26.04, Ubuntu 26.04 with GNOME, Debian 13 with
    Xfce, Linux Mint 27 with Cinnamon), created fresh by a command, set
    up by the commands of `docs/development/setup.md`, with nested
    virtualization, so the dev cloud runs one level deep as it did on the
    former development machines. The full `task e2e` runs inside each,
    without its package tests.
  - The package tests (`test/archpkg`, `test/debpkg`) run once, directly
    on the test machine, so their test VM is a first-level guest.
  - Desktop VMs (TM-03 to TM-05): one per checked desktop, a fresh
    installation without development tools; the built package is
    installed as a user would. They are operated and photographed from
    the test machine.
  - Windows VM (from phase 44; TM-06 to TM-08): one Windows 11 Pro
    guest under QEMU/KVM with Secure Boot (OVMF) and a TPM (swtpm),
    installed unattended from the user's unmodified ISO with an answer
    file on a second medium, with Hyper-V, WSL2 with Ubuntu, the tools
    of the Windows development machine above and the dev service, and
    reached over SSH; the servers of its dev cloud are Hyper-V VMs at
    the second nesting level. The full Windows `task e2e` runs inside
    it, in the desktop session of an automatically logged-on account,
    for a commit the test machine hands over from its own checkout.
    Conditions from the experiments (EXPERIMENTS.md E163 to E166):
    - the CPU model is written out and hides nested MBEC, without which
      Hyper-V in the guest does not start on this kernel:
      `-cpu host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_time,hv_vpindex,hv_synic,hv_stimer,hv_tlbflush,hv_ipi,hv_frequencies,hv_runtime,hv_evmcs,hv_emsr_bitmap,hv_tlbflush_direct,hv_tlbflush_ext,hv_stimer_direct,hv_xmm_input,hv_apicv,hv_reenlightenment,-vmx-mbec`;
      never `hv_passthrough`. The full list of enlightenments is what
      brings the suite from 4 h 49 min to 1 h 55 min;
    - more than 32 GB RAM for the guest: 48 GB is the size phase 44
      starts with (32 GB ran out of memory for servers in a full run).
      With that the Windows VM has the machine to itself: no other VM
      of the test machine and no dev cloud on the test machine run
      beside it;
    - 12 vCPUs; pinning them to the P-cores is optional (no measured
      effect);
    - a sparse disk of 1 TiB, because hlab asks for 40 GB free beyond
      its reserve per server;
    - in the guest, restarts by Windows Update and automatic device
      encryption (BitLocker) are switched off;
    - Windows stays unactivated unless the user activates it; the answer
      file carries only Microsoft's published generic key that selects
      the edition. The guest account's password is generated per VM and
      kept in a file beside the VM, readable by Claude's account only,
      never in the repository;
    - additional packages on the test machine: `swtpm`, `edk2-ovmf`,
      `virt-firmware`, `xorriso`, `socat`.
    Checked with the German consumer ISO of build 26300.9457; other
    languages and builds are not checked. Not shown before phase 44: a
    full green run, a fresh installation under this CPU line, and the
    whole chain from the ISO to the dev service in one go.
  - How the Linux VMs are created, operated and photographed, from
    the second feasibility experiment (EXPERIMENTS.md E179 to E187):
    - every Linux VM is installed from the distribution's own
      installation medium, downloaded from the distribution's site or
      an official mirror, checked against the published SHA-256 sum
      and cached below `~/vm/`. The live system or installer boots
      with its own kernel and initrd under OVMF without Secure Boot;
      where it has no answer file, a root shell on a serial socket
      (`systemd.debug_shell=ttyS0`) takes the scripts. Per system:
      Ubuntu 26.04 by autoinstall from a seed medium; Debian 13 with
      Xfce by preseed (never a backslash in `late_command`); Kubuntu
      26.04 by its installer Calamares with a preset configuration,
      driven by key presses through QEMU's control socket (QMP);
      Linux Mint 27 by the engine of its live installer, run from a
      script without its window (12 GB RAM during the installation);
      CachyOS by its own command-line installer in headless mode with
      ext4 (its btrfs choice is broken in 0.13.1), plus SSH through
      `ufw` and autologin for `plasmalogin` written by a script;
    - every installation ends in the desktop's default session with
      autologin (Plasma and GNOME on Wayland, Cinnamon and Xfce on
      X11) and gets SSH with a key generated per VM and `sudo` without
      a password. The guest account is `tester`, never `hlab`: an
      account of that name owns the group `hlab` and would never see
      the notice for a user outside it;
    - a development VM is that installation plus the steps of
      `docs/development/setup.md`: `-cpu host` (the CPU line of the
      Windows VM is not needed), 24 GB RAM, 8 vCPUs, a sparse disk of
      1 TiB; two of them run at a time. The appliance and server
      images are cached on the test machine, so a fresh VM does not
      download them again. Estimate: about 110 minutes per system, 4
      to 6 hours for all five;
    - a desktop VM has 10 GB RAM, 4 vCPUs, a sparse disk of 120 GiB
      (Plasma needs about 8.1 GB, and a server needs 90 GiB free with
      hlab's default reserves; EXPERIMENTS.md E194), the standard
      VGA device at 1280×800, a USB tablet and a USB keyboard. The
      package is installed over SSH; the screen is read with QMP
      `screendump` and operated with QMP pointer and key events, the
      same on Wayland and X11 and with nothing installed in the guest
      for it. The tray icon is found in the panel by its colour, with
      the window closed; the menu opens by a left click on GNOME and a
      right click elsewhere;
    - the test machine needs no packages beyond those of the Windows
      VM.
    Not shown before phase 42: a green full run in a nested Linux
    guest (the one tried hung in the test harness after 107 tests,
    E185), the developer guide's setup inside a Debian-family or
    CachyOS desktop guest, LUI-01 in a Plasma development VM, two
    VMs side by side. Not shown before phase 43: the console window,
    the notice on KDE Plasma, GNOME and Cinnamon, and TM-05 in a VM
    created this way.
- Windows machine with Hyper-V (as above): the user ran the Windows
  end-to-end tests of milestone 2 there after phase 31 and in phase 38.
  From phase 44 they run in the Windows VM of the test machine, and
  the user's Windows machine is not needed for `task e2e` any more;
  phases never run there. What stays on the user's Windows machine are
  the release checks in the hand-made test VMs below, with the
  installer suite (`task e2e:elevated`).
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
  - Linux: hlabd runs as root (bridge, TAP devices, routes, resolver,
    trust store, QEMU). Once per machine the user runs
    `sudo scripts/dev-setup.sh` (ARCHITECTURE.md "sysint/linux"), which
    registers `hlabd-dev.service` and the group `hlab-dev` with the user
    as member, and allows that group to mount and unmount SMB shares
    below `/run/hlab-dev/mnt` through `sudo` without a password (mounting
    needs root; only the end-to-end test of LHOST-10 uses it); the user
    logs in again so the group takes effect. The script is self-contained
    and part of phase 31; the user runs it when `/wcc:project` stops
    after phase 31, before phase 32 starts. After
    that, phases build, start and stop the dev service and run all tests
    without root rights. The package tests run as root only inside their
    own test VM. A blocking host firewall is the user's to open with the
    command hlab names.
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
  - Linux (from phase 43): the release checks for Linux run on the test
    machine in the VMs its commands create (above). Until then they ran in
    five Hyper-V VMs the user installed by hand on the Windows host
    (`release-check-linux` with CachyOS, and one each with Ubuntu 26.04,
    Kubuntu 26.04, Linux Mint 27 and Debian 13 with Xfce); those are no
    longer needed.


## Repository

- Host: `https://github.com/webcodingcat/hlab`, public
- Tool: `gh` logged in with the scopes `repo` and `workflow`
- Licence: Apache-2.0
- CI: `.github/workflows/ci.yml`, on pushes to `main` and `wcc/milestone-*`
  and on pull requests against `main`: `task build`, `task test`, `task lint`, frontend unit
  tests and the installer build; end-to-end tests stay local

- Repository `https://github.com/webcodingcat/hlab`, public, Apache-2.0
  (`LICENSE` in the root).
- From phase 31: the same workflow also runs build, Go unit tests,
  linter and frontend unit tests on a GitHub-hosted `ubuntu-latest`
  runner for Linux (with the GTK4 and WebKitGTK development packages for
  the tray), and from phase 37 the package build in the
  `archlinux:base-devel` container; `release.yml` then also publishes
  `hlab-X.Y.Z-1-x86_64.pkg.tar.zst`, listed in `SHA256SUMS.txt`.
- From phase 39: the workflow also builds the `.deb` in a `debian:13`
  container job, and `release.yml` also publishes
  `hlab_X.Y.Z-1_amd64.deb`, listed in `SHA256SUMS.txt`.
- CI: GitHub Actions on GitHub-hosted `windows-latest` runners, workflow
  `.github/workflows/ci.yml`, on every push to `main` and to a milestone
  branch `wcc/milestone-*` and every pull request against `main`: build (`task build`), Go unit tests (`task test`), linter
  (`task lint`), frontend unit tests and the installer build, with the newest
  release of each tool's major version and caches for Go modules, the Go
  build and npm; independent jobs run in parallel. End-to-end tests and the
  elevated installer suite stay local (IDEA.md constraints).
- Workflow `.github/workflows/release.yml` on a pushed tag `vX.Y.Z`:
  `task installer VERSION=X.Y.Z`, then a GitHub release named `vX.Y.Z`
  with `hlab-X.Y.Z.msi`, `hlab-setup-X.Y.Z.exe` and `SHA256SUMS.txt`. The
  setup programs are not signed; the user guide explains the SmartScreen
  warning.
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
  `hlab-setup-X.Y.Z.exe` and `SHA256SUMS.txt`, and from v0.2.0
  `hlab-X.Y.Z-1-x86_64.pkg.tar.zst` and `hlab_X.Y.Z-1_amd64.deb`
- Before the tag of a version from v0.2.0 on: the full Windows
  `task e2e` in the Windows VM of the test machine (TM-07, TM-08), the
  full run on the test machine in the development VMs of
  all checked systems with the package tests (TM-02, DEB-10) and the tray
  check (TM-03, TM-05) are green for the commit, and the user has looked
  at the screenshot sheet (TM-04).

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
- D2 Command reference: `docs/commands.md`, every `hlab` command and
  flag with an example, and a section `hlab mcp` with every tool and a
  configuration example for Claude Code and Claude Desktop.
- D3 Configuration reference: `docs/configuration.md`, every key of
  `settings.toml`, the custom server types file, the custom storage box types file and the catalog files.
- D4 Known deviations from Hetzner: `docs/deviations.md`, for users: short
  prose grouped by topic (servers, images and backups, volumes, networks
  and IPs, firewalls, DNS, load balancers and certificates, storage boxes,
  projects and server types, WSL2), saying what a user notices and what is not
  available, without routes or endpoint lists; about 350 lines at most.
- D5 Help inside the program: one help text per tray view in
  `ui/frontend/src/help/<view>.md`, shown by the help button.
- D6 Developer guide: `docs/development/`, for outside contributors: `setup.md`
  (tools, `dev-setup.ps1`), `build-and-test.md` (Taskfile targets, unit,
  e2e, elevated suite), `components.md` (overview linking to the code),
  `adding-a-resource.md` (a new resource module step by step),
  `release-checks.md` (setting up the test VMs, two with Windows, from
  milestone 2 the Linux checks and the Windows run on the test machine,
  and what runs in
  which, from phase 16), `releasing.md` (CI, tagging and publishing a
  release, from phase 30),
  `api-coverage.md` (every endpoint hlab serves, every endpoint or
  behaviour that differs from Hetzner with its route, and every
  `unsupported_error`).
- From milestone 2 every document covers both hosts (DOC-09): D1 gains
  installation on Arch/CachyOS, the group `hlab`, removal and the delete
  command; D3 the Linux paths; D4 a topic "Linux host" (no WSL2, names
  without systemd-resolved, browsers and the trust switch, saved state
  after a QEMU update, speed without KVM); D6 `setup.md` the Linux
  machine and `dev-setup.sh`, `build-and-test.md` the end-to-end tests
  against QEMU and the package tests, `releasing.md` the package.
- From phase 39 the Debian family: D1 gains installation with
  `apt install ./<file>`, `apt remove` and `apt purge`, the checked
  systems and desktops, and the components with their minimum versions
  (DOC-11); D4 under "Linux host" the desktops without a tray icon; D6
  `setup.md` the development machine on each checked system with
  commands to copy and the test machine (DOC-12; from phase 44 with its
  Windows VM, from phase 42 with its Linux VMs), `build-and-test.md`
  from phase 44 the Windows run in that VM,
  `release-checks.md` from phase 44 the Windows run and from phase 43
  the Linux checks on the test machine (DOC-10), `releasing.md` the `.deb`, and a new
  `building-from-source.md`: building and installing hlab from source on
  Linux with the minimum versions (DOC-13).
