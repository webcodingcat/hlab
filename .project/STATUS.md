STATUS: BLOCKED

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 38 blocked (2026-12-16) on branch `wcc/phase-38`, not merged: 38-01 (hcloud and OpenTofu client rows on Linux, 52 subtests green) and 38-03 (Linux test VM guide, Linux way in the docs) are done and reviewed; 38-02 (Ansible rows on Linux) waits for Ansible on this machine, and with it the full Linux `task e2e` of the milestone close
- Base branch: wcc/milestone-2
- Last done: 37 hlab now comes as an Arch package: pacman -U installs it with its dependencies and the group hlab, whose members start the cloud from hlab and the tray menu entry without a password while others get a hint how to join; pacman -R removes everything but the data and prints the one command that deletes it, and CI and the release build the package.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 38 Clients on Linux and both platforms complete

## Open manual checks

<!-- Requirements verified as "manual" that the user still has to look at,
     one line each: "- UI-04 (03): <requirement>". The guide is in
     phases/<id>/CHECKS.md. /wcc:project walks through them at the end of the
     milestone. -->

- LUI-04 (36): tray icon, menu, window and console window look and feel right on KDE Plasma 6 under Wayland
- DOC-09 (36): documentation says what to do on Windows and on Linux for every step that differs
- LLIFE-05 (37): shutting the Linux machine down with a running cloud follows the stop behaviour; after the reboot the cloud is stopped

## Open decisions

<!-- Questions only the user can answer: findings that would change
     REQUIREMENTS.md, SPEC.md or ARCHITECTURE.md, and wishes not yet taken
     up. One question each, with context, options and a recommendation.
     /wcc:project asks them before it builds and takes answers any
     time. -->

- none

## If BLOCKED

- 38-02 Ansible rows on Linux (phase 38): Ansible is not installed on the Linux development machine and installing it needs root. Action: the user runs `sudo pacman -S --needed ansible-core python-hcloud`, then `ansible-galaxy collection install 'hetzner.hcloud:==7.2.0'` (not the full `ansible` package); then phase 38 resumes with 38-02 and the full Linux `task e2e`.

