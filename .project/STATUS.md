STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: F3 done and merged into `wcc/milestone-2` (2026-12-19): selected Linux e2e rows (UI-04, LIFE-03, SRV-07, SRV-11, SBOX-05, CLI-04, the storage rows of CLI-05 to CLI-07, LLIFE-01) green, DEB-02 green three times in a row on both images after the last fix. Last full Linux `task e2e`: 060d00b, see "Test machine". The last full Windows run (ecf8fd4) predates phases 39 to F3; phases 39 to 41 touched the tray also on Windows (`Windows.TrayNotice`), F3 the action workers
- Windows (2026-12-18): PLAT-02 fits after F2; full `task e2e` on ecf8fd4: 249 PASS, 0 failures, 0 skips (87 min)
- Base branch: wcc/milestone-2
- Last done: F3 Rebooting out of the rescue system and load balancer changes next to busy Storage Boxes no longer fail now and then, a long first cloud start survives a systemd reload on Linux, and the developer guide has the install commands for Kubuntu 26.04.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Test machine (2026-12-19): the project runs on the test machine LinuxDev (CachyOS); the packages of SPEC.md "Machine prerequisites", the `task` link, the Ansible collection, Playwright's Chromium and the dev service are installed; `task build`, `task lint`, `task test` pass. The Cloud API description was re-pinned (060d00b; Hetzner had changed it, the old copy was not at hand, so the two were not compared). Full `task e2e` on 060d00b: 281 PASS, 3 failures, 13 skips (e2e 79 min, archpkg 14 min, debpkg 19 min). UI-04 fails without an hcloud context `HLab`: it expects Hetzner's refusal of an invalid token to read "unable to authenticate", Hetzner answers "the token you have provided is invalid". SRV-11 (`hcloud server reboot` failed with "qmp: connection closed") and debian-13 DEB-02 (`hlab cloud start` in the test VM did not finish within 10 minutes while downloading the appliance image, both package VMs in parallel) passed when run alone; F3 settled all three.
- Next: the feasibility experiments (first Windows 11 as a KVM guest, Q34, with the ISO at `~/Downloads/Windows11_Client_x64_de-de_26300_9457.iso`; then how VMs are created, operated and photographed), then phase 42 Test machine, which depends on them, and phase 43. DEB-10 is no manual check any more: phase 42 runs it on the test machine (DECISIONS.md "A test machine for Claude replaces the user's development VMs")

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
- DOC-12 (F3): the developer guide gives the install commands for a Kubuntu 26.04 development machine, to copy and paste in order
- DOC-13 (41): the developer guide describes building and installing hlab from source on Linux


## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- Q34 (source: change): do the Windows end-to-end tests move into a Windows VM on the test machine?
  - Context: the user wants this tried first and, if it works, Windows taken into the test matrix before phases 42 and 43 are planned. It needs Windows 11 as a KVM guest with Hyper-V and WSL2 inside, installed without a person. Not verified; research of 2026-12-19 was mostly from memory: an answer file on a second ISO with a local account, swtpm and OVMF for TPM and Secure Boot, OpenSSH, Hyper-V and WSL2 from first-logon commands; the ISO probably has to be downloaded by the user (no stable address; the 90-day evaluation asks for a registration); licence and activation are the user's.
  - Experiment (2026-12-20, EXPERIMENTS.md E163 to E166): it works, with conditions. Windows 11 Pro installs unattended from the unmodified ISO (about 22 minutes with Hyper-V, about 45 minutes to the first `task e2e`). Hyper-V in the guest starts only when nested MBEC is hidden (`-vmx-mbec`, kernel 7.3.9). With the full list of Hyper-V enlightenments (E166) the Windows suite takes 1 h 55 min in the guest (the user's PC: 87 min); with the first, shorter list it took 4 h 49 min. That run had 34 failed rows: 30 because a 32 GB guest ran out of memory for servers, and FAULT-11 from WSL and UI-19 under load; the same rows alone gave 61 PASS, 0 FAIL in 36 min. No product defect is proven. Not tried: a guest with more than 32 GB, a full green run, the new CPU line on a fresh install, the whole chain from ISO to dev service in one go.
  - Options: (a) Windows joins the matrix: requirements for a Windows VM (the CPU line, more than 32 GB RAM, a 1 TiB sparse disk, Windows Update restarts and BitLocker off), PLAT-02 and the release rule change, a phase before 42; (b) Windows stays the user's run on their PC.
  - Decided 2026-12-20: (a), see DECISIONS.md "2026-12-20 The Windows end-to-end tests move into a Windows VM on the test machine (Q34)". Still open here until the change is worked into REQUIREMENTS.md, SPEC.md, ARCHITECTURE.md and ROADMAP.md (a phase before 42).

## If BLOCKED

- none
