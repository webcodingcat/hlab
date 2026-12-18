STATUS: READY

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: F2 done and merged into `wcc/milestone-2` (2026-12-17); milestone 2 built and tagged `wcc-milestone-2` again. Full Linux `task e2e` on 5db422b: all green except CLI-02/load_balancers and the package rows, both fixed in the tests (E130, E131) and green on rerun
- Windows (2026-12-18): PLAT-02 fits after F2; full `task e2e` on ecf8fd4: 249 PASS, 0 failures, 0 skips (87 min)
- Base branch: wcc/milestone-2
- Last done: F2 `hlab cloud start` now shows each step of the start, with download progress, until the cloud runs, and tells a user outside the group hlab how to join it; the console window has a "Paste text" button that types the clipboard correctly whatever the host keyboard layout, the tray windows carry the HLab icon on Plasma under Wayland, and README and developer guide describe Windows and Linux as built.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: milestone 2 is extended to the Debian family (phases 39 to 41, drafted 2026-12-18); the user confirms the draft, then SPEC.md and ARCHITECTURE.md follow, the feasibility check and the review run, and the status turns READY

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
