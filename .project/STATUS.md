STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 39 done (2026-12-12); milestone 2 has 6 phases open; the OpenAPI pins live in the prerelease `openapi-pins` of the repository; the dev unit `hlab-dev.service` is installed on the development machine
- Base branch: wcc/milestone-2
- Last done: 39 Every server on a Linux host now starts with legacy BIOS like on Hetzner, also from snapshots and backups, and servers made earlier with UEFI are switched at the next cloud start; the appliance and Windows hosts stay on UEFI.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 33 Networks and the host firewall

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- DOC-09 (31): the developer guide describes the Linux setup, build and tests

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
