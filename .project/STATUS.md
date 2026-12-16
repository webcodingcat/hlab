STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 37 done and merged into `wcc/milestone-2` (2026-12-16) on the Linux machine; `task build`, `task test`, `task lint`, all six package rows in the Arch test VM (`task e2e:package`) and LUI-01 green; the new CI `package` job and the split release workflow could not be run locally (no docker here) and are first checked by the CI run of this push; the Windows rows did not run, and phases 36 and 37 changed the shared UI harness and the tray state, so the next Windows run checks UI-01, UI-15 and the UI rows
- Base branch: wcc/milestone-2
- Last done: 37 hlab now comes as an Arch package: pacman -U installs it with its dependencies and the group hlab, whose members start the cloud from hlab and the tray menu entry without a password while others get a hint how to join; pacman -R removes everything but the data and prints the one command that deletes it, and CI and the release build the package.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 38 Clients on Linux and both platforms complete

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

