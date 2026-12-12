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
- [ ] minor: e2e client rows (seen again in the phase 30 full run, CLI-02/load_balancers 423 locked on hcloud_load_balancer_network, three single reruns green): under full load `CLI-03/servers` (Ansible "server stopped") and `CLI-02/load_balancers` (OpenTofu create) each failed once with `locked` from a still running action and passed alone; the clients do not retry `locked` as Hetzner clients expect from the real API, or hlab holds the lock longer under load (source: phase 16)
- [ ] data: cloud stop on Linux: servers are saved one after another without an overall limit below the unit's stop limit of 15 minutes, so a user with many large servers or a slow disk loses the running state of the servers not saved yet, as in a power cut (source: phase 32 32-05 review)
