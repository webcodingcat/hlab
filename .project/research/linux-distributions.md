# Research: Debian-family Linux hosts (Debian, Ubuntu, Kubuntu, Linux Mint)

Corrected by experiments on 2026-12-18 (`EXPERIMENTS.md` E132 to E136): the tray needs GTK 4.14, not 4.8, so the `.deb` is built on Debian 13 and Debian 12 is below the floor; Ubuntu 26.04 needs no AppArmor profile for the web view.

Researched 2026-12-18 (every "read" date below is this day unless stated). Marks: **[F]** read at the
source named, **[I]** my inference or general knowledge not re-read today, **[X]** can only be settled
by an experiment on a real install. Package versions are the newest entries in the archives today
(security/updates pocket where one exists). "Arch" means the values in `linux-host.md` (read 2026-12-14).
Wails facts come from the module source of v3.1.0 in the local Go module cache
(`github.com/wailsapp/wails/v3@v3.1.0`, the version hlab pins) and from its docs.

## 0. Summary of what matters for scope

- Supported today: Debian 13 (stable) and 12 (oldstable, LTS), Ubuntu 22.04 / 24.04 / 26.04 LTS and 26.10 (interim), Kubuntu 24.04 / 26.04 / 26.10, Linux Mint 21.x / 22.x / **27 (released today, 2026-12-18)**, LMDE 7.
- Hard floors from the Wails tray (GTK 4.8, WebKitGTK 2.40) and polkit JavaScript rules exclude Ubuntu 22.04 and Mint 21.x (GTK 4.6.9, polkit 0.105, QEMU 6.2). Debian 12 (GTK 4.8.3) sits exactly on the Wails floor.
- Oldest QEMU on a candidate release is 7.2 (Debian 12) and 8.2.2 (Ubuntu 24.04): both lack `mapped-ram` (needs 9.0); Debian 12 also lacks the `file:` migration transport (needs 8.2).
- The tray icon needs a StatusNotifier host: present on KDE, Xfce, Cinnamon (via xapp-sn-watcher), Ubuntu's GNOME; **absent** on stock Debian GNOME and on MATE (Debian 13 / Ubuntu 26.04 no longer ship `mate-sntray-plugin`).

## 1. Releases, bases and end of support

| System | Release | Released | Support ends | Base | Source (read) |
|---|---|---|---|---|---|
| Debian | 13 trixie (stable), 13.8 on 2026-11-21 | 2025-08-09 | full support 2028-08-09, LTS 2030-06-30, ELTS 2035-06-30 | | [debian.org/releases](https://www.debian.org/releases/), [endoflife.date](https://endoflife.date/api/debian.json) [F] |
| Debian | 12 bookworm (oldstable), 12.15 on 2026-07-11 | 2023-06-10 | full support ended 2026-07-11, **LTS until 2028-06-30**, ELTS 2033-06-30 | | same [F] |
| Debian | 11 bullseye | 2021-08-14 | ended 2026-08-31 (LTS over; ELTS 2031-06-30) | | endoflife.date [F]; not a target |
| Debian | 14 forky | not yet released ("no release date set") | | | debian.org/releases [F] |
| Ubuntu | 22.04 LTS jammy (22.04.5) | 2022-04-21 | standard May 2027 (ESM 2032) | | [ubuntu.com release cycle](https://ubuntu.com/about/release-cycle), endoflife.date [F] |
| Ubuntu | 24.04 LTS noble (24.04.5 on 2026-09-10) | 2024-04-25 | standard May 2029 | | same [F] |
| Ubuntu | 26.04 LTS resolute (26.04.1 on 2026-08-27) | 2026-04-23 | standard May 2031 | | same [F] |
| Ubuntu | 26.10 stonking (latest interim) | 2026-10-15 | July 2027 | | same [F] |
| Ubuntu | 25.10 questing | 2025-10-09 | ended 2026-07-09 | | endoflife.date [F] |
| Kubuntu | 24.04 LTS | with Ubuntu | not found on any page I could read; Ubuntu says flavour cycles "may differ" | Ubuntu 24.04 | [release cycle](https://ubuntu.com/about/release-cycle) [F]; 3 years (April 2027) is my guess [I] |
| Kubuntu | 26.04 LTS | 2026-04-23 | security/critical fixes through **April 2029** | Ubuntu 26.04 | [Kubuntu release notes](https://kubuntu.org/news/kubuntu-26-04-release-notes/) [F] |
| Kubuntu | 26.10 | 2026-10 | interim, as Ubuntu 26.10 [I] | Ubuntu 26.10 | [discourse](https://discourse.ubuntu.com/t/kubuntu-26-10-is-out-whats-actually-on-the-iso/89576) title only [F] |
| Linux Mint | **27 "Adrien"** (Cinnamon, MATE, Xfce) | **2026-12-18** (blog post dated today) | "supported until 2031" | Ubuntu 26.04 "Resolute", kernel 7.0, Cinnamon 6.8 | [blog.linuxmint.com](https://blog.linuxmint.com/), [what's new](https://www.linuxmint.com/rel_adrien_whatsnew.php), [download_all](https://linuxmint.com/download_all.php) [F] |
| Linux Mint | 22.3 "Zena" (also 22.2 Zara, 22.1 Xia, 22 Wilma) | 22.3: 2026-01-11 (endoflife.date) | April 2029 | Ubuntu 24.04 | download_all, [endoflife.date](https://endoflife.date/api/linuxmint.json) [F] |
| Linux Mint | 21.3 "Virginia" (21.x) | 2024-01-12 | April 2027 | Ubuntu 22.04 | same [F]; excluded by the floors in section 0 |
| LMDE | 7 "Gigi" (Cinnamon only) | 2025-10-14 | "LTS", **no end date stated** | Debian 13 | download_all, endoflife.date (eol false) [F]; end date unclear |

Notes: Debian 12 full support ended five months ago; it is supported only by the LTS team now (security
updates for the architectures and packages the LTS team covers). WebKitGTK updates for bookworm are
present in the archive today (2.50.6-1~deb12u2, section 2). Mint 27 is brand new: only its release page and
what's-new page exist; the Cinnamon default session is not stated in the release text (section 4).

## 2. Package versions per release

Read from packages.debian.org / packages.ubuntu.com exact-name searches and sources.debian.org on 2026-12-18 [F].
Mint inherits its base (Mint 22.x = noble, 27 = resolute, LMDE 7 = trixie); Mint adds its own repo
(Cinnamon, XApp) but does not replace these libraries [I].

| Package (Debian / Ubuntu names) | Arch (ref.) | Debian 12 | Debian 13 | Ubuntu 22.04 | Ubuntu 24.04 | Ubuntu 26.04 | Ubuntu 26.10 |
|---|---|---|---|---|---|---|---|
| `qemu-system-x86` (also `qemu-utils` = qemu-img, same source) | 11.1.4 | 1:7.2+dfsg-7+deb12u18 (backports 10.0.2) | 1:10.0.13+ds-0+deb13u1 (backports 11.1.4) | 1:6.2+dfsg-2ubuntu6.31 | 1:8.2.2+ds-0ubuntu1.18 | 1:10.2.1+ds-1ubuntu3.3 | 1:11.0.3+ds-2ubuntu2 |
| GTK4 `libgtk-4-1` (dev: `libgtk-4-dev` [I]) | 4.24.2 | 4.8.3 | 4.18.6 | 4.6.9 | 4.14.5 | 4.22.4 | 4.24.1 |
| WebKitGTK 6.0 `libwebkitgtk-6.0-4` (dev: `libwebkitgtk-6.0-dev`) | 2.54.4 | 2.50.6-1~deb12u2 | 2.54.3-1~deb13u1 | 2.50.4 | 2.52.6 | 2.52.6 | 2.52.6 |
| systemd | 262.2 | 252.39 | 257.13 | 249.11 | 255.4 | 259.9 | 261.3 |
| polkit `polkitd` | 128 | 122-3 | 126-2 | 0.105-33 | 124-2ubuntu1 | 127-2ubuntu1.1 | 127-3 |
| nftables | 1.1.7 | 1.0.6-2+deb12u2 | 1.1.3-1 | 1.0.2-1ubuntu3.1 | 1.0.9-1ubuntu0.1 | 1.1.6-1 | 1.1.6-1 |
| glibc `libc6` | (rolling, >= 2.43) | 2.36 | 2.41 | 2.35 | 2.39 | 2.43 | 2.44 |
| Go `golang-go` (hlab needs 1.27 per go.mod) | 1.27.5 | 1.19 (bpo 1.23) | 1.24 (bpo 1.27) | 1.18 | 1.22 | 1.26 | 1.27 |
| Kernel (release notes) | 7.3.x | 6.1 | 6.12 | n/a | 6.8 (HWE 6.14/6.17) | 7.0 | n/a |

Sources: [sources.debian.org qemu](https://sources.debian.org/api/src/qemu/); Debian: `packages.debian.org/search?keywords=<name>&searchon=names&exact=1&suite=all&section=all` for libgtk-4-1, libwebkitgtk-6.0-4, libwebkitgtk-6.0-dev, systemd, polkitd, nftables, libc6, golang-go; Ubuntu: same URL pattern on `packages.ubuntu.com`; Debian 13 kernel/systemd/glibc: [release notes](https://www.debian.org/releases/stable/release-notes/whats-new.en.html); Ubuntu kernel: [24.04 notes](https://documentation.ubuntu.com/release-notes/24.04/), 26.04 kernel 7.0 per [register](https://www.theregister.com/2026/04/24/ubuntu_resolute_raccoon/) result snippet. All [F]. Ubuntu 22.04 qemu `qemu-system-x86` 6.2 and kernel are read from the same pages. Arch values from `linux-host.md`.

Is it below what hlab uses on Arch? Yes on every row for every release; the question is what hlab actually needs.

### 2a. QEMU features hlab uses and the first QEMU version that has them

| Feature (from `linux-host.md`) | First QEMU | Source | Debian 12 (7.2) | Debian 13 (10.0) | Ubuntu 24.04 (8.2) | Ubuntu 26.04 (10.2) |
|---|---|---|---|---|---|---|
| `-incoming defer`, `migrate-incoming` | 2.3 (command) | [migration.json v11.1.4](https://gitlab.com/qemu-project/qemu/-/raw/v11.1.4/qapi/migration.json) [F] | yes | yes | yes | yes |
| `migrate` with `channels` (`MigrationChannel`) | 8.1 | same [F] | no | yes | yes | yes |
| `file:` migration transport (`FileMigrationArgs`) | 8.2 | same [F] | **no** (older transports: `exec:`, `fd:`, `unix:` [I]) | yes | yes | yes |
| `mapped-ram` capability (needs `multifd`, which exists since 4.0) | **9.0** | same [F] | **no** | yes | **no** | yes |
| `direct-io` migration parameter | **9.1** | same [F] | no | yes | no | yes |
| `scsi-hd` `device_id` property (VPD 0x83 vendor-specific designator), plus `vendor`/`product` | 4.0 (device_id) | [patch thread](https://lore.kernel.org/all/20190125174653.4604-3-kwolf@redhat.com/), deprecation doc via search [F, via mirrors] | yes | yes | yes | yes |
| `block_set_io_throttle` with `id` | 2.8 (`device` deprecated since 2.8) | [deprecated](https://www.qemu.org/docs/master/about/deprecated.html), block-core.json [F per linux-host.md] | yes | yes | yes | yes |
| `blockdev-backup` (live copy) | 2.3; `drive-backup` deprecated 6.2 | linux-host.md [F] | yes | yes | yes | yes |
| migration status `failing` | 11.0 | migration.json [F] | no | no | no | no (11.0.3 on 26.10 yes) |

Consequence [I]: on Debian 12 and Ubuntu 24.04 the saved-state design in `linux-host.md` section 3 (`migrate` to `file:` with `mapped-ram`)
does not exist. Ubuntu 24.04 can use a plain `file:` migration (slower and larger, no direct I/O, single stream); Debian 12 would need `exec:` or `fd:` (not verified how well they resume). Everything else in the research list works on QEMU 7.2 and later. Not checked: whether the Debian/Ubuntu builds enable `io_uring` (Debian 13 qemu-system-x86 depends on `liburing2` [F], bookworm not checked); use `aio=threads` as a fallback.

### 2b. QEMU package set on Debian/Ubuntu [F, Debian trixie page]
[packages.debian.org/trixie/qemu-system-x86](https://packages.debian.org/trixie/qemu-system-x86): Depends `qemu-system-common`, `qemu-system-data`, `seabios`, `ipxe-qemu`, libraries; Recommends `ovmf`, `qemu-utils`, `qemu-block-extra`, `qemu-system-gui`; no `/etc/apparmor.d` files, binaries `/usr/bin/qemu-system-x86_64`, `/usr/bin/kvm` ([file list](https://packages.debian.org/trixie/amd64/qemu-system-x86/filelist)). `qemu-img` is in **`qemu-utils`** (Recommends only, so declare it as Depends). OVMF is a **separate package `ovmf`** with `/usr/share/OVMF/OVMF_CODE_4M.fd`, `OVMF_VARS_4M.fd` and descriptors `/usr/share/qemu/firmware/{40-edk2-x86_64-secure-enrolled,50-edk2-x86_64-secure,60-edk2-x86_64}.json` ([ovmf file list](https://packages.debian.org/trixie/all/ovmf/filelist)): same advice as on Arch, read the descriptors, do not hard-code paths. Ubuntu 24.04 qemu-system-x86 file list also has no apparmor files ([noble file list](https://packages.ubuntu.com/noble/amd64/qemu-system-x86/filelist)) [F]. Whether VNC (`-vnc unix:`) is built into the Debian binary: not checked [X].

## 3. Wails v3.1.0 on Linux

| Question | Answer | Source |
|---|---|---|
| Version | v3.1.0 stable, 2026-11-01 (the one hlab pins; newest stable per `linux-host.md`, read 2026-12-14; not re-read today) | linux-host.md |
| Default stack | GTK4 + WebKitGTK 6.0, cgo `#cgo linux pkg-config: gtk4 webkitgtk-6.0` | `pkg/application/linux_cgo.go:17` in module [F]; [Linux guide](https://docs-preview.wails.io/guides/build/linux/) [F] |
| Minimum versions | GTK 4.8 and WebKitGTK 2.40 (the purego notes say Debian 12 is "the oldest distro shipping WebKitGTK 6.0" and the cgo build "refuses to start" on older GTK4); `GtkFileDialog` needs 4.10 (fallback exists); fractional scale needs 4.14 | [PUREGO_LINUX.md](https://raw.githubusercontent.com/wailsapp/wails/v3.1.0/v3/pkg/application/PUREGO_LINUX.md) [F] |
| GTK3 / WebKit2GTK 4.1 | still a build option in v3.1.0: `-tags gtk3`, pkg-config `gtk+-3.0 webkit2gtk-4.1 gdk-3.0` (`linux_cgo_gtk3.go:18`); docs list Ubuntu 22.04 and Debian 12 as its audience and say the tag "will be removed in v3.1" (v3.1.0 still contains it). In GTK3 mode `setIcon` works and `GDK_BACKEND=x11` is forced when the session type is x11/unset | module source [F]; guide [F] |
| Runtime packages (Debian/Ubuntu names) | `libgtk-4-1`, `libwebkitgtk-6.0-4`, `libjavascriptcoregtk-6.0-1`, `libsoup-3.0-0`, `libglib2.0-0` (the last is `libglib2.0-0t64` on Debian 13 / Ubuntu 24.04+). `libwebkitgtk-6.0-4` itself depends on `bubblewrap`, `xdg-dbus-proxy`, gstreamer parts | `linux_purego_lib.go:178` [F]; [libwebkitgtk-6.0-4 on trixie](https://packages.debian.org/trixie/libwebkitgtk-6.0-4) [F] |
| Build packages | `libgtk-4-dev` [I], `libwebkitgtk-6.0-dev` (exists on Debian 12/13, Ubuntu 22.04/24.04/26.04/26.10) [F], `build-essential`, `pkg-config` | package searches [F] |
| System tray | pure Go over D-Bus: **StatusNotifierItem** (`org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem`) + dbusmenu. **No libayatana-appindicator.** Icon is sent as `IconPixmap` (no theme lookup); `IconName` empty; `ItemIsMenu=false`: primary click arrives as `Activate`, secondary as menu `opened`. Hosts that need a `Menu` property (GNOME AppIndicator extension) get one. | `systemtray_linux.go:606-760` in module [F]; `linux-host.md` section 10 |
| X11 vs Wayland | window move/position and always-on-top are no-ops on Wayland (as in the cgo backend); X11-only global shortcuts; NVIDIA blank window: Wails sets `WEBKIT_DISABLE_DMABUF_RENDERER=1` automatically when it sees the NVIDIA module; single instance works on both (session bus) | PUREGO_LINUX.md, Linux guide, `linux-host.md` [F] |
| WebKitGTK 6.0 sandbox | the bubblewrap sandbox is **always on** in the 6.0 API (`webkit_web_context_set_sandbox_enabled` removed; "always enabled, with no API function to disable it", fixed 2023-01-18). Wails v3.1.0 contains no sandbox code (grep of `pkg/`). See section 7 for the Ubuntu consequence. | [WebKit bug 220117](https://bugs.webkit.org/show_bug.cgi?id=220117) [F] |
| Building a .deb | Wails' own template runs `wails3 tool package -format deb -config ./build/linux/nfpm/nfpm.yaml` (nfpm); the template's `nfpm.yaml` and dependency list I could not read (404 at that path) | [Taskfile.yml v3.1.0](https://raw.githubusercontent.com/wailsapp/wails/v3.1.0/v3/internal/commands/build_assets/linux/Taskfile.yml) [F] |

**Old-glibc build [I; general rule, not re-read at a primary source today]:** a binary links to symbol versions of the glibc it was
built against and runs on that glibc or newer, never older. The usual practice is to build in a container of the **oldest supported
release**: `debian:12` (glibc 2.36, GTK 4.8.3 and `libwebkitgtk-6.0-dev` 2.50.6 are in bookworm) with Go from `actions/setup-go` or the golang tarball
(bookworm's own Go is 1.19, hlab needs 1.27). That binary runs on Debian 12/13, Ubuntu 24.04/26.04/26.10 (glibc 2.39/2.43/2.44) and on Mint 22/27, LMDE 7.
It does not run on Ubuntu 22.04 (glibc 2.35 < 2.36) and Ubuntu 22.04 lacks GTK 4.8 anyway. Building the tray on the GitHub `ubuntu-latest` runner (Ubuntu 24.04, glibc 2.39, per `linux-host.md`) would
raise the floor to Ubuntu 24.04 / Debian 13. Pure-Go binaries (`hlabd`, `hlab`, `hlab-agent`, `CGO_ENABLED=0`) have no glibc floor [I]. The Wails docs give no glibc guidance (Linux guide [F]).
Library sonames are the same across the targets (`libwebkitgtk-6.0.so.4`), so one binary can serve all [I]. Package-name pitfall [I]: libraries renamed with a `t64` suffix in Debian 13 / Ubuntu 24.04 (for example `libglib2.0-0t64`, seen in the trixie page above); a hand-written `Depends` must use the alternative `libglib2.0-0t64 | libglib2.0-0` or leave glib to the GTK dependency. `libgtk-4-1` and `libwebkitgtk-6.0-4` keep their names.

## 4. Tray icons (StatusNotifierItem host) per desktop and session defaults

Wails needs a **StatusNotifierWatcher on the session bus**; without one registration fails and no icon appears (`register()` error path in `systemtray_linux.go:678`, `linux-host.md` says it re-registers when a watcher appears).

| Desktop | Versions (Debian 12 / 13 / Ubuntu 24.04 / 26.04) | SNI host out of the box | Left click (Activate) and menu | Default session | Source |
|---|---|---|---|---|---|
| GNOME, **Debian** | 43.9 / 48.7 / (Ubuntu 46 / 50) | **No.** GNOME Shell has no tray. `gnome-shell-extension-appindicator` 59-4 exists in trixie (Depends `gnome-shell` < 49) but neither `gnome` nor `task-gnome-desktop` depends on or recommends it | extension needed; its click behaviour not tested [X] | Wayland ("used by default in Debian 10 and newer") | [pkg page](https://packages.debian.org/trixie/gnome-shell-extension-appindicator), [gnome](https://packages.debian.org/trixie/gnome), [task-gnome-desktop](https://packages.debian.org/trixie/task-gnome-desktop), [Debian Wayland wiki](https://wiki.debian.org/Wayland) [F]; Debian 12 extension version not read |
| GNOME, **Ubuntu** | 46 (24.04) / 50 (26.04) | **Yes on 24.04**: `gnome-shell-ubuntu-extensions` 46.0 depends on `gnome-shell-extension-appindicator` (>= 57-2~) and the folder `ubuntu-appindicators` is installed; "enabled by default" is [I]. 26.04: `ubuntu-desktop-minimal` depends on `gnome-shell-ubuntu-extensions` ([package page](https://packages.ubuntu.com/resolute/ubuntu-desktop-minimal)) [F] but I could not read the 26.04 package that lists the appindicator dependency [unclear] | click behaviour [X] | 24.04 Wayland (Xorg session selectable) [I]; **26.04 Wayland only** (GNOME 50 cannot start an X11 session; Xwayland stays) | [noble extensions](https://packages.ubuntu.com/noble/gnome-shell-ubuntu-extensions) [F], [discourse listing](https://discourse.ubuntu.com/t/there-are-new-extensions-in-26-04/77586) [F], [ghacks GNOME 50](https://www.ghacks.net/2026/03/20/gnome-50-releases-with-x11-session-support-removed-and-wayland/) result snippet [F] |
| KDE Plasma | Debian 12 **Plasma 5.27.5**; Debian 13 **6.3.6**; Kubuntu 24.04 **5.27.12**; Kubuntu 26.04 **6.6.6**; Kubuntu 26.10 **6.7.5**; Arch 6.8 | **Yes**, native StatusNotifierItem host in both Plasma 5 and 6 [I; not re-read today] | primary click = `Activate`, right click = context menu [I] [X] | Debian 12/13: Plasma Wayland is the documented default ([Debian wiki Plasma 6](https://wiki.debian.org/Plasma%206) via search snippet), exact SDDM pre-selection on trixie not confirmed; **Kubuntu 24.04: X11** default (Wayland unsupported); 24.10-25.04: Wayland default with X11 selectable; **Kubuntu 26.04: Wayland only supported**, `plasma-session-x11` not installed by default | [plasma-desktop versions](https://packages.debian.org/search?keywords=plasma-desktop&searchon=names&exact=1&suite=all&section=all), [Ubuntu](https://packages.ubuntu.com/search?keywords=plasma-desktop&searchon=names&exact=1&suite=all&section=all), [Kubuntu 26.04 notes](https://kubuntu.org/news/kubuntu-26-04-release-notes/), [Kubuntu 24.04 notes (search result)](https://wiki.ubuntu.com/NobleNumbat/ReleaseNotes/Kubuntu) [F] |
| Cinnamon | Debian 12 5.6.8; Debian 13 **6.4.10**; Ubuntu 24.04 6.0.4 (Mint ships its own build); Ubuntu 26.04 6.4.13; 26.10 6.6.9; **Mint 27: 6.8** | **Yes through XApp**: Debian `cinnamon` Recommends `xapp-sn-watcher` (a StatusNotifierWatcher/host that spawns an XApp status icon per item) | XApp icons support activate and menu; dbusmenu fidelity [X] | **X11** by default (Mint 27 beta: "X11 is the default Cinnamon session in the beta"); Wayland "fully supported" in Cinnamon 6.8; Mint 27 final default not stated on the release pages; Cinnamon Wayland "experimental" per Debian wiki | [cinnamon trixie](https://packages.debian.org/trixie/cinnamon), [xapps PR #89](https://github.com/linuxmint/xapps/pull/89) result, [GamingOnLinux](https://www.gamingonlinux.com/2026/11/linux-mint-27-beta-brings-full-wayland-support-to-cinnamon/), [what's new](https://www.linuxmint.com/rel_adrien_whatsnew.php) [F] |
| Xfce | Debian 12 4.18.2; Debian 13 **4.20.4**; Ubuntu 24.04 4.18.4; 26.04 4.20.7 (Mint 27 Xfce also has its own status-tray changes) | **Yes, built into `xfce4-panel`'s systray** ("functionality of xfce4-statusnotifier-plugin integrated into the panel's systray" since 4.15, i.e. 4.16 and later) | Activate and menu supported by the panel's SN code [I] [X] | **X11**; Wayland unsupported ("being worked on upstream" per Debian wiki) | [xfce docs](https://docs.xfce.org/panel-plugins/xfce4-statusnotifier-plugin), [Debian Wayland wiki](https://wiki.debian.org/Wayland) [F] |
| MATE | Debian 12 mate-panel 1.27.0; Debian 13 1.27.1; Ubuntu 24.04 1.27.1; 26.04 1.27.1 (MATE 1.28 not in those archives) | **No built in** (notification area is XEmbed). Optional `mate-sntray-plugin` 0.4.13.1: in Debian 12 and Ubuntu 22.04/24.04, **absent from Debian 13 and Ubuntu 26.04+**. Mint ships `mate-xapp-status-applet` (whether it is in the default Mint MATE panel: not confirmed) | n/a | **X11**; MATE 1.28 has an experimental Wayfire session, Debian wiki lists MATE as unsupported | [mate-sntray-plugin Debian](https://packages.debian.org/search?keywords=mate-sntray-plugin&searchon=names&exact=1&suite=all&section=all), [Ubuntu](https://packages.ubuntu.com/search?keywords=mate-sntray-plugin&searchon=names&exact=1&suite=all&section=all), [MATE 1.28 notes](https://mate-desktop.org/blog/2024-02-27-mate-1-28-released/) result snippet, [xapp status applet](https://community.linuxmint.com/software/view/mate-xapp-status-applet) listing [F] |

Left-click behaviour per host (does `Activate` reach hlab-tray, or does the host show the menu instead) is not documented
anywhere I could read: needs a test on each desktop [X].

## 5. Polkit authentication agent and window icons

### Agent present by default (for the password dialog when a non-member starts `hlabd`)
Read from Debian trixie package relations ([`polkit-1-auth-agent` providers](https://packages.debian.org/trixie/polkit-1-auth-agent)) [F]:
`cinnamon`, `gnome-shell`, `mate-polkit`, `polkit-kde-agent-1` (and lxpolkit, lxqt-policykit, phosh, ukui-polkit, gnome-flashback) provide it.

| Desktop | Agent | Evidence |
|---|---|---|
| GNOME (Debian, Ubuntu) | `gnome-shell` itself (provides `polkit-1-auth-agent`) | package relation above [F] |
| KDE Plasma / Kubuntu | `polkit-kde-agent-1` | same [F]; installed with Plasma (not checked that Kubuntu's metapackage pulls it, assumed) [I] |
| Cinnamon | `cinnamon` provides `polkit-1-auth-agent` (Debian packaging). Mint's own `cinnamon` build not inspected | [F] for Debian, [I] for Mint |
| MATE | `mate-polkit`, a hard Depends of `mate-desktop-environment-core` | [package](https://packages.debian.org/trixie/mate-desktop-environment-core) [F] |
| Xfce | `xfce4` metapackage **Recommends** `mate-polkit`; `xfce4-session` has none | [xfce4](https://packages.debian.org/trixie/xfce4), [xfce4-session](https://packages.debian.org/trixie/xfce4-session) [F]; present on a default install, absent with `--no-install-recommends` |

Terminal use: `pkttyagent` / `systemctl` works without a graphical agent [I].

### Polkit rules format
JavaScript `.rules` came with upstream polkit 0.106; Debian/Ubuntu stayed on **0.105 with the `.pkla` format** until Debian 12 (122) ([Launchpad bug 1086783](https://bugs.launchpad.net/ubuntu/+source/policykit-1/+bug/1086783), [bug 1972654](https://bugs.launchpad.net/ubuntu/+source/policykit-1/+bug/1972654) results) [F]; the old format lives on only in the separate package `polkitd-pkla` on Debian 12. So: Debian 12/13 (122/126) and Ubuntu 24.04/26.04/26.10 (124/127) use JavaScript `.rules` in `/usr/share/polkit-1/rules.d/` [I; 122+ is the line that dropped pkla by default]; **Ubuntu 22.04 (0.105-33) and Mint 21.x do not**. The JS engine in the Debian builds (duktape or mozjs) was not confirmed; the rule in `linux-host.md` is ECMAScript 5 style and works with either [I]. The `polkitd` package name is the same from Debian 12 / Ubuntu 22.04 on; `pkexec` is separate.

### Window icon
- Wails GTK4 backend: `setIcon` is **an empty function** ("GTK4 removed gtk_window_set_icon. Window icons are set via the application's .desktop file", `linux_gtk4_shared.go:49`) [F, module source]. The tray icon is independent (D-Bus `IconPixmap`).
- Wayland (GNOME, KDE, Cinnamon/Wayland): the compositor matches the surface `app_id` to a `.desktop` file ID. Wails sets `g_set_prgname` to `Options.Linux.ApplicationID` when set (`application_linux_appid.go:118-136`), and GTK takes the app_id from `g_get_prgname()`; without `ApplicationID` the id is derived as `org.wails.<name>` for the GtkApplication but the program name stays the executable name [F, module source]. So ship `/usr/share/applications/<ApplicationID>.desktop` with `Icon=` pointing at a hicolor icon, and set `ApplicationID` explicitly.
- X11 (Xfce, MATE, Cinnamon default, Kubuntu 24.04): `_NET_WM_ICON` is not set by Wails (no `set_icon` / `set_default_icon_name` calls found in the GTK4 files); panels fall back to the `WM_CLASS` match against a `.desktop` file (`StartupWMClass`) [I]. What WM_CLASS GTK4 writes for a Wails window must be tested [X]. The same `.desktop` + hicolor icon package solves both when `StartupWMClass` equals the program name.

## 6. Host name resolution defaults

| System | Default | Source / mark |
|---|---|---|
| Arch / CachyOS (ref.) | NetworkManager writes `/etc/resolv.conf`; on this machine it points to the resolved stub `127.0.0.53` | linux-host.md [F] |
| Debian 12, 13 | **systemd-resolved is not the default resolver.** In trixie it is a separate package (`systemd-resolved` 257.13) that is not installed on upgrade; installing it takes over `/etc/resolv.conf`. Desktop installs use NetworkManager writing `/etc/resolv.conf` directly (the `gnome` metapackage depends on `network-manager`); server/netinst may use ifupdown with `/etc/resolv.conf` written by the DHCP client or `resolvconf` [I] | [Debian 13 release notes, ja, section 5.2.5](https://debian.org/releases/trixie/release-notes/issues.ja.html) result snippet [F], [systemd-resolved package](https://packages.debian.org/trixie/systemd-resolved) [F], [gnome](https://packages.debian.org/trixie/gnome) [F] |
| Ubuntu 22.04+ desktop and server | systemd-resolved with the stub `127.0.0.53` is the default; NetworkManager (desktop) or netplan (server) feeds it. The 24.04 release notes mention "systemd-resolved" in a netplan workaround [F]; the "default" itself I could not re-read (the Ubuntu DNS doc page 404'd) | [I] |
| Kubuntu | as Ubuntu | [I] |
| Linux Mint 22 / 27 | systemd-resolved is installed (Ubuntu base); a 2024 Mint forum thread (Mint 20) says Mint "automatically installs and configures systemd-resolved"; **not confirmed for 22 or 27** | [I], unclear |
| LMDE 7 | as Debian 13: not resolved by default [I] | unclear |

Consequence [I]: all three modes of the hlab detector (resolved; NetworkManager without resolved; plain `resolv.conf`) are reachable on Debian-family hosts, and the "plain/NM-without-resolved takeover" path is the **default** on Debian and probably LMDE, not an edge case. `polkit`/D-Bus access to `org.freedesktop.resolve1` is only there where the `systemd-resolved` package is installed.

## 7. Firewall and confinement

| Item | Finding | Source / mark |
|---|---|---|
| ufw, Ubuntu | "ufw by default is initially disabled" (Ubuntu server docs); installed by default on Ubuntu desktop [I]; when enabled its forward policy is not ACCEPT (the docs tell users to change `DEFAULT_FORWARD_POLICY`) | [Ubuntu server firewalls](https://ubuntu.com/server/docs/how-to/security/firewalls/) [F] |
| ufw, Mint | installed, disabled by default (third-party sources only) | [CloudHouse guide 2026](https://cloudhousetechnologies.com/blog/linux-mint-ufw-firewall-setup-guide-2026), Ubuntu GUFW wiki results [I] |
| ufw, Debian | not installed by default [I]; Debian 13 `nftables` is a package, not enabled with rules by default [I] | not read |
| Docker/libvirt coexistence | unchanged from `linux-host.md` section 6 (ufw FORWARD drop cannot be overridden from another table) | linux-host.md |
| AppArmor on Debian | AppArmor is the default LSM since Debian 10 [I]; the Debian wiki page did not state it | [wiki.debian.org/AppArmor](https://wiki.debian.org/AppArmor) (no statement) |
| AppArmor vs QEMU started by a root service without libvirt | Neither `qemu-system-x86` on Debian 13 nor on Ubuntu 24.04 ships any profile (no `/etc/apparmor.d` file in the file lists). libvirt's profiles are generated for libvirt guests only. So a directly started QEMU runs **unconfined** [I from file lists] | [Debian trixie list](https://packages.debian.org/trixie/amd64/qemu-system-x86/filelist), [noble list](https://packages.ubuntu.com/noble/amd64/qemu-system-x86/filelist) [F]; Ubuntu 26.04 list unreachable (timeout) |
| Ubuntu unprivileged user-namespace restriction | Since 24.04 the kernel plus `apparmor` restrict unprivileged user namespaces: a process may create one only if it is confined by a profile with a `userns` rule, or has CAP_SYS_ADMIN. 24.04 release notes: "the Ubuntu kernel now restricts the use of unprivileged user namespaces". Default value of the sysctl on 24.04/26.04 is not stated on the pages I read; 26.04 not confirmed | [24.04 notes](https://documentation.ubuntu.com/release-notes/24.04/), [Ubuntu blog](https://ubuntu.com/blog/ubuntu-23-10-restricted-unprivileged-user-namespaces), [discourse](https://discourse.ubuntu.com/t/understanding-apparmor-user-namespace-restriction/58007) [F] |
| ... and bwrap / WebKitGTK | `bwrap` (`/usr/bin/bwrap`) fails on 24.04 with "setting up uid map: Permission denied" / "loopback: Failed RTM_NEWADDR" unless a profile allows it; a `bwrap-userns-restrict` profile ships in `apparmor` 4.0.1-0ubuntu0.24.04.2 (June 2024 SRU) but one user guide says it must be copied from the extra-profiles directory and loaded, another reports it broke Flatpak so it was disabled; a WebKitGTK-based `.deb` app (Wike) failed on 24.04 until an AppArmor profile was added (bug closed Fix Released 2024-06-04) | [etbe 2024](https://etbe.coker.com.au/2024/04/24/ubuntu-24-04-bubblewrap/), [LP 2060810](https://bugs.launchpad.net/bugs/2060810), [OMG Ubuntu 2024-06](https://www.omgubuntu.co.uk/2024/06/apparmor-update-fix-coming-ubuntu), [LP 2072811](https://bugs.launchpad.net/ubuntu/noble/+source/apparmor/+bug/2072811) [F] |
| What it means for the hlab-tray from a third-party .deb | WebKitGTK 6.0 forces the bwrap sandbox on (section 3); `libwebkitgtk-6.0-4` depends on `bubblewrap`. A tray installed under `/usr/bin` has no AppArmor profile of its own, so on Ubuntu 24.04/26.04 and Mint 22/27 (Ubuntu base) the web process may fail to start (blank or no window). **No report found for a Wails or Tauri app specifically**, and whether the stock Ubuntu profile for `/usr/bin/bwrap` is active by default today is unclear. The fix, if needed, is an AppArmor profile shipped in the .deb for the tray binary with `userns,` (pattern per Canonical: `flags=(unconfined)` + `userns,`), or the diagnostic `WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1` (name from memory, not re-read) | [I], needs [X] on a clean Ubuntu 24.04 and 26.04 VM |
| `/dev/kvm` | udev rule `KERNEL=="kvm", GROUP="kvm", MODE="{{DEV_KVM_MODE}}"` in systemd's `50-udev-default.rules`: owner group `kvm`; Debian/Ubuntu logins get access through the `kvm` group or the uaccess tag [I]. `hlabd` runs as root, so it needs nothing; nested virtualization for a test VM needs `/dev/kvm` in the host VM as on Arch | [systemd rule](https://raw.githubusercontent.com/systemd/systemd/main/rules.d/50-udev-default.rules.in) [F for group], rest [I] |

## 8. System CA trust

| Item | Debian / Ubuntu / Mint | Arch (ref.) |
|---|---|---|
| Add a CA | copy a **PEM file ending in `.crt`** to `/usr/local/share/ca-certificates/` and run `update-ca-certificates` | `/etc/ca-certificates/trust-source/anchors/` + `update-ca-trust` |
| Remove | delete the file and run `update-ca-certificates --fresh` (`--fresh` removes the symlinks in `/etc/ssl/certs`); the man page does not describe removing a local certificate, that is my reading [I]; hooks in `/etc/ca-certificates/update.d` get `-` lines for removed certs | delete file, run again |
| Outputs | `/etc/ssl/certs/ca-certificates.crt` (bundle) plus per-certificate links; Go reads this bundle on Linux | `/etc/ca-certificates/extracted/...` plus the same classic links |
| Package | `ca-certificates` (installed on desktop systems; add as `Depends`) [I] | `ca-certificates-utils` |

Source: [update-ca-certificates(8)](https://manpages.debian.org/trixie/ca-certificates/update-ca-certificates.8.en.html) [F]. Browsers (Firefox, Chromium NSS) are not covered, as on Arch.

## 9. Packaging a .deb

| Question | Answer | Source / mark |
|---|---|---|
| Plain build without debhelper | `dpkg-deb --build --root-owner-group <tree> out.deb` from a tree with a `DEBIAN/` folder (`control`, scripts, `conffiles`); default compression xz, `-Zzstd` since dpkg 1.21.18; dpkg-deb checks the maintainer-script permissions (no exact modes read; 0755 is the convention [I]). `nfpm` reads one YAML and writes `.deb`/`.rpm`/`.apk`: scripts `preinstall`/`postinstall`/`preremove`/`postremove`, contents of type `config`, `config\|noreplace`, `dir`; **nfpm v2.49.2** is the latest release (published "12 December", year not shown, so 2026 by inference); Wails itself uses nfpm for its `.deb` | [dpkg-deb(1)](https://manpages.debian.org/trixie/dpkg/dpkg-deb.1.en.html), [nfpm config](https://nfpm.goreleaser.com/docs/configuration/), [nfpm releases](https://github.com/goreleaser/nfpm/releases/latest) [F] |
| Maintainer script arguments | `prerm remove` / `prerm upgrade <new>`; `postrm remove` / `postrm purge` / `postrm upgrade <new>`; scripts must be idempotent and must work without a terminal | [Debian Policy ch. 6](https://www.debian.org/doc/debian-policy/ch-maintainerscripts.html) [F]. nfpm copies the script text verbatim as the `.deb` maintainer script, so the `$1` case split is the author's job [I] |
| `apt remove` vs `apt purge` | remove "removes all packaged data, but leaves usually small (modified) user configuration files behind"; purge removes those too (`postrm purge`); purge does not touch the home directory | [apt(8)](https://manpages.debian.org/trixie/apt/apt.8.en.html) [F], policy 6.8 [F] |
| Where to delete user data | Policy only demands that purge removes the package's **conffiles**. Deleting service data (`/var/lib/hlab`) in `postrm purge` and not on remove is the common convention for daemons [I], matching hlab's "keep data on uninstall" rule; stopping the service and cleanup of routes/DNS/firewall belong in `prerm remove` (not `upgrade`) | policy [F], convention [I] |
| Group creation | three options: (a) ship `/usr/lib/sysusers.d/hlab.conf` with `g hlab -` and run `systemd-sysusers` in `postinst` (the `g` line exists since systemd 215; all targets have systemd 249+; debhelper's `dh_installsysusers` generates the same call for packaged builds; nothing removes the group later); (b) `addgroup --system hlab` in `postinst` (Debian Policy 9.2.2 says use `adduser --system`; policy forbids editing `/etc/group` directly); (c) both. For an nfpm/dpkg-deb build (a) with one explicit `systemd-sysusers` call is closest to the Arch package; `systemd-tmpfiles --create hlab.conf` likewise | [sysusers.d(5)](https://manpages.debian.org/trixie/systemd/sysusers.d.5.en.html), [dh_installsysusers](https://manpages.debian.org/trixie/debhelper/dh_installsysusers.1.en.html), [policy ch. 9](https://www.debian.org/doc/debian-policy/ch-opersys.html) [F] |
| One .deb or one per release | Wails/nfpm practice and package names are the same on all targets (`libgtk-4-1`, `libwebkitgtk-6.0-4`, `qemu-system-x86`, `qemu-utils`, `polkitd`, `nftables`, `ca-certificates`), so **one `.deb` built on the oldest target (Debian 12) is the usual shape** for a vendor package that ships binaries [I]; per-release builds are only needed for C++ ABI or renamed libraries (the `t64` case, section 3) or if the QEMU floor differs per release (section 2a). Mint and LMDE accept Ubuntu/Debian packages unchanged [I] | [I] |
| Local install | `sudo apt install ./hlab_0.2.0_amd64.deb` resolves dependencies from the archives; the path needs the leading `./`; the apt man page I read does not describe local files, the behaviour comes from guides; if the file is in a folder the sandbox user `_apt` cannot read, apt warns and reads it as root | [apt(8)](https://manpages.debian.org/trixie/apt/apt.8.en.html) (silent), [linuxize](https://linuxize.com/post/how-to-install-deb-packages-on-ubuntu/) and search results [I] |
| systemd integration | units in `/usr/lib/systemd/system/` (merged-usr is default on all targets [I]); not enabled by default (no `[Install]`, no `deb-systemd-helper enable`); polkit rule in `/usr/share/polkit-1/rules.d/`; NetworkManager keyfile `/usr/lib/NetworkManager/conf.d/` [I] | [I] |

### Official cloud images usable as package test VMs

| Image | URL pattern (read 2026-12-18) | Size / date | Checksum |
|---|---|---|---|
| Debian 13 | `https://cloud.debian.org/images/cloud/trixie/latest/debian-13-genericcloud-amd64.qcow2` | 326M, 2026-12-17 | `SHA512SUMS` in the same folder (no SHA256 file); a `.json` descriptor, `.raw`, `.tar.xz` also listed |
| Debian 12 | `https://cloud.debian.org/images/cloud/bookworm/latest/debian-12-genericcloud-amd64.qcow2` | 332M, 2026-12-17 | `SHA512SUMS` |
| Ubuntu 24.04 | `https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img` (a qcow2, "QCow2 UEFI/GPT bootable disk image") | 580M, 2026-12-15 | `SHA256SUMS`, `SHA256SUMS.gpg` in the same folder |
| Ubuntu 26.04 | `https://cloud-images.ubuntu.com/resolute/current/resolute-server-cloudimg-amd64.img` | 807M, 2026-12-12 | `SHA256SUMS`, `SHA256SUMS.gpg` |

Sources: [Debian trixie/latest](https://cloud.debian.org/images/cloud/trixie/latest/), [bookworm/latest](https://cloud.debian.org/images/cloud/bookworm/latest/), [Ubuntu noble/current](https://cloud-images.ubuntu.com/noble/current/), [resolute/current](https://cloud-images.ubuntu.com/resolute/current/) [F]. Whether a Debian `SHA512SUMS.sign` exists next to the file: not listed on the page (the listing may be partial). `latest`/`current` are moving links: the checksum file must be read at download time, as for the Arch image. Mint and Kubuntu have no cloud image; test them on their base (Ubuntu) plus the desktop packages, or on installed desktop VMs [I]. A cloud image has no desktop, so the tray, polkit agent and tray-host checks are not covered by it.

## 10. Items to settle by experiment [X]

1. Ubuntu 24.04 and 26.04 desktop (and Mint 22.3/27): does hlab-tray's web process start from `/usr/bin` with the userns restriction on; does a shipped AppArmor profile fix it.
2. Click behaviour of the tray on GNOME (appindicator extension), Cinnamon (xapp-sn-watcher), Xfce, KDE; MATE with `mate-sntray-plugin`/`mate-xapp-status-applet`.
3. WM_CLASS written by GTK4 under Wails on X11 and the resulting panel icon (Xfce, MATE, Cinnamon, Kubuntu 24.04).
4. On Debian 12: saved-state alternative to `file:`+`mapped-ram` (QEMU 7.2); on Ubuntu 24.04: plain `file:` migration size/time.
5. Debian default DNS mode on a fresh desktop install (NM without resolved), LMDE 7, Mint 27.
6. `-vnc unix:` available in the Debian/Ubuntu QEMU binaries; `aio=io_uring` on bookworm.
7. Ubuntu 26.04: whether `ubuntu-appindicators` is enabled by default (package page unreachable).

## Sources I could not reach (not used as evidence)
- `packages.ubuntu.com/resolute/gnome-shell-extension-appindicator` (503), `packages.ubuntu.com/search?keywords=gnome-shell` (503), `packages.ubuntu.com/resolute/gnome-shell-ubuntu-extensions` and `.../resolute/amd64/qemu-system-x86/filelist` (timeouts).
- `wiki.ubuntu.com/NobleNumbat/ReleaseNotes/Kubuntu` (404; only its search-result summary was seen), Ubuntu server DNS explanation page (404), Debian buster release notes (404), `xfce.org` 4.20 news (404), Wails `nfpm.yaml` template paths in v3.1.0 (404), `gitlab.gnome.org/.../gnome-shell-extension-appindicator` (406), `lists.webkit.org` commit mail (403).
- Arch wiki, wiki.nftables.org, v3.wails.io (as in `linux-host.md`).
- Search-result summaries (not opened pages) used only as leads: Debian wiki Plasma 6, MATE 1.28 notes, Debian 13 release notes ja/issues, Ubuntu 26.04 GNOME 50 coverage, LP bug 1086783/1972654, WebKit bug 261268.
