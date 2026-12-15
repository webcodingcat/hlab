STATUS: BLOCKED

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 31 blocked on branch `wcc/phase-31` (not merged): 10 of 11 plans done and reviewed; plan 31-09 (Linux CI test job) waits for Q29; `task build` and `task lint` green on Linux, `task test` fails only in the 248 tests that need the OpenAPI cache
- Base branch: wcc/milestone-2
- Last done: phase 30 merged into main (2026-11-26): private repository `webcodingcat/hlab` created and `main` pushed, CI green on f19f01a (second run, after the WiX EULA step and an SBOX-18 test fix), release workflow in place; full `task e2e` green apart from the known CLI-02/load_balancers flake (three reruns green)
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: milestone 2 (Linux host) approved 2026-12-15 and set up; Build runs phase by phase. `/wcc:project` stops after phase 31: the user runs the full Windows end-to-end tests on the Windows machine (branch `wcc/milestone-2`) and `sudo scripts/dev-setup.sh` on the Linux machine, then logs in again, before phase 32 starts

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

- Reason: phase 31, plan 31-09 (Linux CI test job and `task test` green on Linux, PLAT-01/LPKG-06) needs the pinned OpenAPI descriptions, which can no longer be downloaded (Hetzner changed `cloud.spec.json`).
- Decision needed: Q29 — re-pin to the new description, or copy the cached files from the Windows machine; then 31-09 is built and the phase closes.
