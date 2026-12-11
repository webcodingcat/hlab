# ROADMAP: hlab

<!-- A milestone is a version: it ends with all end-to-end tests and a tag.
     A phase is a slice of it that runs and can be checked.
     /wcc:project inserts feedback phases (F1, ...) for reported bugs,
     backlog phases (B1, ...) for backlog items the user takes in, and further milestones before "Later".
     A finished phase shrinks to one line. -->

## Milestone 1: first version

Done: phases 01–30, B1–B4; tag wcc-milestone-1; version v0.1.0

## Milestone 2: Linux host with QEMU

Draft of 2026-12-11, not approved yet.

- [ ] 31 Cloud starts on Linux: walking skeleton including the test harness
      against real QEMU/KVM on the development machine.
      Requirements: LNX-01, LNX-07, LNX-08, LLIFE-01, LLIFE-03, REL-04.
      Success criteria:
      1. After one `sudo` setup script, `hlab start` starts the cloud without a password and `hlab stop` stops it (bridge, host address, route and a hosts-file-free minimum of name resolution for `api.hetzner.internal` in takeover mode; the rest of the host network follows in 33 and 34).
      2. `hcloud server-type list` answers through `api.hetzner.internal` on the Linux host.
      3. On a machine without usable KVM or QEMU the start names what is missing.
      4. The CI builds and runs the fast tests on Linux and Windows.
- [ ] 32 Servers and disks on QEMU. Requirements: LNX-02, LLIFE-04. Depends on: 31.
      Success criteria:
      1. A server of every system image is created with hcloud and reached over SSH from the host.
      2. Rebuild, rescue, snapshots, backups, ISOs and volumes work as on Windows.
      3. Stop and start of the cloud resumes saved servers.
- [ ] 33 Networks and the host firewall. Requirements: LNX-03, LFW-01, LFW-02, LFW-03. Depends on: 32.
      Success criteria:
      1. Private networks, firewalls, load balancers and floating IPs work as on Windows.
      2. Servers have internet and are reachable from the host with ufw active.
      3. After stop, the host's firewall rules and routes are exactly as before the start.
- [ ] 34 Name resolution on every kind of host. Requirements: LNX-04, LDNS-01, LDNS-02, LDNS-03, LDNS-04, LDNS-05, LDNS-06. Depends on: 31.
      Success criteria:
      1. Servers and DNS zones resolve on the development machine, where hlab takes over the name resolution, and in a test machine with systemd-resolved, where only the hlab zones are routed.
      2. Other names resolve as before while the cloud runs.
      3. After stop, and after killing the service, the host's name resolution is as before.
- [ ] 35 Everything else on Linux. Requirements: LNX-05, LNX-06. Depends on: 33, 34.
      Success criteria:
      1. Server console, storage boxes, fault injection and `hlab mcp` work on the Linux host.
      2. Every row of the end-to-end suite except the window rows passes on the development machine with hcloud, OpenTofu and Ansible.
- [ ] 36 Tray program on Linux. Requirements: LUI-01, LUI-02, LUI-03, LUI-04, LUI-05, LLIFE-02. Depends on: 35.
      Success criteria:
      1. On KDE Plasma the tray icon shows the status and starts and stops the cloud.
      2. Without a tray area the program opens as a window and closing it leaves the cloud running.
      3. The window tests of Windows run automatically on Linux, and the tray menu is tested without a person clicking.
      4. The whole end-to-end suite passes on the development machine.
- [ ] 37 Packages and removal. Requirements: PKG-01, PKG-03, PKG-04, PKG-05, REL-05. Depends on: 35, 36.
      Success criteria:
      1. `task package` builds the deb and the Arch package; the Arch package installs on the development machine.
      2. After removing the package nothing of hlab remains; with `hlab uninstall --keep-data` before it the data stays.
      3. A pushed version tag adds the Linux packages to the release.
- [ ] 38 Every distribution. Requirements: PKG-02. Depends on: 37.
      Success criteria:
      1. One command runs the distribution run in a virtual machine of every supported distribution, and all pass.
      2. The README describes installation and removal per distribution.
      3. Scripts create desktop test machines (GNOME, Xfce) for the manual checks.

## Later

- none
