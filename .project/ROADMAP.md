# ROADMAP: hlab

<!-- A milestone is a version: it ends with all end-to-end tests and a tag.
     A phase is a slice of it that runs and can be checked.
     /wcc:project inserts feedback phases (F1, ...) for reported bugs,
     backlog phases (B1, ...) for backlog items the user takes in, and further milestones before "Later".
     A finished phase shrinks to one line. -->

## Milestone 1: first version

Done: phases 01–30, B1–B4; tag wcc-milestone-1; version v0.1.0

## Milestone 2: Linux host

- [x] 31 One code base for two platforms (PLAT-01, PLAT-03, LPKG-06)
- [x] 32 Linux skeleton (LHOST-01, LHOST-03, LHOST-04, LHOST-05, LDNS-01, LLIFE-07)
- [x] 33 Servers and disks on Linux (LHOST-02, LHOST-06, LHOST-11, LLIFE-03, LLIFE-04)
- [x] 34 Networks, names and trust on Linux (LHOST-07, LHOST-09, LDNS-02, LDNS-03, LDNS-04)
- [x] 35 Console, faults, Storage Boxes and MCP on Linux (LHOST-08, LHOST-10)
- [x] 36 Tray on KDE Plasma (LUI-01, LUI-02, LUI-03, LUI-04)
- [x] 37 Package, group and removal (LLIFE-01, LLIFE-02, LLIFE-05, LLIFE-06, LPKG-01, LPKG-02, LPKG-03, LPKG-04, LPKG-05)
- [x] 38 Clients on Linux and both platforms complete (LCLI-01, LCLI-02, PLAT-02, DOC-10)
- [x] B5 Backlog
- [x] F1 Feedback fixes
- [x] F2 Feedback fixes (LIFE-11, UI-19)
- [ ] 39 Package for Debian and Ubuntu. Requirements: DEB-01, DEB-03,
      DEB-04, DEB-05, DEB-06, DEB-08, DEB-09, DEB-11. Depends on: 37.
      Success criteria:
      1. `task package` also builds one `.deb` file, and the hosted CI
         builds it on every push and attaches it to a release.
      2. `apt install ./<file>` on a fresh Debian 13 and a fresh Ubuntu
         26.04 installs hlab with everything it needs, creates the group
         `hlab` and prints how to join it; where a component is too old
         `apt` refuses and names it.
      3. A newer `.deb` over an older one keeps settings and state.
      4. `apt remove` leaves only the user data, `apt purge` only the
         group `hlab`.
      5. The trust switch adds the hlab CA to the system's trust store on
         both systems and removes it again.
- [ ] 40 The cloud on Debian and Ubuntu. Requirements: DEB-02, DEB-07,
      DEB-10. Depends on: 39.
      Success criteria:
      1. On Debian 13 and Ubuntu 26.04 a member of the group starts the
         cloud from the installed package, reaches a server via SSH under
         its name, and stop leaves nothing behind.
      2. With a QEMU older than the minimum the cloud does not start and
         hlab names the version found and the version needed.
      3. The developer guide says how to set up the development machine
         with Kubuntu 26.04 on which the user runs the full `task e2e`.
- [ ] 41 Tray on GNOME, Cinnamon and Xfce. Requirements: DUI-01, DUI-02,
      DUI-03, DUI-04, DUI-05, DOC-11, DOC-12, DOC-13. Depends on: 39.
      Success criteria:
      1. The tray program shows its icon, menu, window and console window
         on Ubuntu with GNOME, Kubuntu with KDE Plasma, Linux Mint with
         Cinnamon and Debian with Xfce, each under the session it starts
         by default.
      2. On a desktop without a place for tray icons the window opens
         directly and says what to install.
      3. The README lists the checked systems and desktops and the
         components with their minimum versions.
      4. The developer guide says how to set up the four test VMs, and
         how to build and install hlab from source on Linux.

## Later

- Linux hosts of other distribution families, and further checked
  desktops (for example MATE)
