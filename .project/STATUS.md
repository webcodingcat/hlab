STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: B5 done (2026-12-11); milestone 2 has 7 phases open; the OpenAPI pins live in the prerelease `openapi-pins` of the repository; the dev unit `hlab-dev.service` is installed on the development machine
- Base branch: wcc/milestone-2
- Last done: B5 task openapi downloads the two pinned Hetzner OpenAPI descriptions from the project's own release openapi-pins, so a new Hetzner publication no longer breaks fresh machines or CI; task openapi:repin renews a pin deliberately.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 32 Servers and disks on QEMU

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

- Q30 (B5, verifier): Should SPEC.md "References" say that `task openapi` downloads the Storage Box description from the release `openapi-pins`, as it already says for the Cloud API description?
  - Context: since phase B5 `task openapi` fetches both descriptions from the release `openapi-pins`, and Hetzner's address is only the lock file's `source`; the "Stack" section and the Cloud API entry say so, but the Storage Box entry under "References" still names `https://docs.hetzner.cloud/hetzner.spec.json` as the download.
  - Options: 1. Reword the entry like the Cloud API one 2. Leave it as it is
  - Recommendation: 1, because it is only a wording fix that makes SPEC.md match what Q29 decided and what is built
  - Affects: API-10, SPEC.md "References"

## If BLOCKED

- Reason: -
- Decision needed: -
