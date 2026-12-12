# Developer setup on Linux

How to build HLab from source on a Linux host and register its development
service. The Windows setup is in [Developer setup](setup.md). On Linux
hlabd runs virtual machines with QEMU and KVM. Servers, images, ISOs,
rescue, snapshots, backups, volumes and save and resume work there. Not
available yet: internet access from servers, the server console, disk
compaction, the CA trust (`hlab ca trust`) and the tray program.

Every server starts with legacy BIOS (SeaBIOS) on QEMU, like on Hetzner,
because some images (rocky-8, alma-8) crash under current OVMF builds. A
server created by an older HLab with UEFI is switched to BIOS when the
cloud starts. Other VMs, such as the appliance, keep UEFI with Secure Boot.

## Tools

Developed on CachyOS and Arch (x64):

- `/dev/kvm` usable by your account (nested virtualization on if the host is
  itself a VM), `qemu-system-x86` 6.2 or newer, `qemu-img` (a package of its
  own on Arch) and the UEFI firmware OVMF (`edk2-ovmf` on Arch, `ovmf` on
  Debian and Ubuntu).
- systemd with systemd-resolved as the system's name resolver, and
  polkit. `iptables` is optional: with it hlabd adds its firewall chains,
  without it the host firewall is left alone.
- Go 1.27.4, Node.js 24 LTS or newer, Task v3.54.0 and golangci-lint v2.15.0.
  The Arch package of Task is `go-task`, whose binary is `go-task`;
  `scripts/dev-setup.sh` links it as `task` when there is no `task`.
- For the end-to-end tests also `ssh` and `ssh-keygen`, hcloud CLI
  v1.70.2 and OpenTofu 1.13.9 on `PATH`, at least 16 GB RAM and 150 GB free
  disk.

Internet access for image, ISO, package and OpenAPI downloads. An
image download cut off by the network continues where it stopped.

## Build and register the service

```
task build
sudo scripts/dev-setup.sh
```

`task build` writes `bin/hlabd`, `bin/hlab` and `bin/hlab-agent`
([Build and test](build-and-test.md#build)). Run it as your user, not as
root; the script refuses to run without `bin/hlabd`.

`scripts/dev-setup.sh` runs `bin/hlabd install --dev`, which installs

- the systemd unit `/etc/systemd/system/hlab-dev.service`, running
  `bin/hlabd` of this working copy as root, and
- the polkit action `io.github.webcodingcat.hlab-dev.service`, which lets
  a user of an active local session start and stop the service without a
  password.

The unit is never enabled: the cloud does not start with the system. You
start and stop it with `hlab cloud start` and `hlab cloud stop`, which ask
polkit and need no root. After that you build, start, stop and test without
elevated rights; run Claude Code and the tests as your user.

hlabd needs root because it creates a bridge, tap devices, routes and
firewall chains and changes the name resolution of the `hlab-dev0` link in
systemd-resolved. Linux allows that only to root.

**Security:** the unit runs a program from a folder your account can write
to, as root. Any process of your account can therefore act as root through
it. Do this on a development machine only. The release package installs
`/usr/lib/hlab/hlabd` instead.

`task build` replaces `bin/hlabd`; stop the cloud before building.

## Where things are

The dev profile uses these folders (the release profile has `hlab` in place
of `hlab-dev`):

| Folder | Content |
|---|---|
| `/etc/hlab-dev` | `settings.toml` and the other configuration files |
| `/var/lib/hlab-dev` | state; `data/` is the default data folder, `ca/` the CA |
| `/var/log/hlab-dev` | `hlabd.log` |
| `/run/hlab-dev` | QMP sockets and pid files of the QEMU processes |

If a cloud crashes, `bin/hlabd cleanup` (run as root; systemd runs it after
the service stops) removes the firewall chains `hlab-dev-input` and
`hlab-dev-forward`, the host link `hlab-dev-host`, QEMU processes, tap
devices and the bridge `hlab-dev`.

Next: [Build and test](build-and-test.md).
