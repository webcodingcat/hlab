# Building from source on Linux

For a Linux system the `.pkg.tar.zst` and `.deb` packages do not serve.
The build is the one `tools/package` does for the packages; this guide
repeats its steps by hand. The system needs x86-64 and systemd.

## Minimum versions

| Component | Minimum | Lowest one checked |
| --- | --- | --- |
| QEMU (with `qemu-img`) | 9.0; the cloud refuses to start with an older one | 10.0 |
| GTK 4 | 4.14 | 4.18 |
| WebKitGTK 6.0 | 2.40 | 2.50 |
| polkit | 122 | 126 |
| glibc | 2.34 | 2.41 |
| systemd, nftables, kernel | no minimum known | systemd 257, nftables 1.1.3, kernel 6.12 |

A minimum is what the packages declare; a "lowest checked" version is the
lowest one HLab was tried on. `/dev/kvm` should be usable. Also needed to
build: Go 1.27.4, Node.js 24 LTS, gcc, pkg-config, the GTK 4 and WebKitGTK
6.0 development files and libx11.

On Debian 13 and Ubuntu 26.04:

```
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev \
  qemu-system-x86 qemu-utils polkitd nftables
```

On Arch Linux: `sudo pacman -S base-devel gtk4 webkitgtk-6.0 libx11 qemu-system-x86 qemu-img polkit nftables`.
On other systems install the same components under their names.

## Build

From the repository root, build the frontend, then the four programs with
the ldflags the packages use (replace `X.Y.Z`):

```
(cd ui/frontend && npm ci && npm run build)
LD="-X github.com/webcodingcat/hlab/internal/version.Version=X.Y.Z -X github.com/webcodingcat/hlab/internal/profile.Name=release"
mkdir -p out
CGO_ENABLED=0 go build -ldflags "$LD" -o out/hlabd ./cmd/hlabd
CGO_ENABLED=0 go build -ldflags "$LD" -o out/hlab ./cmd/hlab
CGO_ENABLED=1 go build -ldflags "$LD" -o out/hlab-tray ./cmd/hlab-tray
CGO_ENABLED=0 go build -ldflags "$LD" -o out/hlab-agent ./cmd/hlab-agent
```

The tray is the only program built with cgo. The profile `release` makes
the programs use `/etc/hlab`, `/var/lib/hlab` and `/var/log/hlab`.

## Install

As root, from the repository root. The files are those of the packages
(`packaging/arch/PKGBUILD` lists them):

```
install -Dm755 out/hlab /usr/bin/hlab
install -Dm755 out/hlabd /usr/bin/hlabd
install -Dm755 out/hlab-tray /usr/bin/hlab-tray
install -Dm755 out/hlab-agent /usr/lib/hlab/hlab-agent
install -d /usr/share/hlab/catalog
install -m644 catalog/*.json /usr/share/hlab/catalog/
cd packaging/arch
install -Dm644 hlabd.service /usr/lib/systemd/system/hlabd.service
install -Dm644 49-hlab.rules /usr/share/polkit-1/rules.d/49-hlab.rules
install -Dm644 hlab.sysusers /usr/lib/sysusers.d/hlab.conf
install -Dm644 hlab.tmpfiles /usr/lib/tmpfiles.d/hlab.conf
install -Dm644 90-hlab.conf /usr/lib/NetworkManager/conf.d/90-hlab.conf
install -Dm644 com.webcodingcat.hlab-tray.desktop /usr/share/applications/com.webcodingcat.hlab-tray.desktop
install -Dm644 ../../ui/frontend/src/assets/app-icon.svg /usr/share/icons/hicolor/scalable/apps/hlab-tray.svg
install -Dm644 ../../ui/frontend/src/assets/app-icon.svg /usr/share/icons/hicolor/scalable/apps/com.webcodingcat.hlab-tray.svg
```

Then do what the packages do after the files are in place:

```
systemd-sysusers hlab.conf
systemd-tmpfiles --create hlab.conf
systemctl daemon-reload
nmcli general reload conf
```

The first two create the group `hlab` and the folders `/etc/hlab`,
`/var/lib/hlab` and `/var/log/hlab`. The last one is only needed when
NetworkManager runs; it makes the drop-in effective, so NetworkManager
leaves HLab's network interfaces alone. Join the group and log in again:

```
sudo usermod -aG hlab $USER
```

Start the cloud with `hlab cloud start`; the tray program starts from the
menu entry "HLab" or with `hlab-tray`.

## Remove

Stop the cloud first (`hlab cloud stop`), then run `hlabd uninstall-cleanup`
to undo what HLab changed on the host. Delete the installed files listed
above, run `systemctl daemon-reload` (and `nmcli general reload conf` when
NetworkManager runs). Folders with data and the group stay until you
remove them yourself, as with the packages (see "Uninstallation" in the
[README](../../README.md)).
