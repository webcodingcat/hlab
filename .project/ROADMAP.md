# ROADMAP: hlab

<!-- A milestone is a version: it ends with all end-to-end tests and a tag.
     A phase is a slice of it that runs and can be checked.
     /wcc:project inserts feedback phases (F1, ...) for reported bugs,
     backlog phases (B1, ...) for backlog items the user takes in, and further milestones before "Later".
     A finished phase shrinks to one line. -->

## Milestone 1: first version

Done: phases 01–30, B1–B4; tag wcc-milestone-1; version v0.1.0

## Milestone 2: Linux host

- [ ] 31 One code base for two platforms: the service core no longer
      knows Windows or Hyper-V directly, and disk format and file names
      come from the platform.
      Requirements: PLAT-01, PLAT-03, LPKG-06.
      Success criteria:
      1. `task build` and `task test` pass on the Linux machine and in the hosted CI for Windows and Linux
      2. a state written by v0.1.0 on Windows is still read
      3. the Windows programs build, and their fast tests and linter pass in the hosted CI; the user's Windows end-to-end run after this phase shows that nothing they see has changed
      4. `scripts/dev-setup.sh` is in the repository, ready for the user to run with `sudo` before phase 32
- [ ] 32 Linux skeleton: cloud start and stop with QEMU and the
      end-to-end harness on Linux. Requirements: LHOST-01, LHOST-03,
      LHOST-04, LHOST-05, LDNS-01, LLIFE-07. Depends on: 31.
      Success criteria:
      1. on the CachyOS machine `hlab cloud start` boots the appliance under QEMU and `hlab cloud stop` removes every interface, route and DNS entry again
      2. a server created with the hcloud CLI boots, resolves by name on the host and is reachable via SSH
      3. the server reaches the internet, and guests cannot reach each other directly
      4. `task e2e` runs the Linux harness without root rights
- [ ] 33 Servers and disks on Linux. Requirements: LHOST-02, LHOST-06,
      LLIFE-03, LLIFE-04. Depends on: 32.
      Success criteria:
      1. every server action, image, ISO, volume, snapshot and backup works on Linux as on Windows
      2. stopping the cloud saves the servers and starting resumes them
      3. without KVM a server still boots, and status says that it runs slower
- [ ] 34 Networks, names and trust on Linux. Requirements: LHOST-07,
      LHOST-09, LDNS-02, LDNS-03, LDNS-04. Depends on: 33.
      Success criteria:
      1. private networks, firewalls, floating IPs, load balancers, certificates and DNS zones work on Linux as on Windows
      2. a blocking ufw is named with the command that allows hlab
      3. the trust switch makes the host trust a managed certificate
- [ ] 35 Console, faults, Storage Boxes and MCP on Linux. Requirements:
      LHOST-08, LHOST-10. Depends on: 34.
      Success criteria:
      1. a VNC client shows a server's screen through `request_console`
      2. every fault can be set and ended on Linux
      3. a Storage Box works over all its protocols and mounts on the host over SMB
- [ ] 36 Tray on KDE Plasma. Requirements: LUI-01, LUI-02, LUI-03, LUI-04.
      Depends on: 35.
      Success criteria:
      1. the tray icon appears in Plasma's system tray, shows the status and starts and stops the cloud
      2. the window offers every view and the server console works in it
- [ ] 37 Package, group and removal. Requirements: LLIFE-01, LLIFE-02,
      LLIFE-05, LLIFE-06, LPKG-01, LPKG-02, LPKG-03, LPKG-04, LPKG-05.
      Depends on: 36.
      Success criteria:
      1. `task package` builds the package file; on a fresh Arch `pacman -U` installs it and a member of `hlab` starts the cloud without a password
      2. a newer package keeps settings and state
      3. `pacman -R` and the printed command leave nothing but the group
      4. a CI job builds the package in an `archlinux:base-devel` container, and the release workflow contains the same step next to the Windows files
- [ ] 38 Clients on Linux and both platforms complete. Requirements:
      LCLI-01, LCLI-02, PLAT-02. Depends on: 37.
      Success criteria:
      1. hcloud, OpenTofu and Ansible pass their per-resource runs and build the example environment on Linux
      2. the full `task e2e` is green on Linux
      3. the user's full `task e2e` on Windows is green

## Later

- Linux hosts beyond Arch/CachyOS and desktops beyond KDE Plasma
