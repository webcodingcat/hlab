STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 31 done and merged into `wcc/milestone-2` (2026-12-15); OpenAPI descriptions re-pinned (Q29); `task build`, `task test` and `task lint` green on Linux and Windows; full Windows end-to-end run on 2026-12-15: 242 passed, 3 failed for reasons outside phase 31 (INST-01: WiX missing on the new machine; CLI-03/servers: most likely the hourly backup job locked the server; CLI-02/load_balancers: 423 `locked` under full load), all three passed when repeated
- Base branch: wcc/milestone-2
- Last done: 31 The service, command line and tray now build on Linux as well as Windows from one code base, with the disk format and file names coming from the platform; scripts/dev-setup.sh prepares the Linux machine, and CI builds, lints and tests on Linux too.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 32 Linux skeleton. It is built on the Linux machine; before it starts, the user runs `sudo scripts/dev-setup.sh` there and logs in again (the Windows end-to-end run after phase 31 is done)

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
