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
- [ ] minor: e2e client rows (seen again in the phase 30 full run, CLI-02/load_balancers 423 locked on hcloud_load_balancer_network, three single reruns green): under full load `CLI-03/servers` (Ansible "server stopped") and `CLI-02/load_balancers` (OpenTofu create) each failed once with `locked` from a still running action and passed alone; the clients do not retry `locked` as Hetzner clients expect from the real API, or hlab holds the lock longer under load; seen again in the Windows run after phase 31 (2026-12-15, CLI-02/load_balancers): `attach_to_network` refuses while service and target actions of the same load balancer run, these took 15 to 31 s under load, and OpenTofu gave up after five tries in 15 s; the repeat with less load passed (source: phase 16)
- [ ] bug: the automatic daily backup locks its server without the user having started anything: the hourly job starts `create_image`, and until it ends a command such as power on is refused with 423 `locked` and has to be repeated; most likely cause of the failed `CLI-03/servers` (Ansible "server started") in the Windows run after phase 31, where the job was due in the second between power off and power on (source: Windows run 2026-12-15)
- [ ] later: discard on Linux (phase 33, LLIFE-03/04): `internal/discard` removes all of `<data>/vms`, which on Linux also holds the appliance's and storage VM's definitions, so discarding an incompatible state recreates the appliance although discard promises it stays (the storage data disk is kept) (source: phase 32 32-12 review)
- [ ] bug: on Linux hlabd ends with exit status 1 at every stop, so systemd shows the service as "failed" after the cloud was turned off normally (77 of 77 stops of `hlabd-dev` on 2026-12-16, none "Deactivated successfully"); the stop itself completes and `status.json` says `stopped`; the error is in `hlabd.log` as "service ended", cause not yet known (source: check after phase 35)
