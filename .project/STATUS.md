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
- Test machine (2026-12-19): the project runs on the test machine LinuxDev (CachyOS); the packages of SPEC.md "Machine prerequisites", the `task` link, the Ansible collection, Playwright's Chromium and the dev service are installed; `task build`, `task lint`, `task test` pass. The Cloud API description was re-pinned (060d00b; Hetzner had changed it, the old copy was not at hand, so the two were not compared). Full `task e2e` on 060d00b: 281 PASS, 3 failures, 13 skips (e2e 79 min, archpkg 14 min, debpkg 19 min). UI-04 fails without an hcloud context `HLab`: it expects Hetzner's refusal of an invalid token to read "unable to authenticate", Hetzner answers "the token you have provided is invalid". SRV-11 (`hcloud server reboot` failed with "qmp: connection closed") and debian-13 DEB-02 (`hlab cloud start` in the test VM did not finish within 10 minutes while downloading the appliance image, both package VMs in parallel) passed when run alone.
- Next: F3 (four findings the user confirmed on 2026-12-19, and from the full e2e on the test machine, decided by the user the same day: UI-04 gets its test adjusted only, the SRV-11 reboot failure is investigated, the DEB-02 time limit is raised), the feasibility experiments (first Windows 11 as a KVM guest, Q34, with the ISO at `~/Downloads/Windows11_Client_x64_de-de_26300_9457.iso`; then how VMs are created, operated and photographed), then phases 42 and 43. DEB-10 is no manual check any more: phase 42 runs it on the test machine (DECISIONS.md "A test machine for Claude replaces the user's development VMs")

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- DUI-01 (41): on Ubuntu 26.04 with GNOME the tray icon, menu, window, console window and group notice work and look right
- DUI-02 (41): the same on Kubuntu 26.04 with KDE Plasma
- DUI-03 (41): the same on Linux Mint 27 with Cinnamon
- DUI-04 (41): the same on Debian 13 with Xfce
- DOC-11 (41): the README lists the checked Linux systems and desktops and the components with their minimum versions
- DOC-12 (41): the developer guide describes the development machine on each checked system and, from phase 42, the test machine
- DOC-13 (41): the developer guide describes building and installing hlab from source on Linux


## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- Q34 (source: change): do the Windows end-to-end tests move into a Windows VM on the test machine?
  - Context: the user wants this tried first and, if it works, Windows taken into the test matrix before phases 42 and 43 are planned. It needs Windows 11 as a KVM guest with Hyper-V and WSL2 inside, installed without a person. Not verified; research of 2026-12-19 was mostly from memory: an answer file on a second ISO with a local account, swtpm and OVMF for TPM and Secure Boot, OpenSSH, Hyper-V and WSL2 from first-logon commands; the ISO probably has to be downloaded by the user (no stable address; the 90-day evaluation asks for a registration); licence and activation are the user's.
  - Waits for: the test machine (CachyOS installed, Claude Code on it with `sudo` without a password, the project moved there, a Windows 11 ISO on its disk), then a feasibility experiment there: install unattended, enable Hyper-V and WSL2, run `task e2e` of Windows in the guest, measure the time.
  - Options: (a) it works: requirements for a Windows VM in the matrix, PLAT-02 and the release rule change, a phase before 42; (b) it does not: Windows stays the user's run on their PC.
  - Recommendation: decide by the experiment.

## If BLOCKED

- none
