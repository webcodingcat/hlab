STATUS: IN_PROGRESS

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 33 done and merged into `wcc/milestone-2` (2026-12-16) on the Linux machine; `task build`, `task test`, `task lint` and every Linux end-to-end row green (`task e2e -- -v`, 2011 s); the Windows end-to-end rows did not run, and phase 33 changed shared code (servers, cloud, actions, images/rescue base `rescue-v3`, e2e harness), so the next Windows run checks them
- Base branch: wcc/milestone-2
- Last done: 33 On Linux, servers boot with legacy BIOS like Hetzner's, and every server action, image, ISO, rescue, volume, resize, snapshot and backup works as on Windows; stopping the cloud saves the servers and starting resumes them (a state that cannot be loaded boots from disk and says so on the start action), and without KVM (or with [cloud] kvm = false) servers boot emulated while status, tray and window say they run slower.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 34 Networks, names and trust on Linux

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

- none
