STATUS: BLOCKED

<!-- Allowed values: IDEA, IDEA_DONE, SPEC_REVIEW, READY, IN_PROGRESS, MANUAL_CHECK, BLOCKED, DONE -->

## Current state

<!-- One or two sentences per line; details belong in the phase folder. -->

- Milestone: 2
- Phase: 34 done and merged into `wcc/milestone-2` (2026-12-16) on the Linux machine; `task build`, `task test`, `task lint` and the phase's Linux end-to-end rows green (`task e2e -- -v -run 'TestE2E/(NET-0[234]|PIP-02|FIP-02|FW-0[23]|DNS-02|RDNS-02|LB-0[2345]|LDNS-01|LDNS-04)$'`, 287 s); the Windows end-to-end rows did not run, and phase 34 changed shared e2e helpers (dns, lb, network fixtures) and `cloud.Start`, so the next Windows run checks them
- Base branch: wcc/milestone-2
- Last done: 34 On Linux, private networks, floating IPs, firewalls, load balancers, certificates and DNS zones work as on Windows; host names resolve under NetworkManager, openresolv or a plain /etc/resolv.conf too (restored exactly at stop or after a crash), a blocking host firewall refuses the start with the command that allows hlab, and the trust switch adds the hlab CA to the system store.
- Released (2026-11-26): `main` holds milestone 1 (3936af8, CI green) and is pushed; v0.1.0 published at https://github.com/webcodingcat/hlab/releases/tag/v0.1.0 with hlab-0.1.0.msi, hlab-setup-0.1.0.exe and SHA256SUMS.txt
- Next: 35 Console, faults, Storage Boxes and MCP on Linux
- Phase 35 (branch `wcc/phase-35`, not yet merged): all plans built, reviewed and merged into the phase branch; `task test`, `task lint` and the full Linux `task e2e -- -v` green except `TestE2E/LHOST-10` (1123 s), which needs a reboot; the Windows end-to-end rows did not run, and phase 35 changed shared e2e helpers (host, clients, storagebox, life, fault_net), so the next Windows run checks them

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

- Plan 35-04 (Storage Box and MCP rows and the SMB mount on Linux): `TestE2E/LHOST-10` fails with "the cifs module of the running kernel is not installed; reboot after the kernel update", because the machine runs kernel 7.3.8 while only the 7.3.9 modules are installed.
  - Needed: the user reboots the machine; then the phase resumes, runs `task e2e -- -v -run 'TestE2E/LHOST-10$'`, and on green merges `wcc/phase-35` into `wcc/milestone-2` and closes phase 35.

