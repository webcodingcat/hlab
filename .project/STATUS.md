STATUS: MANUAL_CHECK

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: B5 done and merged into `wcc/milestone-2` (2026-12-16); milestone 2 built and tagged `wcc-milestone-2`. Full Linux `task e2e` on a09a62e: 272 PASS, 12 Windows-only skips, 0 failures (71 min). The Windows run is the manual check PLAT-02; it also covers UI-01, UI-15 and the UI rows changed by phases 36 and 37
- Base branch: wcc/milestone-2
- Last done: B5 OpenTofu, Ansible and the hcloud CLI no longer fail with locked when they create or attach related resources in parallel, a command on a server waits behind its automatic daily backup instead of being refused, and the full Linux task e2e is green in one run.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: all phases of milestone 2 are built

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- LUI-04 (36): tray icon, menu, window and console window look and feel right on KDE Plasma 6 under Wayland
- DOC-09 (36): documentation says what to do on Windows and on Linux for every step that differs
- LLIFE-05 (37): shutting the Linux machine down with a running cloud follows the stop behaviour; after the reboot the cloud is stopped
- PLAT-02 (38): every end-to-end test of milestone 1 still passes on Windows with Hyper-V in the user's full `task e2e` run
  - Run of 2026-12-17 on 2835d3d (76 min): 233 PASS, 13 rows failed, 0 skips. 11 of them (LIFE-02, LIFE-03, LIFE-04, LIFE-04/netplan_private, LIFE-07, SBOX-03/compact, SBOX-05, SBOX-06, SBOX-07, UI-03, SRV-19) failed because the test helper replaced settings files by rename, which the interactive user may not do on Windows, and are fixed in the helper; CLI-01/servers and SBOX-13 are in Q32. Repeated on their own with the fix, all 13 pass. Not yet green in one full run.
- DOC-10 (38): the release checks guide sets up the fresh CachyOS test VM on the Windows host and walks through the manual Linux checks

## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- Q32: Are the two rare errors the Windows run of 2026-12-17 showed fixed before milestone 2 is finished?
  - Context, reset: `hcloud server reset` reached server 134 0.12 s after the guest's own reboot (Hyper-V events 18514 and 18512). Hyper-V did the reset, but `Restart-VM -Force` (`internal/platform/hyperv/hyperv.go`, PowerReset) did not return and failed after 300 s, so the action ended as failed although the server had been reset. Seen once, in CLI-01/servers.
  - Context, storage box: in SBOX-13 borg got "connection refused" on port 23 in the same second in which other storage boxes were created. Probable cause, not proven: `applySSHD` in `internal/storageagent/apply_linux.go` reloads sshd whenever the accounts change, and sshd closes and reopens its listening sockets on a reload, so a new SSH connection to any box can be refused for a moment.
  - Options: fix both in a feedback phase, then a full Windows run; or leave both as they are and repeat only the full Windows run.
  - Recommendation: fix both; the full run afterwards settles PLAT-02 as well.

## If BLOCKED

- none
