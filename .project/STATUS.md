STATUS: BLOCKED

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 32 blocked on Q30 (2026-12-11), plans 32-01 to 32-06 merged into wcc/phase-32; B5 done (2026-12-11); milestone 2 has 7 phases open; the OpenAPI pins live in the prerelease `openapi-pins` of the repository; the dev unit `hlab-dev.service` is installed on the development machine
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

- Q30 (phase 32, plan 32-07): How should hlab handle the system images rocky-8 and alma-8, which do not boot under the OVMF firmware of current Linux distributions?
  - Context: On the development machine (edk2-ovmf 202611) both crash in the firmware before the kernel runs: EL8's shim jumps into a GRUB page the firmware marks not executable, and with that protection off the EL8 kernel 4.18 fails at the next one. The firmware has no switch for it (UninstallMemAttrProtocol is missing in this build); serial logs in the phase folder. This fails SRV-08 (rebuild to rocky-8) and SRV-24 for rocky-8, alma-8 and the keyless rocky-8 server; the other 14 images and all other rows pass.
  - Options: 1. Keep the host's firmware and mark rocky-8 and alma-8 as not available on Linux hosts (the API refuses creating them there with a clear error, Windows keeps them; SRV-08 rebuilds to another image). 2. Prefer a firmware build that carries the protection switch when the host has one (Fedora/RHEL edk2) and fall back as in 1 otherwise. 3. Ship an own OVMF build with hlab. 4. Leave it as is and accept that EL8 servers do not boot on such hosts.
  - Recommendation: 1, because EL8 reaches end of maintenance soon, no firmware on current distributions fixes it, and a clear error is better than a server that never answers.
  - Affects: LNX-02, CAT-09, SRV-08, SRV-24, SPEC.md "Hypervisor", ARCHITECTURE "platform/qemu"

## If BLOCKED

- Reason: plan 32-07 of phase 32: rocky-8 and alma-8 do not boot under the host's OVMF firmware (E67), so SRV-08 and SRV-24 fail; all other rows of the phase pass on branch wcc/plan-32-07 (44e9a5b, reviewed, not merged)
- Decision needed: Q30 (how hlab handles rocky-8 and alma-8 on Linux hosts); then 32-07 is finished and merged and 32-08 (documentation) and the close follow
