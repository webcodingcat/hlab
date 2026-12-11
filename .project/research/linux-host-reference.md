# Linux host: how Tailscale handles DNS, firewall, tray and packaging

Read on 2026-12-11 from the copy of Tailscale's `main` branch the user
provided (paths are relative to the Tailscale repository). The second
archive the user provided, `wireguard-linux-stable`, is the Linux kernel
tree with the WireGuard module (`drivers/net/wireguard`); it holds no DNS
or host configuration code (that is `wg-quick` in wireguard-tools, which
was not provided), so nothing was taken from it.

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

## This development machine (CachyOS, KDE Plasma on Wayland)

- QEMU 11.1.4, `/dev/kvm` usable, nested virtualization on, OVMF with
  Secure Boot variant installed, nftables, NetworkManager, ufw active,
  no libvirt. systemd-resolved runs, but `/etc/resolv.conf` is a regular
  file and not the stub link: the case Tailscale's detection is careful
  about.
