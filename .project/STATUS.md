STATUS: MANUAL_CHECK

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 41 done and merged into `wcc/milestone-2` (2026-12-19), the last phase of milestone 2; full Linux `task e2e` on 5491b6e: 288 PASS, 0 failures, 12 skips (all Windows-only rows with a Linux counterpart), e2e 57 min, archpkg 20 min, debpkg 21 min; the milestone verifier's documentation findings are fixed in a8cd540. The last full Windows run (ecf8fd4) predates phases 39 to 41, which touched the tray also on Windows (`Windows.TrayNotice`)
- Windows (2026-12-18): PLAT-02 fits after F2; full `task e2e` on ecf8fd4: 249 PASS, 0 failures, 0 skips (87 min)
- Base branch: wcc/milestone-2
- Last done: 41 When the desktop has no place for tray icons, the tray window opens with a notice naming what to install (GNOME, MATE, others); the packages set the window icon under X11 and apply the NetworkManager settings at once; the developer guide describes the four Debian-family test VMs and building from source, and the README names the desktops the tray is made for.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: all phases of milestone 2 are built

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
