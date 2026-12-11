STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 31 done (2026-12-11); milestone 2 has 7 phases open; the dev unit `hlab-dev.service` is installed on the development machine
- Base branch: wcc/milestone-2
- Last done: 31 On Linux, after one sudo setup script, hlab cloud start and stop run the dev cloud on QEMU/KVM without a password, hcloud reaches api.hetzner.internal, a host without usable KVM, QEMU, firmware or name server is refused with what is missing, and CI builds, tests and lints on Linux.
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

- Q29: Hetzner replaces its published OpenAPI descriptions often (twice on 2026-12-11, the second time only a text change), and each time every machine and CI job without a cached copy fails until the pin is renewed by hand. Options: (a) keep a copy of the pinned descriptions where the project controls it, for example as an asset of a GitHub release, and download from there (recommended; the pin then changes only when the project wants it); (b) commit the copies to the repository (simplest, but the files carry no licence, see "2026-11-18 OpenAPI copy not committed"); (c) leave it and renew the pin whenever it breaks.

## If BLOCKED

- Reason: -
- Decision needed: -
