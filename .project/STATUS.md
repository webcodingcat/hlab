STATUS: MANUAL_CHECK

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: F1 done and merged into `wcc/milestone-2` (2026-12-17); milestone 2 built and tagged `wcc-milestone-2`. Full Linux `task e2e` on a09a62e: 272 PASS, 12 Windows-only skips, 0 failures (71 min); full Windows `task e2e` on ff2e62c: 247 PASS, 0 FAIL, 0 SKIP (77 min)
- Windows (2026-12-17): PLAT-02 fits; full `task e2e` on ff2e62c: 247 PASS, 0 failures, 0 skips (77 min)
- Base branch: wcc/milestone-2
- Last done: F1 A server reset that meets the guest's own reboot now succeeds within a second instead of failing after 5 minutes, and existing storage boxes keep accepting SSH on ports 22 and 23 while other boxes or accounts are created or changed.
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
- DOC-10 (38): the release checks guide sets up the fresh CachyOS test VM on the Windows host and walks through the manual Linux checks

## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- none

## If BLOCKED

- none
