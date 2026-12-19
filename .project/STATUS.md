STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 39 done and merged into `wcc/milestone-2` (2026-12-19); Linux e2e (test/e2e and test/archpkg) on cd3c1fd: 273 PASS, 0 failures; TestDebPackage green on both images. The cloud now uses machine `pc-q35-9.0` and QMP via `-mon`, so it starts on QEMU 10.x; the CI `deb` job runs for the first time with this push
- Windows (2026-12-18): PLAT-02 fits after F2; full `task e2e` on ecf8fd4: 249 PASS, 0 failures, 0 skips (87 min)
- Base branch: wcc/milestone-2
- Last done: 39 hlab now comes as a .deb for Debian 13 and Ubuntu 26.04: `task package` builds it in a podman container and CI builds and releases it; `apt install` brings all dependencies, creates the group hlab and says how to join, an upgrade keeps settings and state, `apt remove` keeps only the user data, `apt purge` deletes it, and the trust switch uses the system trust store there; the cloud now also starts on QEMU 10.x.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 40 The cloud on Debian and Ubuntu

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->


## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- none

## If BLOCKED

- none
