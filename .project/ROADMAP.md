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
- [x] 39 Package for Debian and Ubuntu (DEB-01, DEB-03, DEB-04, DEB-05, DEB-06, DEB-08, DEB-09, DEB-11)
- [x] 40 The cloud on Debian and Ubuntu (DEB-02, DEB-07)
- [x] 41 Tray on GNOME, Cinnamon and Xfce (DUI-01, DUI-02, DUI-03, DUI-04, DUI-05, DOC-11, DOC-12, DOC-13)
- [x] F3 Feedback fixes
- [ ] 44 Windows on the test machine. Requirements: TM-06, TM-07,
      TM-08. Depends on: F3, the user's Windows 11 ISO on the test machine
      (`HLAB_WINDOWS_ISO`; without it the phase stops as blocked).
      Success criteria:
      1. The full Windows end-to-end tests are green for the commit in
         the Windows 11 VM on the test machine.
      2. After one command and no further input, a Windows 11 VM made
         from the user's ISO exists whose dev service answers.
      3. After one command for a commit, a report file lists the tests
         that passed, failed and were skipped in that VM.
      4. The developer guide describes the Windows VM, its ISO and both
         commands (`docs/development/setup.md`, `build-and-test.md`,
         `release-checks.md`).
- [ ] 42 Test machine: every system in a VM. Requirements: TM-01, TM-02,
      DEB-10. Depends on: 44, the second feasibility experiment on the
      test machine (how Linux VMs are created, operated and
      photographed).
      Success criteria:
      1. One command on the test machine creates a development VM of a
         named system and sets it up without a person.
      2. One command runs the full end-to-end tests in the VMs of
         CachyOS, Kubuntu 26.04, Ubuntu 26.04, Debian 13 and Linux Mint 27
         and ends with one report per system.
      3. That run and the package tests are green for the commit.
      4. The developer guide has the setup commands per system and
         describes the test machine (`docs/development/setup.md`,
         `build-and-test.md`).
- [ ] 43 Tray checked on the test machine. Requirements: TM-03, TM-04,
      TM-05. Depends on: 42.
      Success criteria:
      1. One command installs the package in a fresh desktop VM of each
         of the five desktops and saves the screenshots of icon, menu,
         window, console and notice.
      2. The user opens one sheet with all screenshots, each named with
         desktop and step.
      3. On Debian 13 with Xfce the run shows that hlab's names resolve
         with NetworkManager.
      4. `docs/development/release-checks.md` describes the Linux checks
         on the test machine instead of the hand-made VMs.

## Later

- Linux hosts of other distribution families, and further checked
  desktops (for example MATE)
