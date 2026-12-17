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
- [ ] F2 Feedback fixes. Requirements: LIFE-11, UI-19. Depends on: F1.
      Success criteria:
      1. `hlab cloud start` shows its steps until the cloud runs, and tells a user outside the group `hlab` how to join it
      2. "Paste text" in the console window types a random root password right on a machine with a German keyboard
      3. the windows of the installed package show the HLab icon on KDE Plasma under Wayland
      4. README and developer guide describe Windows and Linux as built
      5. the full `task e2e` is green on Linux

## Later

- Linux hosts beyond Arch/CachyOS and desktops beyond KDE Plasma
