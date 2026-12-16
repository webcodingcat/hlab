STATUS: BLOCKED

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 33 blocked on branch `wcc/phase-33` (2026-12-16): plans 33-01 to 33-08 merged there, 33-09 blocked (see below), 33-10 waits; previous: 32 done and merged into `wcc/milestone-2` (2026-12-15)
- Base branch: wcc/milestone-2
- Last done: 32 On Linux, hlab cloud start boots the appliance under QEMU with its own bridge, TAP ports and systemd-resolved names, servers created with the hcloud CLI boot, resolve and reach the internet while staying isolated from each other, and hlab cloud stop removes every interface, route and resolver entry again; task e2e runs the Linux rows without root.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 33 Servers and disks on Linux (built on the Linux machine)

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

- Q30 (phase 33, plan 33-09): Should rocky-8 and alma-8 run on the Linux host with a firmware of hlab's own, or not be offered there?
  - Context: Under Arch's edk2-ovmf 202611 both images crash in the firmware right after it starts their boot loader (shim leaves grub's code non-executable); the firmware no longer has a switch for this and no QEMU option helps (E75). Every other image boots; SRV-23, SRV-24 (rocky-8, alma-8, the rocky-8 "extra" fixture) and SRV-08 (its rebuild picks rocky-8) fail on Linux.
  - Options: 1. Ship or pin an OVMF build in which the memory attribute protocol can be switched off, departing from "firmware from the system descriptors". 2. Do not offer rocky-8 and alma-8 on the Linux host (left out of the image list there, their SRV-23/SRV-24 rows and the extra fixture skipped on Linux, SRV-08 rebuilding to a bootable image); a requirements change. 3. Offer them on Linux but report a clear error when a server is created from them. 4. Start only these two images with legacy BIOS (SeaBIOS, part of the QEMU package) on the Linux host, every other image stays on UEFI. Found by the coordinating session after the phase ended; not tried yet: the published kickstarts of both images install a BIOS boot loader (`biosboot` partition, `grub2-install --target=i386-pc`).
  - Recommendation: 4, tried first with one boot of each image, because all images stay available and no firmware has to be maintained; falls back to 2 if either image does not boot, also after snapshot, rebuild and rescue. (The phase recommended 2, without having considered 4.)
  - Affects: LHOST-06, SRV-23, SRV-24, SRV-08, CAT-06; ARCHITECTURE "platform/qemu" (firmware)

## If BLOCKED

- Reason: plan 33-09 (end-to-end rows on Linux) cannot be finished: rocky-8 and alma-8 do not boot under the system firmware (Q30), and CAT-03 needs an hcloud context for the real Hetzner API, which does not exist on this Linux machine; 33-10 (documentation) waits for 33-09; all other plans of phase 33 are merged into `wcc/phase-33`
- Decision needed: answer Q30; and create the hcloud context `HLab` on this machine (`hcloud context create HLab` with a token of the Hetzner test project, as on Windows) or set `HLAB_HCLOUD_CONTEXT` to an existing one
