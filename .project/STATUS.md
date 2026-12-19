STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 40 done and merged into `wcc/milestone-2` (2026-12-19); TestDebPackage incl. DEB-02 green on both images (21 min), LHOST-10 and test/archpkg green on 1506d61; the CI fix for the Windows `test` job (uninstall purge list) is in this push. This machine keeps the old sudoers rule until the user reruns `sudo scripts/dev-setup.sh`
- Windows (2026-12-18): PLAT-02 fits after F2; full `task e2e` on ecf8fd4: 249 PASS, 0 failures, 0 skips (87 min)
- Base branch: wcc/milestone-2
- Last done: 40 On Debian 13 and Ubuntu 26.04 a member of the group hlab starts the cloud from the installed .deb, reaches a server by its name via SSH, and stop leaves nothing behind; a QEMU older than 9.0 is refused with both versions named; the developer guide sets up a Kubuntu 26.04 development machine, where dev-setup.sh now works with sudo-rs and the Arch package builds in a podman container.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 41 Tray on GNOME, Cinnamon and Xfce

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- DEB-10 (40): every end-to-end test of the Linux host passes on a Kubuntu 26.04 development machine set up as the developer guide says
- DUI-01 (41): on Ubuntu 26.04 with GNOME the tray icon, menu, window, console window and group notice work and look right
- DUI-02 (41): the same on Kubuntu 26.04 with KDE Plasma
- DUI-03 (41): the same on Linux Mint 27 with Cinnamon (Mint 27 not released yet)
- DUI-04 (41): the same on Debian 13 with Xfce, and hlab's names resolve with NetworkManager
- DOC-11 (41): the README lists the checked Linux systems and desktops and the components with their minimum versions
- DOC-12 (41): the developer guide describes the Kubuntu development machine and the four Debian-family test VMs
- DOC-13 (41): the developer guide describes building and installing hlab from source on Linux


## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- none

## If BLOCKED

- none
