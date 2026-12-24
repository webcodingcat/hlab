# BACKLOG

A parking lot: work worth a plan that no phase asked for. Nothing here
is scheduled by itself; `/wcc:project` takes chosen items into a backlog
phase. Every item states what goes wrong for whom and has a severity:
`security`, `data`, `bug`, `later` (a named later phase needs it) or
`minor` (a cosmetic finding the user wants to keep). Cleanups, rare cases
and taste do not go here; a finding that needs a change to REQUIREMENTS.md,
SPEC.md or ARCHITECTURE.md goes to "Open decisions" in STATUS.md. Items worked off or dropped
are deleted.

- [ ] minor: e2e storage box rows: in a full `task e2e` run `SBOX-04/smb` and `SBOX-12/smb` waited 5 min on 423 locked for the shared box while SBOX-14 held it (5m31s); alone they pass; the shared box serialises them and the 5-minute wait is too short under full load (source: phase 16)
- [ ] later: discard on Linux (phase 33, LLIFE-03/04): `internal/discard` removes all of `<data>/vms`, which on Linux also holds the appliance's and storage VM's definitions, so discarding an incompatible state recreates the appliance although discard promises it stays (the storage data disk is kept) (source: phase 32 32-12 review)
- [ ] later: Ubuntu 24.04 and Linux Mint 22 with their own QEMU 8.2: `apt` refuses the package there, because saving the server state needs QEMU 9.0; users of these systems need a second, plain way to save the state and a place to check it; taken up when users ask (source: decisions/linux-releases.md)
- [ ] later: platform/qemu: QEMU 11.1 logs `-mon` as deprecated; when a QEMU release removes it, the cloud no longer starts on rolling-release hosts such as Arch, so the monitor form should follow the QEMU version that phase 40's start check reads (source: 39 39-04 fix)
- [ ] bug: Linux network/DNS: on a host in resolver mode `networkmanager` whose DNS server is `10.0.2.3` (QEMU user networking, VirtualBox NAT), names outside hlab stop resolving while the cloud runs, because the appliance forwards them back to hlab; hosts in Hyper-V or in mode `resolved` are not affected (source: phase 41 research, E161)
- [ ] bug: image downloads: when the server closes the connection in the middle of a download ("unexpected EOF"), `hlab cloud start` fails and the user has to start it again and download from the beginning, because only a refused request is retried, not an interrupted download; seen once in the Ubuntu package test (DEB-02, cloud.debian.org, 2026-12-19) (source: F3 close)
- [ ] minor: docs/development/building-from-source.md: the guide works on Debian 13 but leaves four things out: commands for Go and Node.js (only the versions are named; setup.md has them), how to get the source (`git` is not on a fresh Debian), that `hlabd uninstall-cleanup`, deleting the files and the reloads in "Remove" need root (without it the cleanup exits 1 with a list of permission errors), and that the empty folders `/usr/lib/hlab`, `/usr/share/hlab` and `/usr/share/hlab/catalog` stay after deleting the files (source: feedback, DOC-13 check 2026-12-24)
