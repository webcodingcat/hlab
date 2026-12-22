STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 44 done and merged into `wcc/milestone-2` (2026-12-22): `task tm:windows:create` and `task tm:windows:e2e` work; WSL2 adapter watcher fixed (HOST-03), FAULT-11 and UI-19 tests repaired, e2e rows of shared fixtures no longer deadlock (start gates, `-parallel 24`), a qgroup listing race in the storage agent fixed. Full Linux `task e2e` on 8a703a0: 297 PASS, 0 failures, 13 skips
- Windows (2026-12-22): full run in the Windows VM of the test machine on 1a2bc1c: 229 passed, 0 failed, 1 skipped (CAT-03, no hcloud context `HLab`), 1 h 29 min; report `~/vm/windows11-test/reports/windows-1a2bc1c….txt`. The phases' VM is `~/vm/windows11` (not yet created; `~/vm/windows11-test` belongs to `task tm:test`); `~/vm/win11-experiment`, `win11-clean` and `win11-phase44` are experiment leftovers the user may delete
- Base branch: wcc/milestone-2
- Last done: 44 The test machine builds a Windows 11 VM from the user's ISO with one command and runs the full Windows end-to-end tests of a commit in it with another, ending in a report file; the last full run was green. WSL2 now reaches the servers even when WSL first starts after the cloud.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Test machine (2026-12-19): the project runs on the test machine LinuxDev (CachyOS); the packages of SPEC.md "Machine prerequisites", the `task` link, the Ansible collection, Playwright's Chromium and the dev service are installed; `task build`, `task lint`, `task test` pass. The Cloud API description was re-pinned (060d00b; Hetzner had changed it, the old copy was not at hand, so the two were not compared). Full `task e2e` on 060d00b: 281 PASS, 3 failures, 13 skips (e2e 79 min, archpkg 14 min, debpkg 19 min). UI-04 fails without an hcloud context `HLab`: it expects Hetzner's refusal of an invalid token to read "unable to authenticate", Hetzner answers "the token you have provided is invalid". SRV-11 (`hcloud server reboot` failed with "qmp: connection closed") and debian-13 DEB-02 (`hlab cloud start` in the test VM did not finish within 10 minutes while downloading the appliance image, both package VMs in parallel) passed when run alone; F3 settled all three. The desktop session lacks the group `hlab-dev` until the user logs in again (checked 2026-12-20); until then phases and end-to-end tests on the test machine itself are started through `sudo -u saij env PATH="$PATH" HOME="$HOME" bash -c '...'`, which takes the groups anew.
- Not checked by a main session (2026-12-22): why the e2e deadlock never showed on the user's Windows PC is a guess (timing, speed, number of cores); in plan 44-05 the implementer adjusted a name check of the TM-07 test (the report names leaf subtests such as `API-01/host`), which the phase called intended and the review passed. The release checks in the hand-made test VMs with the installer suite (`task e2e:elevated`) stay on the user's Windows PC. CI for 55dd50d is green
- Paused by the user after phase 44 (2026-12-22): nothing starts before the user says so
- Next: 42 Test machine, after the second feasibility experiment it depends on (how Linux VMs are created, operated and photographed); then phase 43. DEB-10 is no manual check any more: phase 42 runs it on the test machine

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


## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- Q35: Should the full end-to-end tests also run once on the user's own Windows PC before the release, because phase 44 changed the shared test harness (rows of a shared fixture start together, `-parallel 24`)?
  - Context: the harness change was part of the green full run in the Windows VM of the test machine (1a2bc1c, 229 passed) and of the green full Linux run; on the user's PC nothing ran since.
  - Options: (a) no extra run, the release checks on the PC (`task e2e:elevated`) are the only run there; (b) one full `task e2e` on the PC before the release.
  - Recommendation: (a).

## If BLOCKED

- none
