STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 36 done and merged into `wcc/milestone-2` (2026-12-16) on the Linux machine; `task build`, `task test`, `task lint` and the phase's Linux e2e rows green (LUI-01, LUI-03, LHOST-02 with /tray, LLIFE-07 and the 12 UI rows now run on Linux); the Windows rows did not run, and phase 36 compares the console origin with its scheme on Windows too and changed the shared UI harness (runSpec, startTray, fixtures.ts), so the next Windows run checks UI-01, UI-15 and the UI rows
- Base branch: wcc/milestone-2
- Last done: 36 On KDE Plasma the HLab icon sits in the system tray, shows the cloud's state, starts and stops the cloud and opens the window with every view and a working server console; hlabd now stops cleanly on Linux and keeps its config, catalog and log files readable for the hlab group.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 37 Package, group and removal

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- LUI-04 (36): tray icon, menu, window and console window look and feel right on KDE Plasma 6 under Wayland
- DOC-09 (36): documentation says what to do on Windows and on Linux for every step that differs
- LLIFE-05 (37): shutting the Linux machine down with a running cloud follows the stop behaviour; after the reboot the cloud is stopped

## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- none

## If BLOCKED

- none

