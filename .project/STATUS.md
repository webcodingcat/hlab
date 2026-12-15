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

- Q29 (31): Hetzner has changed its published Cloud API description, so the pinned copy can no longer be downloaded; should HLab be re-pinned to the new description, or should the old copy come from the Windows machine?
  - Context: `task openapi` on the Linux machine stops with "a deliberate re-pin is needed" for `cloud.spec.json`; the cache there is empty, so the fast tests that check the API against the description cannot run on Linux, and the new Linux CI job (fresh cache) would turn red the same way. The Windows machine still has the old copy in `%LocalAppData%\hlab\openapi\`. Phase 31 did not re-pin on its own, because the pin is a deliberate protection.
  - Options: 1. Re-pin now by the steps in docs/development/releasing.md, in a commit of its own, and fix what the new description breaks. 2. Copy the two cached files from the Windows machine to `~/.cache/hlab/openapi/` on Linux and keep the old pin until a later re-pin (the Linux CI job stays red until then).
  - Recommendation: 1, because CI on a fresh runner cannot get the old copy and the Linux job needs the description in every run.
  - Affects: PLAT-01 (success criterion 1 of phase 31), API conformance tests

## If BLOCKED

- Reason: phase 31, plan 31-09 (Linux CI test job and `task test` green on Linux, PLAT-01/LPKG-06) needs the pinned OpenAPI descriptions, which can no longer be downloaded (Hetzner changed `cloud.spec.json`).
- Decision needed: Q29 — re-pin to the new description, or copy the cached files from the Windows machine; then 31-09 is built and the phase closes.
