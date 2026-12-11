# Linux host: how Tailscale handles DNS, firewall, tray and packaging

Read on 2026-12-11 from the copies the user provided: Tailscale's `main`
branch (paths below are relative to its repository), wireguard-tools
(`wg-quick`) and wireguard-go. The archive `wireguard-linux-stable` is the
Linux kernel tree with the WireGuard module and holds no DNS or host
configuration code; wireguard-go only creates the tunnel device and has
none either.

## DNS (`net/dns`)

- Five ways to configure the host, chosen at run time in `dnsMode()`
  (`manager_linux.go`): systemd-resolved over D-Bus, NetworkManager over
  D-Bus, Debian resolvconf, openresolv, and writing `/etc/resolv.conf`
  directly.
- Detection: ping `org.freedesktop.resolve1` on D-Bus, then read the
  leading comment lines of `/etc/resolv.conf` for its owner
  ("systemd-resolved", "NetworkManager", "resolvconf"). A header naming
  resolved counts only if the file really points to it (every nameserver
  is 127.0.0.53, or `resolve` precedes `dns` in `/etc/nsswitch.conf`);
  otherwise the mode is direct. NetworkManager is used only where it
  manages resolved and its version is 1.26.0 to 1.26.5; otherwise resolved
  is configured directly. An unknown owner means direct.
- Split DNS (only some suffixes go to the own server) is possible only
  with resolved and with NetworkManager in mode dnsmasq or
  systemd-resolved. Everywhere else Tailscale makes its own resolver the
  only nameserver of the host and forwards everything that is not its own
  to the previous upstreams, which it reads from a backup of
  `resolv.conf` (direct) or from resolvconf. It drops its own address from
  those upstreams (forwarding loop) and refuses to take over while no
  upstream is known.
- systemd-resolved calls, per interface index, on
  `org.freedesktop.resolve1.Manager`: `SetLinkDNS`, `SetLinkDomains` with
  `(domain, routingOnly=true)` per suffix, `SetLinkDefaultRoute(false)`
  for split DNS (missing on systemd 237, error ignored), `SetLinkLLMNR`,
  `SetLinkMulticastDNS`, `SetLinkDNSSEC`, `SetLinkDNSOverTLS` set to "no",
  `FlushCaches`, and `RevertLink` at the end. Too many domains fail on old
  versions ("Argument list too long"). resolved forgets the settings when
  the interface disappears; after a restart of resolved
  (`NameOwnerChanged`) the configuration is sent again. D-Bus calls get a
  timeout because they can hang.
- Direct mode: backup of `resolv.conf`, atomic write (temp file, rename;
  copy when the file is a bind mount), `restorecon` under SELinux, restore
  only when the file is still the own one. An inotify watch on `/etc`
  notices another program overwriting the file and writes it again, giving
  up after 10 overwrites in 5 seconds.
- Crash safety: `tailscaled --cleanup` undoes DNS and firewall changes and
  runs as `ExecStopPost` of the systemd unit, so a crashed daemon leaves
  nothing behind.
- Not covered there: openSUSE `netconfig`.

## Firewall and routes (`util/linuxfw`, `wgengine/router/osrouter`)

- iptables or nftables is chosen by which one already holds rules;
  nftables when the `iptables` binary is missing.
- Own chains (`ts-input`, `ts-forward`, `ts-postrouting`) inside the
  conventional `filter` and `nat` tables with one jump rule each, not an
  own table: an `accept` in an own nftables table does not stop another
  table (firewalld, ufw, Docker) from dropping the packet. Cleanup removes
  only chains with the own prefix and their jump rules.
- Deleted policy routing rules are put back.
- firewalld is not handled; Docker only gets a health warning.

## Tray (`client/systray`)

- `fyne.io/systray`: StatusNotifierItem and dbusmenu over D-Bus. KDE
  Plasma hosts it itself; GNOME only with the AppIndicator extension.
  Small per-desktop workarounds by `XDG_CURRENT_DESKTOP`.
- Autostart as a systemd user unit or an XDG autostart `.desktop` file.

## Packaging (`release/dist/unixpkgs`, `cmd/mkpkg`)

- deb and rpm built with nfpm as a Go library, plus tarballs; no Arch or
  openSUSE packaging in the tree.
- Unit in `/lib/systemd/system`, `Type=notify`, `StateDirectory`,
  `RuntimeDirectory`. deb: postinst enables and restarts, prerm stops,
  purge removes the state folder. rpm: `systemctl preset`, stop and
  disable on uninstall.

## wg-quick (wireguard-tools, `src/wg-quick/linux.bash`)

- DNS only through the command `resolvconf` (`resolvconf -a <if> -m 0 -x`,
  `-d <if> -f`): openresolv, Debian resolvconf, or the `resolvconf` name
  systemd-resolved provides. Without that command it fails; the optional
  "DNS hatchet" in `contrib/` then bind-mounts a read-only file over
  `/etc/resolv.conf`. It always replaces the host's DNS as a whole; split
  DNS does not exist there. This is the simple way, and the one known to
  break on machines without `resolvconf`; Tailscale's detection is the
  model for hlab.
- Firewall: one own nftables table per interface (`wg-quick-<if>`),
  deleted as a whole on the way down; iptables rules are found again by a
  comment marker. An own table works there because its rules only mark
  and drop; rules that must accept forwarded traffic need Tailscale's way.
- Every step sets a flag (`HAVE_SET_DNS`, `HAVE_SET_FIREWALL`) and a trap
  undoes exactly what was done when a later step fails.

## This development machine (CachyOS, KDE Plasma on Wayland)

- QEMU 11.1.4, `/dev/kvm` usable, nested virtualization on, OVMF with
  Secure Boot variant installed, nftables, NetworkManager, ufw active,
  no libvirt. systemd-resolved runs, but `/etc/resolv.conf` is a regular
  file and not the stub link: the case Tailscale's detection is careful
  about.

## Stack research for the Linux host (2026-12-11)

From the `researcher` agent; registries and package indexes read that day.
Items marked "unverified" go to the feasibility check.

- QEMU per maintained release: Debian 13 10.0, Debian 12 7.2, Ubuntu 22.04
  6.2, 24.04 8.2, 26.04 10.2, Fedora 44 10.2, Arch 11.1, Rocky/Alma 9 and
  10 10.1 (`qemu-kvm`, binary `/usr/libexec/qemu-kvm`, reduced machine
  types and devices; unverified in detail), Leap 16.0 10.0 (`qemu-x86`).
  Firmware is found through the descriptors in
  `/usr/share/qemu/firmware/*.json`, since the OVMF paths differ.
- Ubuntu 22.04 (and Mint 21) has polkit 0.105 without JavaScript rules.
- WebKitGTK 6.0 (GTK4), which Wails v3.1.0 uses by default, is packaged on
  Debian 12 and 13, Ubuntu 22.04 to 26.04, Fedora and Arch. RHEL 8 and 9
  ship only `webkit2gtk3`; RHEL 10 and openSUSE: unverified.
- Wails v3.1.0 is the newest stable; Linux needs CGO and a Linux runner.
  Its tray is StatusNotifierItem over D-Bus; without a watcher it only
  logs, so the program asks the session bus itself whether
  `org.kde.StatusNotifierWatcher` has an owner.
- Go modules: `github.com/godbus/dbus/v5` v5.2.4,
  `github.com/coreos/go-systemd/v22` v22.8.0, `github.com/fsnotify/fsnotify`
  v1.10.1; `google/nftables` v0.3.0 and `vishvananda/netlink` v1.3.1 stay.
  `digitalocean/go-qemu` has no release and is dormant: QMP (JSON lines,
  greeting, `qmp_capabilities`, replies matched by `id`, events in
  between) is written in the project.
- Packages: nfpm v2.49.1 builds deb, rpm and Arch packages from one
  configuration with per-format dependencies. Whether one rpm serves
  Fedora/RHEL and openSUSE (boolean dependencies) is unverified; otherwise
  two rpm files.
- Playwright (1.66.0) cannot attach to a WebKitGTK window (no CDP). No
  confirmed way to drive a Wails GTK4 window through WebKitWebDriver.
- Cloud images with cloud-init exist for every distribution except Linux
  Mint and LMDE (Ubuntu and Debian stand in for the service; Mint itself
  is a desktop check).

## Automated tests of the Wails window on Linux (2026-12-11)

From the `researcher` agent, Wails v3.1.0 source and documentation read;
nothing was run, so the feasibility check has to prove it.

- Playwright cannot attach to the real WebKitGTK window: no CDP, the
  remote inspector speaks WebKit's own protocol, and WebDriver needs a
  view created as automation-controlled, which Wails creates itself
  (would need a patched Wails and tests rewritten for WebdriverIO).
- Chosen route 1: Wails server mode (build tag `server`,
  `WAILS_SERVER_HOST`, `WAILS_SERVER_PORT`, no cgo, no display). Bound
  calls, events both ways (WebSocket `/wails/events`) and the asset
  handler work; every browser tab is a window `browser-<n>`; tray, menus,
  dialogs and window show/hide/close are stubs. The existing Playwright
  tests keep their locators; the fixture opens the URL in Chromium
  instead of `connectOverCDP`. Not covered: WebKitGTK rendering, the GTK
  shell, real window behaviour, the tray.
- Chosen route 2: the Wails tray on Linux is pure Go on D-Bus
  (`org.kde.StatusNotifierItem` with `Activate`, `com.canonical.dbusmenu`
  with `GetLayout` and `Event` "clicked"). A Go test on a private session
  bus (`dbus-run-session`) with a small `org.kde.StatusNotifierWatcher`
  stub reads the menu and clicks it, with the desktop build under Xvfb.
- The experiment has to settle: whether `app.Window.NewWithOptions` and
  `SystemTray.New` return nil in server mode (documentation and source
  disagree), a bound call, a Go event reaching the page, an event to a
  named window reaching the right tab, the `Host` check, a second tab for
  the server console; and for the tray: the watcher stub and whether the
  window attach path works without a panel.
- Playwright's own WebKit build is officially supported only on Debian
  and Ubuntu and is not WebKitGTK; Chromium is enough.
