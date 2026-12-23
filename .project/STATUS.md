STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 42 done and merged into `wcc/milestone-2` (2026-12-23): `task tm:linux:create -- <system>` and `task tm:linux:e2e` work for all five systems; `task e2e` is now `e2e:suite` plus `e2e:package`; LUI-01 skips outside KDE Plasma, LDNS-01/running where systemd-resolved is not active. Close run on a04c9b2: all five systems passed (2 h 43 min), package tests green. Fixed on the way: a latent slot deadlock of image fixtures, the exit code 3 of the test-machine reports (also Windows), and the storage agent's 30 s wait per subvolume delete (CLI-07 timeouts)
- Windows (2026-12-22): full run in the Windows VM of the test machine on 1a2bc1c: 229 passed, 0 failed, 1 skipped (CAT-03, no hcloud context `HLab`), 1 h 29 min; report `~/vm/windows11-test/reports/windows-1a2bc1c….txt`. The phases' VM is `~/vm/windows11` (not yet created; `~/vm/windows11-test` belongs to `task tm:test`); `~/vm/win11-experiment`, `win11-clean` and `win11-phase44` are experiment leftovers the user may delete
- Base branch: wcc/milestone-2
- Last done: 42 The test machine builds a development VM of CachyOS, Kubuntu 26.04, Ubuntu 26.04, Debian 13 or Linux Mint 27 with one command, set up from the developer guide's own commands, and runs the full end-to-end tests in all five with another, ending in one report per system and a combined one; the last run and the package tests were green. Storage-box removals no longer wait 30 s per deleted subvolume.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Test machine (2026-12-19): the project runs on the test machine LinuxDev (CachyOS); the packages of SPEC.md "Machine prerequisites", the `task` link, the Ansible collection, Playwright's Chromium and the dev service are installed; `task build`, `task lint`, `task test` pass. The Cloud API description was re-pinned (060d00b; Hetzner had changed it, the old copy was not at hand, so the two were not compared). Full `task e2e` on 060d00b: 281 PASS, 3 failures, 13 skips (e2e 79 min, archpkg 14 min, debpkg 19 min). UI-04 fails without an hcloud context `HLab`: it expects Hetzner's refusal of an invalid token to read "unable to authenticate", Hetzner answers "the token you have provided is invalid". SRV-11 (`hcloud server reboot` failed with "qmp: connection closed") and debian-13 DEB-02 (`hlab cloud start` in the test VM did not finish within 10 minutes while downloading the appliance image, both package VMs in parallel) passed when run alone; F3 settled all three. The desktop session lacks the group `hlab-dev` until the user logs in again (checked 2026-12-20); until then phases and end-to-end tests on the test machine itself are started through `sudo -u saij env PATH="$PATH" HOME="$HOME" bash -c '...'`, which takes the groups anew.
- Not checked by a main session (2026-12-22): why the e2e deadlock never showed on the user's Windows PC is a guess (timing, speed, number of cores); in plan 44-05 the implementer adjusted a name check of the TM-07 test (the report names leaf subtests such as `API-01/host`), which the phase called intended and the review passed. The release checks in the hand-made test VMs with the installer suite (`task e2e:elevated`) stay on the user's Windows PC. CI for 55dd50d is green
- The user lifted the pause after phase 44 (2026-12-22): phases 42 and 43 run without a further question. The experiment VMs `win11-experiment`, `win11-clean` and `win11-phase44` are kept
- Second feasibility experiment done (2026-12-22, EXPERIMENTS.md E179 to E187); phase 42 added E188 to E193 and re-read E185 (most likely a stopped run, not a deadlock). The phases' Linux VMs `~/vm/linux/<system>` exist only for `cachyos` and `mint-27`; `~/vm/linux-test/` belongs to `task tm:test`; installation media are cached in `~/vm/media`. Leftovers of the experiments: `~/vm/exp-linux/` (about 100 GB incl. `seed/` with 12 GB), all VMs shut down
- Next: 43 Tray checked on the test machine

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
- DOC-10 (44): release-checks.md describes the full Windows run on the test machine before a release
- DOC-12 (44): the developer guide describes the Windows VM of the test machine, its ISO and both commands
- DOC-12 (42): the developer guide gives the setup commands for all five Linux systems and describes the Linux VMs of the test machine
- DOC-10 (42): release-checks.md describes the Linux runs on the test machine before a release
- DOC-10 (43): release-checks.md describes the tray check, the sheet and the hand checks in a run VM of the test machine
- DOC-12 (43): the developer guide describes the desktop VMs of the tray check and `task tm:linux:tray`


## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- Q36 (phase 43, planning): Should SPEC.md "Machine prerequisites" say that a desktop VM has 10 GB RAM and a 120 GiB sparse disk instead of 8 GB and 60 GB?
  - Context: with hlab's default reserves a server needs 90 GiB free disk and Plasma needs about 8.1 GB RAM (EXPERIMENTS.md E194), so the console step does not fit 8 GB / 60 GB; phase 43 builds the larger VMs (DECISIONS.md 2026-12-23).
  - Options: 1. change SPEC.md to 10 GB / 120 GiB sparse 2. keep 8 GB / 60 GB and lower hlab's reserves inside the desktop VMs
  - Recommendation: 1, because the disk is sparse and costs about 15 GB on the host, and lowered reserves test a setting no user has and leave 0.15 GiB of room
  - Affects: TM-03, SPEC.md "Machine prerequisites"

## If BLOCKED

- none
