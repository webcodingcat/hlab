STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 32 done and merged into `wcc/milestone-2` (2026-12-15) on the Linux machine; `task build`, `task test`, `task lint` and the Linux end-to-end rows of phase 32 green (8 of 8; milestone 1 rows skip on Linux until ported); the Windows end-to-end rows did not run, and phase 32 changed shared code (cloud uplink wiring, e2e harness split), so the next Windows run checks them
- Base branch: wcc/milestone-2
- Last done: 32 On Linux, hlab cloud start boots the appliance under QEMU with its own bridge, TAP ports and systemd-resolved names, servers created with the hcloud CLI boot, resolve and reach the internet while staying isolated from each other, and hlab cloud stop removes every interface, route and resolver entry again; task e2e runs the Linux rows without root.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 33 Servers and disks on Linux (built on the Linux machine)

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- none

## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- none

## If BLOCKED

- Reason: -
- Decision needed: -
