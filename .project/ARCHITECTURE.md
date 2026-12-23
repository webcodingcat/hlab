# ARCHITECTURE: hlab

## Overview

hlab consists of a Windows service `hlabd` (Go, runs as SYSTEM only while the
cloud runs), a management command `hlab` (Go), a tray program `hlab-tray`
(Go, Wails v3, Svelte), an appliance VM (Debian 13) running the Go program
`hlab-agent`, and an installer. `hlabd` serves the Hetzner API, keeps the
state in SQLite, drives Hyper-V and the host network through a platform
interface, and pushes the complete network configuration (routes,
firewalls, load balancers, DNS, metadata) to `hlab-agent` as one declarative
document. Every guest packet passes the appliance. Storage Boxes live in a
second VM, the storage VM, which runs `hlab-agent` in role `storage`. `hlab` and `hlab-tray`
talk to `hlabd` through a named pipe; when the cloud is stopped they only
read and write the settings file.

```
 host (Windows)                                     appliance VM (Debian 13)
 +----------------------------+                     +---------------------------+
 | hlab-tray --+              |   pipe \\.\pipe\hlab | hlab-agent                |
 | hlab (CLI) -+--> hlabd ----+---- HTTP (transit) -->|  netconf (routes, VRFs)  |
 |                 |  api     |                     |  nftables (fw, isolation) |
 |                 |  store   |                     |  haproxy per LB (netns)   |
 |                 |  platform|---Hyper-V----+      |  dns  metadata  api-proxy |
 |                 |  hostnet |              |      |  worker (images, mkfs)    |
 +----------------------------+              |      +-------------+-------------+
                                             v                    | vSwitch "hlab"
                                     guest VMs (cidata ISO) <-----+ (port ACLs)
```

## Profiles

Every binary is built for one profile, set at link time
(`internal/profile`, `-X ...profile.Name=release|dev`): `task build` builds
`dev`, the release build `release`. The profile gives every name that could
collide on one machine; this document writes the `release` names.

| | `release` | `dev` |
|---|---|---|
| Service | `hlab` | `hlab-dev` |
| Management pipe | `\\.\pipe\hlab` | `\\.\pipe\hlab-dev` |
| Data folder (`%ProgramData%\...`) | `hlab` | `hlab-dev` |
| Shipped catalogs | `%ProgramFiles%\hlab\catalog` | `catalog\` of the working copy (next to `bin\`) |
| Switch, VM name prefix, NAT name, NRPT comment, firewall rule group | `hlab` | `hlab-dev` |

Both profiles use the same public range default, addresses and
`api.hetzner.internal`, so only one cloud runs at a time: at start,
`hostnet.Check` reports `other_instance_running` (fatal) when the service of
the other profile runs. Both may be installed side by side.

## Components

### hlabd (Windows service)

- Purpose: the cloud. Runs as `LocalSystem`, start type manual, service name
  `hlab`, started and stopped only by `hlab-tray` or `hlab cloud start|stop`
  through the SCM.
- Interface:
  - Hetzner API on `198.19.0.2:8780` (transit address, see "Network"),
    reached by clients as `http://api.hetzner.internal/v1` through the
    agent's API proxy; the Hetzner API (Storage Boxes) on the same
    listener under `/hetzner/v1`, reached as `http://api.hetzner.internal/hetzner/v1`, with
    the same tokens and middleware.
  - Server console on `198.19.0.2:8781` (TLS with a certificate of the
    hlab CA for `console.hetzner.internal`, WebSocket, RFB inside), reached
    as `wss://console.hetzner.internal/...` through the agent's TCP
    forward on `198.19.0.1:443`; see "Server console".
  - Management API: HTTP over the named pipe `\\.\pipe\hlab` (ACL: SYSTEM,
    Administrators, Interactive Users `IU`), see "Management API".
  - `hlabd install [--dev]` and `hlabd uninstall-cleanup [--keep-data]`:
    the one place that registers the service with its security descriptor
    (`IU`: query, start, stop; never change-config), creates
    `%ProgramData%\hlab` with its ACLs, and removes everything again. Used by
    the installer's custom actions and by `scripts/dev-setup.ps1`.
  - Further commands for the installer's custom actions:
    `hlabd check-prerequisites [--ui]` (exit 1 with the list on stdout and in
    `%TEMP%\hlab-setup-prerequisites.log`, a message box with `--ui`),
    `hlabd stop-service` (before an upgrade replaces files) and
    `hlabd remove-user-data` (as the uninstalling user: `%AppData%\hlab-tray.exe`
    and `%LocalAppData%\hlab`).
  - Files, see "Files and formats".
- Depends on: store, resources, actions, platform, hostnet, agent client,
  images, ca.

Inside `hlabd` (Go packages under `internal/`):

#### api

- Purpose: HTTP layer shared by all resource types.
- Interface: `api.Router` mounts every registered `resource.Module`.
  Middleware, in order: request log, token auth (`Authorization: Bearer`,
  SHA-256 hash lookup, sets `Project` and `ReadOnly` in the context),
  faults (`faults.Middleware`, phase 25: Hetzner's `RateLimit-*` headers on
  every response, the project's `rate_limit` and `api_error` faults; only
  for requests authenticated by a token: token auth marks them in the
  context (`api.ByToken(ctx)`), the management API's project proxy sets
  the project without that mark and is never affected; the router takes
  it as the optional `api.Deps.Faults func(http.Handler) http.Handler`,
  set by the cloud to `(*faults.Manager).Middleware`, and sets default
  `RateLimit-*` headers on every request under a prefix before auth;
  `(*api.Router).Resources()` lists the mounted modules' types), JSON decoding (`json_error`), read-only guard
  (`token_readonly` for every non-GET), handler. Shared helpers: `api.ListRequest(w, req, key, items,
  ListOptions[T])` filters by `name` and `label_selector`, sorts by the
  endpoint's keys and pages (`page`, `per_page` 25 by default, at most 50;
  a page beyond the last is empty with `next_page` null) and writes
  `meta.pagination`; `api.ListAllRequest` filters and sorts the same way
  without paging or `meta` (storage box subaccounts); modules reach store and action manager through
  `api.StoreFrom(ctx)`/`api.ActionsFrom(ctx)`; `api.Error(code, message,
  details)` writes Hetzner's error object with the status from
  `api.Status(code)`, the one table of HTTP statuses (taken from the error
  table of the frozen OpenAPI description); `api.Fail(w, err)` maps errors
  (`actions.ErrLocked`, `actions.ErrProtected`, ...) to it;
  `api.FieldError` (an optional `Status` overrides the code's status for
  one call, e.g. 422 `source_port_already_used` on update_service),
  `api.CheckLabels`. Package `internal/labels`:
  `labels.Validate`, `labels.Selector` (parser and matcher for all Hetzner
  operators).
- Depends on: store, resource, actions.

#### resource (one module per resource type)

- Purpose: one Go package per Hetzner resource type under
  `internal/resources/<type>` (servers, server_types, images, isos,
  locations, datacenters, ssh_keys, primary_ips, floating_ips, networks,
  firewalls, load_balancers, load_balancer_types, certificates, volumes,
  placement_groups, zones, pricing, actions; under `/hetzner/v1`:
  storage_boxes with subaccounts and snapshots, storage_box_types, and
  their actions; these actions live in the one action store, so their IDs
  are unique across both APIs and `GET /v1/actions?id=` and
  `GET /v1/actions/{id}` of the Cloud API return them too, which hcloud and
  the provider poll (E12, E13)). `internal/resources/storageboxes` stores
  boxes under kind `storage_boxes` (`Record`: the API object plus `_hlab`
  with `n`, `next_sub`, `ssh_keys`, `hashes {crypt, nt}`) and subaccounts
  under `storage_box_subaccounts` (`SubaccountRecord` with `_hlab.hashes`)
  and snapshots under `storage_box_snapshots` (`SnapshotRecord`: the API
  object plus `_hlab.creating` for an unconfirmed create); a box with a
  snapshot plan keeps `_hlab.plan_checked`, the last minute the plan job
  checked;
  every box and subaccount action locks the box, except deleting a
  subaccount or a snapshot, which never answers `locked` for the box and
  queues behind its running actions (`StartQueued`), so the storage VM
  still works on one box one job at a time; every action runs the hook
  `Deps.Apply`, nil until the storage VM (phase 19) sets it; subaccount
  actions reference `storage_box` and `storage_box_subaccount`. A new resource type is a new
  package plus one line in `Cloud.modules()` (`internal/cloud`); the core
  does not change.
- Interface:

  ```go
  type Module interface {
      Type() string                     // "servers"
      Routes(r resource.Registrar)      // registers its endpoints and actions (Handle(pattern, handler), ServeMux patterns under /v1; storage box modules under /hetzner/v1)
  }
  // optional interfaces, detected by type assertion:
  type Deleter interface {              // modules whose resources need work to delete (project deletion)
      Delete(ctx context.Context, id int64) error
  }
  type Reconciler interface {           // modules owning real resources
      Deleter
      Reconcile(ctx context.Context, id int64) error   // make reality match state
  }
  type Scheduled interface {            // modules with time-driven jobs (status watch, sampling)
      Jobs() []scheduler.Job
  }
  // servers implement Reconciler and Scheduled (phase 03).
  type NetContributor interface {       // modules contributing to the agent document
      Contribute(tx store.Tx, doc *agentapi.Config) error
  }
  type ActionUser interface {           // modules starting actions outside a handler (daily backups); Mount calls it before Routes
      UseActions(m *actions.Manager)
  }
  type Recoverer interface {            // modules with records to repair at cloud start (images, volumes: half-made records; load_balancers: PTR entries on the pre-Q14 formal IPv6 and pending state left by a stop; firewalls, zones: pending state left by a stop; networks: earlier state left by an interrupted network action; volumes: pending attach left by a stop; floating_ips: pending assign; primary_ips: missing records and the earlier state, including the seed, left by an interrupted assign; servers: paused VMs and disk limits left by faults; volumes: also disks a fault removed)
      Recover(ctx context.Context) error // cloud start calls it before the API serves and before the first scheduled job run
  }
  type Prefixed interface {             // modules served under another prefix than /v1 (storage box modules: api.HetznerPrefix "/hetzner/v1"); APIRoutes reports their full paths
      Prefix() string
  }
  type Lifecycle interface {            // modules whose VMs follow the cloud's stop and start (servers)
      Halt(ctx context.Context, behaviour string, hostShutdown bool) error // at stop, after API and jobs, before the appliance; nothing at a host shutdown
      Restore(ctx context.Context, behaviour string) error // at start after the first PushAgent, before the management API and jobs (the Hetzner API already serves): stop action on Off/Saved VMs, resume or power on servers recorded running
  }
  ```

  Handlers validate input, write the desired state in one transaction,
  create an action and enqueue the work; they never call Hyper-V directly.
  A module owning real resources implements `Reconciler` and does the
  platform work itself: it receives `platform.Platform`, the image store,
  a function that pushes the agent document and the settings it reads
  through its `Deps`. `Reconcile` is idempotent (it does only the
  difference between state and platform), so it can run again after an
  aborted action; cloud start does not call it. At cloud start, after the
  action manager has marked interrupted actions `error`, each `Recoverer`
  removes the records those actions left `creating` with their partial
  files (primary_ips instead creates the missing primary IP records of
  servers from before phase 05, idempotently, decision Q2 of phase 05),
  before the API serves and before the first run of the backup job
  (decision Q6). Power actions, rebuild and
  change type stay actions inside the module. `internal/cloud` only wires
  the modules and calls these interfaces; it holds no logic of a resource
  type (decisions/resource-reconciler.md).
- Depends on: api, store, actions, platform and images (through the
  action worker and the module's `Deps`), agentapi.

#### store

- Purpose: the persistent state, one SQLite file.
- Interface: `store.Open(path) (*Store, error)`; `Store.Tx(func(tx Tx) error)`;
  generic typed access `store.Get[T](tx, kind, projectID, id)`,
  `store.List[T](tx, kind, projectID)`, `store.Put[T](tx, Meta, doc)`,
  `store.Delete(tx, kind, projectID, id)` (projectID 0 = no project),
  `store.ListAll[T](tx, kind)` for hlabd internals only, `store.NextID(tx, kind)`,
  `store.NameTaken(tx, kind, projectID, name, exceptID)` (unique names per
  project and kind), `store.IDs(tx, kind, projectID)`, `store.ProjectActions(tx, projectID)`,
  kv, projects, tokens and actions access.
- Schema (version 1, see "Data schema").
- Depends on: nothing.

#### actions

- Purpose: Hetzner actions, resource locks and the work queue.
- Interface: `actions.Start(tx, projectID int64, command string, resources []Ref) (*Action,
  error)` returns `locked` if a referenced resource has a running action
  that locks it; `Manager.StartAll(tx, projectID, lock []Ref, specs []Spec)
  ([]*Action, error)` checks locks once, only on `lock`, and starts one
  action per `Spec{Command, Resources}` without the batch locking itself;
  `Manager.StartQueued(tx, projectID, command, resources, refuse []Ref)
  (*Action, error)` returns `locked` only for the `refuse` refs and lets the
  action queue behind the others (the queuing actions are listed in
  `api.Deviations()`);
  `Manager.StartAside(tx, projectID, command, resources, refuse []Ref)
  (*Action, error)` returns `locked` only while a running action holds a
  `refuse` ref as its own (Start: all its resources, StartAll: its lock
  refs, StartQueued and StartAside: their refuse refs) and waits behind
  actions that merely queue on it;
  `Manager.StartBackground(tx, projectID, command, resources []Ref)
  (*Action, error)` starts work nobody asked for (the daily backup): once
  running it makes no lock check answer `locked`, but later actions on its
  resources still wait for it in `Run`; what each action holds is kept in
  memory only;
  `actions.Run(id, func(ctx, progress func(int)) error)` first waits,
  without holding a worker, until every running action with a lower ID that
  shares a ref has finished (also for actions from `Start` and `StartAll`),
  then runs the work in a worker pool (storage box actions have one of their
  own, because they wait for the one storage VM and must not hold up the
  others) and sets `success` or `error` with
  Hetzner's error object; a queued action shows as `running`.
  `Manager.Succeed(tx, acts)` marks actions created in the same transaction
  `success` at once, without `Run` (an action with nothing to do, such as
  the rules of a firewall applied to nothing). Actions survive a stop: running actions are marked `error`
  with code `server_error` at the next start. `Manager.ListFor(projectID, refType, resourceID)` lists
  the actions of one resource (or of a resource type) for the generic
  action endpoints; `ErrProtected` is returned for an action refused by
  `change_protection`. `Manager.WaitIdle(ctx, projectID)` waits until a project
  has no running action (project deletion waits for it before deleting).
- Depends on: store.

#### platform (interface) and platform/hyperv

- Purpose: everything about VMs and disks that depends on the hypervisor.
  `platform/hyperv` is the only package that knows Hyper-V,
  `platform/qemu` the only one that knows QEMU ("Linux host" below); both
  implement the same interface.
- Interface:

  ```go
  type Platform interface {
      EnsureSwitch(ctx, spec SwitchSpec) error
      DeleteSwitch(ctx, name string) error         // exact name; a missing switch is no error; retries after removing the host adapter
      CreateVM(ctx, spec VMSpec) error            // name "hlab-<kind>-<id>", Gen2, Secure Boot template from spec
      SetVM(ctx, name string, spec VMSpec) error  // cpu, ram (stopped only)
      SetStopAction(ctx, name string, a StopAction) error // Off and Saved VMs; a change on a Running VM gives Error{Kind: InvalidState}
      VMs(ctx, prefix string) ([]string, error)   // names of all VMs starting with prefix
      DeleteVM(ctx, name string) error
      Power(ctx, name string, op PowerOp) error   // Start, Stop(hard), Shutdown and Reboot (Shutdown integration service; Reboot falls back to shutdown, wait for off, start), Reset, Save
      State(ctx, name string) (VMState, error)
      AttachNIC(ctx, vm string, nic NICSpec) error // MAC, segment (public PVLAN, private VLAN or trunk), MAC deny-list; hot-add on a running VM
      DetachNIC(ctx, vm, mac string) error         // hot-remove on a running VM
      SetNICDeny(ctx, vm, mac string, deny []net.HardwareAddr) error // replace the MAC deny-list of an adapter, running or not
      CreateDisk(ctx, path string, sizeBytes int64, from string, page83 [16]byte) error // thin VHDX, optional copy of base
      CreateChildDisk(ctx, path, parent string) error // differencing VHDX on parent, new disk identifier
      ResizeDisk(ctx, path string, sizeBytes int64) error
      CompactDisk(ctx, path string) error // Optimize-VHD -Mode Full on a detached disk (storage data disk at cloud stop)
      AttachDisk(ctx, vm, path string, lun int) error   // hot-add on SCSI controller 0
      DetachDisk(ctx, vm, path string) error
      SetDVD(ctx, vm string, slot int, iso string) error // DVD drives on SCSI controller 1: slot 0 cidata, slot 1 user ISO; "" ejects and returns once the drive is empty
      SetBootOrder(ctx, vm string, order []BootDevice) error
      SetDiskIOPS(ctx, vm, path string, max int) error  // Hyper-V MaximumIOPS of the attached disk, live; 0 removes the limit; path "" sets every drive of the VM (phase 26)
      Snapshot(ctx, vm, diskPath, target string) error  // crash-consistent copy of a running or stopped disk
      MetricsAll(ctx, vms []string) (map[string]Sample, error) // cpu %, disk bytes, net bytes; one counter read for all VMs; VMs not on the host are left out
      HostResources(ctx) (Resources, error)              // RAM, logical cores, free disk in data folder
  }

  type SwitchSpec struct { Name string; PVLANPrimary, PVLANSecondary int } // internal switch; host adapter isolated
  type VMSpec struct {
      Name        string // "hlab-server-<id>", "hlab-appliance", "hlab-storage"
      CPUs        int
      MemoryMB    int64  // static, or with DynamicMemory the startup and maximum
      DynamicMemory bool // Hyper-V dynamic memory, minimum platform.DynamicMemoryMinMB (512); the storage VM uses it with 2048
      Folder      string // VM configuration folder in the data folder
      StopAction  StopAction // StopSave | StopShutdown
  }
  type PowerOp int   // PowerStart, PowerStop (hard), PowerShutdown, PowerReboot, PowerReset, PowerSave, PowerShutdownRetry (shutdown that asks a still booting guest again, user API only), PowerPause, PowerResume (Suspend-VM/Resume-VM, phase 26)
  type StopAction int
  type VMState int   // StateOff, StateStarting, StateRunning, StateStopping, StateSaved, StatePaused, StateOther
  type Segment struct { PublicPVLAN, Promiscuous, Trunk bool; VLAN int } // public: PVLAN isolated port (Promiscuous: the appliance's port); private: access VLAN 2..4092; Trunk: the appliance's adapter for all VLANs 2..4092
  type NICSpec struct {
      MAC     net.HardwareAddr
      Segment Segment
      DenyMACs []net.HardwareAddr // other members of the same private network
  }
  type BootDevice struct { Kind string; Slot int } // Kind "disk" (Slot = LUN) or "dvd" (Slot = 0|1)
  type Sample struct { Time time.Time; CPUPercent float64; DiskReadBytes, DiskWriteBytes, DiskReadOps, DiskWriteOps, NetRxBytes, NetTxBytes, NetRxPackets, NetTxPackets uint64 } // counters cumulative; disks summed over the VM's hard disks; zero while the VM is not running
  type Resources struct { MemoryMB, FreeMemoryMB int64; LogicalCPUs int; FreeDiskBytes int64 }
  ```

  Errors are `platform.Error{Kind, Op, Err}` with Kind `NotFound`,
  `InvalidState`, `NoResources`, `Failed`; the action worker maps them to
  Hetzner codes. `SegmentFor(location string, networkID int64) Segment` is
  the one place deciding the public segment of an adapter
  (`decisions/locations.md`): public adapters always the public PVLAN.
  Private adapters get `Segment{VLAN}` with the network's VLAN, which the
  servers module takes from the server record (`Internal.Networks`).
- Implementation: one long-running Windows PowerShell 5.1 process per
  hlabd, fed commands on stdin and answering JSON (`ConvertTo-Json`) on
  stdout, serialized by a mutex; restarted if it dies. VHDX files whose
  Page 83 identifier matters (volumes) are created through the
  `CreateVirtualDisk` API (`UniqueId`) via `github.com/Microsoft/go-winio/vhd`.
  Every disk copied or differenced from a base gets a new identifier
  (`Set-VHD -ResetDiskIdentifier`), since copies inherit the parent's.
  VMs are created Gen2, Secure Boot template
  `MicrosoftUEFICertificateAuthority`, static memory, automatic
  checkpoints off, checkpoint type Standard, `AutomaticStartAction Nothing`, `AutomaticStopAction`
  matching `stop_behaviour` (Save or ShutDown). The code never parses
  PowerShell text (messages and names are localized); it uses IDs, enums
  and JSON (Shutdown integration service ID
  `9F8233AC-BE49-4C79-8EE3-E7E1985B2077`).
- Depends on: Hyper-V PowerShell module.

#### hostnet (interface) and hostnet/windows

- Purpose: everything on the Windows host outside Hyper-V: host IP on the
  hlab adapter, routes, IP forwarding, outbound NAT, NRPT rules, WSL2
  detection and its forwarding, collision check, CA trust store.
- Interface:

  ```go
  type HostNet interface {
      Check(ctx, cfg Config) []Problem      // range collision, WSL mode, dnsTunneling
      Up(ctx, cfg Config) error             // adapter IP, route, forwarding, NAT, base NRPT rules
      SetZones(ctx, zones []string) error   // exactly one NRPT rule per zone, idempotent
      Down(ctx) error                        // removes everything Up and SetZones added
      DNSServers(ctx) ([]netip.Addr, error) // host DNS servers for the agent's Upstream
      WatchWSL(ctx, onChange func(WSLInfo)) // re-applies forwarding when WSL creates its adapter
      TrustCA(ctx, pem []byte, on bool) error // Windows store and WSL2 distros
  }

  type Config struct {
      PublicRange   netip.Prefix   // from settings
      HostAddr      netip.Prefix   // 198.19.0.2/30
      ApplianceAddr netip.Addr     // 198.19.0.1
      SwitchName    string         // "hlab"
      BaseZones     []string       // "hetzner.internal", reverse zones of PublicRange
      Agent         netip.AddrPort // the agent's management address (Linux firewall probe)
  }
  type Problem struct {
      Code    string // "range_collision", "winnat_exists", "other_instance_running", "wsl_mirrored", "wsl_virtioproxy" (also consomme), "wsl_mode_unsupported" (bridged, none), "wsl_dns_tunneling_off", "hyperv_missing"
      Message string // English, shown as is
      Fatal   bool   // true: the cloud does not start
  }
  // Returned (wrapped) by Up for a problem found after Check; cloud.Start
  // shows it like a fatal Check problem (status refused). Linux only so far.
  type ProblemError struct { Problem Problem }
  type WSLInfo struct { Present bool; Mode string; DNSTunneling bool; AdapterAlias string; Subnet netip.Prefix }
  ```

  Every object hostnet creates is tagged (NRPT rule `Comment` = `hlab`, NAT
  name `hlab`, firewall rule group `hlab`, route via the hlab adapter) so
  `Down` and the uninstaller find all of them without the state file.
  Before changing a host setting it does not own (IPv4 forwarding on the
  WSL and hlab adapters), hostnet writes the previous value to
  `<data folder root>\hostnet-restore.json`; `Up`, `Down` and
  `hlabd uninstall-cleanup` first restore what that file records and then
  delete it, so a crash leaves nothing changed after the next start.
  `DNSServers` returns the host's DNS servers (those of adapters with a
  default route, without the hlab, WSL and loopback adapters) for the agent
  document.
- Uninstall helpers on the concrete `hostnet/windows.HostNet` (used by
  `internal/uninstall`, not part of the interface): `Restore(ctx)` (the
  restore file above), `RemoveRootTrust(pem) (had bool, err)` (LocalMachine\Root
  by thumbprint, a missing CA is no error), `RemoveWSLTrust(ctx, pem)` (one
  pass over the interactive user's distros, returns each failed distro by
  name, `ErrNoConsoleUser` when there is no interactive user).
- Interactive user: the user signed in at the console; when nobody is,
  the user of the single active Remote Desktop session (vmconnect's
  enhanced session is one). With several active Remote Desktop sessions
  and nobody at the console there is none. `TrustCA`, `RemoveWSLTrust` and
  the `.wslconfig` reading all use this user (Q28).
- Depends on: Windows networking (see SPEC.md).

#### uninstall and prereq

- Purpose: `internal/uninstall` is the order `hlabd uninstall-cleanup` runs:
  service (with the stop override, see "Cloud start and stop"), forwarding
  restore, CA trust (thumbprint read from `ca.pem` before files go), host
  network, VMs `<tag>-server-<digits>`, `<tag>-appliance` and `<tag>-storage` by exact name,
  switch `<tag>`, files. Missing objects are no error; an existing object
  that cannot be removed fails the run after all other steps, naming it; WSL
  failures are notes. `internal/prereq` turns detected machine facts
  (`prereq.Facts`, read by `sysint/windows.Prerequisites`) into the ordered
  list of what is missing (`prereq.Missing`).
  On Linux `uninstall.RunLinux(ctx, LinuxOptions)` runs the order in
  "sysint/linux" and returns the data folder; `uninstall.DeleteCommand`
  builds the printed delete command.
- Depends on: platform, hostnet/windows, sysint/windows, settings.

#### faults (phase 25)

- Purpose: deliberate fault injection (`decisions/fault-injection.md`).
- Interface: `faults.Manager` holds the active faults in memory, one
  sequence of IDs per cloud run, with a timer per fault with a duration.
  `Create(ctx, project, Spec) (Fault, error)`, `List(project string)` ("" for
  all), `Count()` (active faults of all projects), `End(ctx, project string, id int64)`, `EndProject(ctx, project)`,
  `EndAll(ctx)`, `EndTarget(ctx, project, targetType string, id int64)` (called
  by the modules when a target is deleted or an API action ends a fault,
  see below; deleting a project ends its faults first). Ending a fault
  undoes its effect before it leaves the list.
  `Active(project, kind, targetType string, id int64) bool` (the servers
  module's crash block) and `EndKind(ctx, project, kind, targetType string,
  id int64)` (ends one kind on one target, e.g. a freeze before a power
  action). `Effects(ServerInjector, VolumeInjector) map[string]Effect`
  builds the effects of the server and disk kinds; the cloud passes them in
  `Options.Effects`.
  `Spec{Kind, Target{Type, ID, From, To}, Params, Seed *uint64, Duration}`
  with the kinds and parameters of "Fault object" in "Management API".
  At most one fault per kind and target (`conflict`).
- Types:

  ```go
  type Fault struct {
      ID       int64
      Project  string
      Kind     string            // see "Fault object"
      Target   *Target           // nil for api_error and rate_limit
      Params   map[string]any    // validated per kind, JSON as in "Fault object"
      Seed     *uint64
      Created  time.Time
      Ends     *time.Time
  }
  type Target struct { Type string; ID int64; From, To string } // Type "server" | "volume" | "storage_box" | "locations"
  type ServerInjector interface { // servers module
      Crash(ctx context.Context, project string, id int64) error
      Freeze(ctx context.Context, project string, id int64) error
      Thaw(ctx context.Context, project string, id int64) error           // resumes only a Paused VM
      SetSystemDiskIOPS(ctx context.Context, project string, id int64, max int) error // 0 removes
  }
  type VolumeInjector interface { // volumes module
      Remove(ctx context.Context, project string, id int64) error
      Restore(ctx context.Context, project string, id int64) error
      SetIOPS(ctx context.Context, project string, id int64, max int) error
  }
  ```

- Effects, each through the component that owns the resource (no module
  logic in `faults`):
  - `api_error`, `rate_limit`: `faults.Middleware` in the `api` chain.
    `api_error` draws from a PRNG seeded with the fault's seed
    (`math/rand/v2` PCG), one draw per matching request in arrival order,
    and answers `api.Error(code, ...)` with `api.Status(code)`; reads are
    GET and HEAD. `rate_limit` is a token bucket of N per project,
    refilled by N/3600 per second; without it every response carries
    Hetzner's default (3600, refill 1/s) as headers without ever refusing.
  - `server_crash`, `server_freeze`, `disk_slow` on a server: the servers
    module implements `faults.ServerInjector` (`Crash`, `Freeze`, `Thaw`,
    `SetSystemDiskIOPS`); crash runs `PowerStop` and records status `off`;
    while a crash fault is active, every action that would run the VM
    (poweron, reboot, reset, rebuild, and a change_type or rescue that
    would start it) ends with `server_error` ("the server's host failed (injected
    fault)"); every power action on a frozen server ends the freeze fault
    first, then runs; `PowerResume` acts only on a VM in state Paused and is a
    no-op otherwise (a hard stop or save works on a paused VM, E26).
    `disk_slow` sets Hyper-V `MaximumIOPS`, counted in I/Os of 8 KiB, live
    on the running VM (E27). Deleting the server ends its faults.
  - `volume_unavailable`, `disk_slow` on a volume: the volumes module
    implements `faults.VolumeInjector` (`Remove`, `Restore`, `SetIOPS`);
    `Remove` detaches the disk from the VM without changing the record,
    `Restore` attaches it again at its LUN through hlabd (removing a disk
    drops the VM's access entry on the VHDX, so only hlabd as LocalSystem
    can attach it again; E28). The guest finds it again under
    `/dev/disk/by-id/scsi-0HC_Volume_<id>`; an idle automount volume is
    mounted again by its udev rule, otherwise the user remounts it. Detach, resize and delete of
    the volume and delete of its server end the volume's faults first.
  - `network`, `latency`, `storage_box_unavailable`: entries of
    `agentapi.Config.Faults`, pushed with the agent document; the agent
    applies them (see "hlab-agent"). `faults.NewNetEffects(push)` returns
    one `Effect` for the three kinds (`Effects()`), keeps the active net
    faults (`Faults()`, sorted by ID) and pushes the document on Apply and
    Undo; a failed push takes the fault out again. Deleting the server or box ends them;
    a `latency` fault between locations follows the project's servers as
    they are created and deleted.
  - Cloud start: before the API serves, the servers module resumes every
    paused server VM and removes every IOPS limit of its drives
    (`SetDiskIOPS(vm, "", 0)`), and the volumes module attaches every
    attached volume's disk that is missing on its VM,
    so effects left by an abrupt end (Windows shutdown, crash of hlabd)
    are undone; the first agent document has no faults.
- Depends on: api, servers, volumes, storage boxes (target lookups and
  deletion hooks), agent document.

#### agent client

- Purpose: build the agent document and push it.
- Interface: `agentclient.Push(ctx, cfg agentapi.Config) error` (PUT, full
  document, monotonically increasing `generation`), `Status(ctx)` (applied
  generation, LB target health, LB metrics), `WaitReady(ctx)`,
  `Job(ctx, job agentapi.Job)` for worker jobs (from the phase that needs them). Every state change that touches the network triggers a
  rebuild of the full document from the store and a push; the agent is
  stateless across reboots.
- Depends on: agentapi, store, resource modules (`NetContributor`).

#### images

- Purpose: system images, ISOs, the rescue disk and the disk store.
- Interface: `images.Ensure(ctx, imageID) (basePath string, err error)`
  downloads on the host, verifies the checksum, converts once (qcow2 via
  `go-qcow2reader` or raw, to a fixed VHD by appending the footer, then to
  a dynamic VHDX through a `Convert` callback, on Hyper-V
  `hyperv.ConvertToDynamic`, outside the `Platform` interface) and caches; `images.EnsureISO(ctx,
  name)` (cached under the catalog name or the own ISO's `_hlab.name`; serves
  catalog and own ISOs, see `isos.custom.json`); `images.EnsureRescue(ctx)`. Snapshots, backups and system
  images live as VHDX files in the data folder. The same pipeline creates
  the appliance disk from the Debian 13 `generic` image. Checksum files
  are read in GNU (`hash  name`), BSD (`SHA256 (name) = hash`) and
  PGP clear-signed BSD format, skipping other lines; the HTTP client sends
  the User-Agent `hlab/<version>` and retries once on a transport error or a non-200 answer
  (E30, phase 29). Sources that prune old builds (Rocky, Alma, CentOS
  Stream, openSUSE) are given by their `latest` file and checksum file.
- Depends on: platform.

#### cidata

- Purpose: per-server NoCloud seed ISO (`meta-data`, `user-data`,
  `vendor-data`, `network-config` v2) written in Go (`go-diskfs`, ISO 9660
  with Rock Ridge, volume label `cidata`).
- Interface: `cidata.Build(Seed) ([]byte, error)` and `cidata.BuildFile(Seed,
  path)`; `Seed` carries instance ID, SSH keys, user-data,
  vendor-data, interfaces (MAC, addresses, gateway, routes, nameservers),
  extra files (the appliance's agent binary and secret) and `NoOnLink`, set
  by the servers module from the image's `os_flavor`. `network-config`: public adapter `/32` with on-link default route
  via `172.31.1.1`, nameservers `185.12.64.1` and `185.12.64.2`; one adapter
  per private network with its `/32` and a route to the network's range via
  the network gateway, like Hetzner. The route key `on-link` is written only
  for images that render with netplan (Ubuntu, Debian); for the others
  (`os_flavor` rocky, alma, centos, fedora, opensuse) it is left out, since
  their renderers ignore it and cloud-init's schema rejects it, which makes
  `cloud-init status` exit with 2 (E31, E45; phase 29); the rescue seed keeps it (Debian 13). `vendor-data` installs
  the guest hooks (see "Guest integration"). `meta-data` has the instance
  ID and public keys but no `local-hostname`: the hostname comes from vendor-data in the
  init stage, because Fedora's cloud-init sets a meta-data hostname in the
  local stage before D-Bus is up and then reports degraded (Q25, phase 29).
  cloud-init sets no placeholder name in the local stage; until the init
  stage the guest carries the image's own name (`ubuntu`, else `localhost`),
  and on NetworkManager images (EL, Fedora, openSUSE) NetworkManager sets
  `localhost.localdomain` and then the reverse-DNS name for a few seconds
  (E46). An empty user-data or vendor-data is written as
  `#cloud-config
{}
`, since newer cloud-init rejects an empty part and
  EL9's crashes on it (E46).
- Depends on: nothing.

#### scheduler

- Purpose: time-driven work while the cloud runs: daily backups (one per
  server per day, 7 kept), managed certificate renewal (30 days before
  expiry), LB metrics sampling, server metrics sampling.
- Interface: `scheduler.Clock` (`RealClock` in production, a fake in
  tests), `scheduler.Job{Name; Every; Run}` and `scheduler.Run`; the cloud
  runs the `Jobs()` of every module implementing `resource.Scheduled` after
  the API is up and cancels them first at stop. A job first runs one
  interval after start; runs of one job never overlap.
- Depends on: nothing (jobs bring their own dependencies).

#### ca

- Purpose: the hlab CA for managed certificates
  (`decisions/managed-certificates.md`).
- Interface: `ca.Open(dir, name, now)` (create or load), `ca.Issue(domains []string) (certPEM, keyPEM, error)`,
  `ca.Certificate() []byte`, `ca.RenewCRL()`, `ca.CRL() []byte`. Key at
  `%ProgramData%\hlab\ca\ca.key` with a protected DACL, SYSTEM only (Open
  repairs it); the empty CRL in `ca.crl`.

#### system integration (interface `sysint`, implementation `sysint/windows`)

- Purpose: everything about the host operating system that is not
  networking or the hypervisor, behind one interface; `sysint/linux` is
  the Linux implementation ("Linux host" below).
- Interface:

  ```go
  type Paths struct { Config, State, Logs, CA, Catalog, Programs string } // Windows: %ProgramData%\hlab\..., %ProgramFiles%\hlab
  type ServiceControl interface {           // used by hlab and hlab-tray
      Start(ctx context.Context, params ...string) error // minimal rights (E10)
      Stop(ctx context.Context) error
      State(ctx context.Context) (string, error)         // "stopped" | "starting" | "running" | "stopping"
  }
  type ServiceHost interface {              // used by hlabd
      Run(start func(ctx context.Context, params []string) error, stop func(ctx context.Context, reason StopReason) error) error
  }                                          // StopReason: StopRequested | StopHostShutdown
  type Installer interface {                // hlabd install
      Install(dev bool) error
  }
  // hlabd uninstall-cleanup runs internal/uninstall.Run, which stops and
  // removes the service through sysint/windows RemoveService(ctx, mode);
  // hlabd stop-service (before an upgrade) calls StopService(ctx). Both
  // wait up to 3 min for a START_PENDING service, stop it once it runs,
  // and otherwise end its process by the PID from its status before the
  // 200 s stop wait.
  // these two live in the implementation package (sysint/windows):
  func ListenManagement() (net.Listener, error) // Windows: \\.\pipe\hlab with ACL
  func DialManagement(ctx context.Context) (net.Conn, error)
  ```

  Windows: SCM with the descriptor from DECISIONS.md, preshutdown,
  named pipe via go-winio. Linux: see "Linux host".

### hlab (management command)

- Purpose: projects, tokens, cloud start and stop, status, catalog update
  for users and scripts.
- Interface (stable, scripts use it):

  ```
  hlab cloud start | stop | status
  hlab project create <display-name> | list | delete <name>   # create prints the derived name
  hlab token create --project <name> --name <name> [--read-only]   # prints the token once
  hlab token list --project <name> | revoke --project <name> <name>
  hlab catalog update [--hetzner-token-env <VAR>]
  hlab logs [--follow]
  hlab ca export <file>
  hlab ca trust on|off
  hlab fault create --project <name> <kind> [target and parameter flags] [--seed <n>] [--duration <d>]
  hlab fault list [--project <name>]
  hlab fault delete --project <name> <id> | --project <name> --all | --all
  hlab version
  hlab mcp                     # MCP server over stdio, started by an MCP client
  ```

  Output is human-readable; `--output json` gives JSON for every command.
  Exit code 0 on success, 1 on error, 2 on usage error. `cloud start|stop`
  use the service controller (see "System integration"); all other commands
  use the management API and fail with "the cloud is not running" while it
  is stopped, except `logs`, which then reads the log files, and `version`.
  `logs` uses `GET /mgmt/v1/logs[?follow=1]`: the last 1000 lines over the
  rotated files as NDJSON, with `follow` streamed until the client leaves.
- `cloud start` (LIFE-11): `ServiceControl.Start` returns once the service
  manager accepted the request, on both platforms; the command then shows
  the steps hlabd reports until the cloud runs or the start ends with an
  error. On a terminal a download's progress updates in place, otherwise
  each step is one line; with `--output json` the steps go to stderr and
  stdout holds one JSON object with the final state. Ctrl+C ends only the
  display. How hlabd hands over the steps is internal and only adds to what
  `status.json` and the management API hold.
- `catalog update`: the token comes from the environment variable named by
  `--hetzner-token-env`, else from a hidden prompt on a terminal; with
  neither, the command fails with exit code 2 and says how to pass it. It
  is sent once in `POST /mgmt/v1/catalog/update`; hlabd fetches the server
  types from `https://api.hetzner.cloud/v1` with it, writes the catalog and
  discards the token. No component stores or logs it, and no component of
  the product calls hcloud.
- Incompatible state (LIFE-08): hlabd refuses to start, writes the status
  file `%ProgramData%\hlab\status.json` (`{"state":"refused","problem":
  {"code":"state_incompatible","message":...}}`) and stops. `hlab cloud
  status` and the tray show the message; `hlab cloud start --discard-state`
  (tray: confirm dialog) passes the start parameter `discard-state`; hlabd
  then runs `hostnet.Down`, deletes the profile's server VMs, `disks`,
  `volumes`, `vms` and `images\image-*.vhdx` (`internal/discard`), renames
  `state.db` (with `-wal`/`-shm`) to `state.db.discarded-<time>` last and
  starts with an empty state. A higher `user_version` is reported as a
  state of a newer hlab version. The same refusal and discard apply to
  `public_range_changed` (assigned IPs outside a changed `public_range`).
- Status file `<data dir>\status.json`: `{"state":"starting"|"running"|"stopped"}`, `{"state":"stopped","error":...}` after a failed start, `{"state":"refused","problem":{"code","message","fatal"}}` after a refusal; during and after a start also `steps` (every step of the current start, in order) and while a download runs `download` (`name`, `done`, `total` in bytes); `hlab cloud status` reads it while the service is stopped.
- `mcp` (`decisions/mcp-server.md`): an MCP server over stdio for MCP
  clients such as Claude Code; stdout carries only protocol messages,
  diagnostics go to stderr. It stays up while the cloud is stopped and uses
  the same management client and service controller as the other
  commands. Tools (names and arguments are a stable interface):
  `cloud_status`, `cloud_start`, `cloud_stop` (both wait for `running` or
  `stopped` through the service state and the status file, at most about 5 minutes; a failed
  start or a refusal is a tool error), `project_create {display_name}`,
  `project_list` (with `resources_by_type`), `project_delete {name}`
  (waits for its action), `token_create {project, name, read_only}` (the
  value once), `token_list {project}`, `token_revoke {project, name}`,
  `logs {lines}` (default 200, 1 to 1000, otherwise a tool error; from the
  log files while the cloud is stopped), `ca_export` (PEM text), `ca_trust {on}`, `version`,
  and (phase 25) `fault_create {project, kind, target, params, seed, duration}`
  with the fields of the fault object, `fault_list {project}` (project
  optional: all projects), `fault_delete {project, id, all}` (`id`, or
  `all` for the project, or `all` without project for every fault).
  Results are JSON as with `--output json`; errors are MCP tool errors
  with the message `hlab` prints, "the cloud is not running" while it is
  stopped. There is no tool for `--discard-state` or `catalog update`.
  `hlab mcp` takes no `--output`.
- Depends on: management API.

### hlab-tray (tray program)

- Purpose: tray icon and console window like Docker Desktop.
- Server console window (phase 23): a second Wails window with noVNC;
  a fourth Wails service `bridge.Console` with
  `Open(wssURL) (localURL string)` starts a loopback
  WebSocket proxy `ws://127.0.0.1:<port>/<random>` to the `wss_url` that
  checks the certificate against the hlab CA itself (`GET /ca.pem`) and
  accepts the tray's origin `bridge.ConsoleOrigin` (per platform, scheme
  included, see "Tray on Linux") plus the patterns in `ConsoleDeps.Origins`
  (the e2e server build's `127.0.0.1:<port>`), so the window works while
  the system does not trust the CA (E22). The window loads noVNC with a dynamic
  `import()`. Another Wails service `Windows` in `cmd/hlab-tray` with
  `OpenConsole(project string, id int64, name string) error` opens the
  window "Console: <name>" at the route
  `#/server-console/<project>/<id>` (outside `views.json`, no shell) or
  brings the open one of that server to the front; it keeps its own
  window map under a mutex, cleared when a window closes (E24).
  `Windows.ClipboardText() (string, error)` reads the desktop clipboard in
  Go for "Paste text" ("" when it holds no text), because the webviews
  refuse or prompt for `navigator.clipboard` (E123, E124).
  `Windows.TrayNotice() string` gives the main window the notice for a
  desktop without tray icons ("" when the icon is shown; see "Tray on
  Linux"); on Windows and in the e2e server build it is always "".
- Interface: Wails v3 application. Go side: `tray` (icon, menu, start/stop
  through SCM), `bridge` (package without a Wails import, bound as four
  Wails services: `bridge.Service` with
  `Call(method, path, body string) (Response{status, body}, error)` that
  forwards to the management API, `ProjectName(display string) string`
  for the live name preview (`projectname.Derive`, no cloud needed),
  `Settings()`/`SaveSettings()` for the
  file, `ServerTypes`/`AddServerType`/`UpdateServerType`/`RemoveServerType`
  for the merged list and the own types (`UpdateServerType(OwnSpec)
  (*Invalid, error)` replaces the own type of the same name),
  `ISOs`/`AddISO`/`UpdateISO`/`RemoveISO` the same way for the catalog
  and the own ISOs (own rows from the file's entries, own ISOs addressed
  by ID; results `ListedISO`, `ISOList`) (results `ListedType`,
  `ServerTypeList`, `Invalid` for field errors),
  `StorageBoxTypes`/`AddStorageBoxType`/`UpdateStorageBoxType`/`RemoveStorageBoxType`
  the same way for storage box types (`catalog.OwnStorageBoxTypeSpec` with an
  explicit non-empty location list, own types addressed by name; results
  `ListedStorageBoxType`, `StorageBoxTypeList`), `ErrorCodes() []{code, status}` (the Hetzner error codes of `api.Codes()`, general ones first, for the fault form, phase 28), `Locations() ([]Location{name, city})`
  from the shipped catalog, also while the cloud is stopped; `bridge.Cloud`
  with status, start and stop, recording "starting"/"stopping" as soon as
  the SCM accepts a start or stop (a poll begun earlier cannot overwrite
  it), and `TrayModel{icon, tooltip, status, cloud_item, cloud_action, faults}`
  for the one cloud menu item and, while `faults` (the count from
  `GET /status`) is above zero, the item "End all faults" that calls
  `DELETE /mgmt/v1/faults` through `Cloud.EndAllFaults()` (phase 28; the
  window's `State.faults` carries the same count, 0 unless running, the last
  count kept while the connection is lost; on Linux, while the user is not
  in the group, `CloudDeps.Membership` reports it and the state is
  `not_in_group` with `group` and `join_command`, the cloud item is
  disabled and Start/Stop return the group hint without asking the
  service manager, LLIFE-02); `bridge.Logs` with the log stream, sent as
  one `logs` event per 100 ms batch, plus `Search(query, minLevel)
  SearchResult{lines, capped}` and `Older(oldest) OlderResult{lines,
  at_start}`, which read `hlabd.log` and its rotated files directly
  through `logfile.Search`/`logfile.Before` in 64 KiB chunks backwards,
  also while hlabd writes and rotates them), and outside the bridge the
  Wails service `Files` in `cmd/hlab-tray` with `PickISOFile() (string,
  error)` (Windows file dialog, "" on cancel). Frontend: Svelte SPA in `ui/frontend`, embedded by package
  `ui` (`ui/embed.go`), calling the bridge through `Call.ByName` of
  `@wailsio/runtime`, with views switched by `location.hash` (`#/projects`,
  `#/projects/<name>/<view>`, `.../<view>/new`, `.../<view>/<id>/<tab>`,
  `#/admin/<view>`, `#/faults` for the list of all active faults (phase
  28); parsed in `lib/routes.ts`, a project console starts on
  `servers`; each view is one tab of a sidebar entry (UI-SPEC.md "Project
  console"), `images` is split into the views `snapshots` and `backups`,
  `isos` is an Administration view; the view list comes from `views.json`; project sections other
  than servers, SSH keys and API tokens are `views/<view>/Section.svelte` with props
  `{project, page}`, found by ProjectConsole through `import.meta.glob`); it uses only
  the bridge; the Hetzner resources are
  managed through the management API's project proxy
  (`/mgmt/v1/projects/{name}/api/v1/...`, storage boxes through
  `/mgmt/v1/projects/{name}/api/hetzner/v1/...` with `hetznerApi`; actions
  are followed through `runApi`, `runOn`, `runHetzner` and `runHetznerOn`
  in `lib/api.ts`, which take the project as a plain value at submit and
  optional `Hooks{onanswer, onerror}`, polling the Cloud API's `/actions/{id}`), so the UI exercises the same
  handlers as the clients. Views per UI-SPEC.md.
- Start and stop through the SCM open the manager with `SC_MANAGER_CONNECT`
  and the service with `SERVICE_START|SERVICE_STOP|SERVICE_QUERY_STATUS`
  only (raw `windows.OpenSCManager`/`OpenService`; `svc/mgr.Connect`
  requests full access and fails for non-admins).
- Icons: `tools/icons` (`task icons`) draws the application icon, the four
  tray state icons, the SVGs for the top bar and the README banner, and
  the committed `cmd/{hlab-tray,hlab,hlabd}/rsrc_windows_amd64.syso` with
  the icon group under resource IDs 3 and 32512 (built with
  `github.com/tc-hib/winres`); Wails loads ID 3 for window, taskbar and
  dialogs. On Linux the four tray state icons are also written as 64 px
  PNG files and embedded there only (Wails accepts PNG only on Linux).
- UI tests: `test/traylaunch` (`Build`, `Start`, `Stop`, `Done`, `Err`,
  tray log; on Linux also `BuildServer`, `StartServer`, `Launch`,
  `Tray.URL`, `Tray.PID`) builds and starts the e2e tray for the UI e2e tests and for
  `task docs:screenshots`. Playwright Test connects over CDP to the real tray window of a
  build with tag `e2e`, which passes `--remote-debugging-port` (127.0.0.1)
  and a per-run user data folder from the launcher's environment variables
  to Wails' `AdditionalBrowserArgs`/`WebviewUserDataPath` (Wails clears the
  WebView2 environment variables, E9). Release builds never carry the tag
  (DECISIONS.md "Tray UI tests through a CDP port in an e2e-only build").
- Depends on: management API, settings file.

### Server console (hlabd package `console`, phase 23)

- Purpose: the RFB-over-WebSocket server behind `request_console`.
- Interface:
  - `console.Service.Issue(serverID int64, vm string) (wssURL, password string, err error)`
    and `CloseServer(serverID int64)` (ends its open connections and drops
    its unused tokens), called by the servers module through its
    `servers.Console` interface; tokens and passwords live only in memory,
    a token is valid one minute to connect and belongs to one server.
  - Screen source: the graphical console (gate passed,
    `decisions/server-console.md`, E21, E25), an optional platform
    extension that hlabd type-asserts:

    ```go
    type Console interface { // package platform, implemented by platform/hyperv
        OpenConsole(ctx context.Context, vm string) (ConsoleConn, error)
    }
    type ConsoleConn interface { // one per open RFB connection, calls serialized
        Screen(ctx context.Context) (f Frame, ok bool, err error) // ok false: no picture now
        Scancodes(ctx context.Context, codes []byte) error        // scan code set 1
        MouseMove(ctx context.Context, x, y int) error             // pixels, clamped
        MouseButton(ctx context.Context, index int, down bool) error // 1 left, 2 right, 3 middle
        MouseScroll(ctx context.Context, delta int) error          // +120 one notch up
        Close() error
    }
    type Frame struct{ Width, Height int; Pix []byte } // RGB565 little endian
    ```

    Hyper-V WMI `GetVirtualSystemThumbnailImage`,
    `Msvm_Keyboard.TypeScancodes` and `Msvm_SyntheticMouse` are called
    through the raw `IWbemServices` COM vtables with
    `golang.org/x/sys/windows`, not the scripting layer or the PowerShell
    runner, which are too slow (E21); `TypeText` and VK codes are not used
    (E25). The console package translates RFB input: keysyms through a US
    set-1 table with Shift corrected, QEMU Extended Key Event keycodes
    straight to scan codes, button bits 0/1/2 to indexes 1/3/2 and bits
    3/4 to scroll +120/-120. It polls at most 5 frames per second and only
    while a client is connected, takes a frame right after each input
    event, keeps the last frame while there is no picture, sends
    DesktopSize when the resolution changes, and sends only changed
    rectangles.
  - RFB 3.8: VNC Authentication, Raw encoding, DesktopSize, QEMU Extended
    Key Event; any 32-bpp true-colour pixel format; one connection per
    token.
  - Dial path (Linux, phase 35): when the platform is a
    `platform.ConsoleDialer` (`console.Config.Dial`), `Issue` dials the
    hypervisor's own RFB server at once and returns its password; the
    WebSocket is then relayed byte for byte without parsing RFB (see "One
    code base"). An unused dialed connection closes when its token
    expires, at `CloseServer` and at `Close`; a VM that is off gives a
    token whose connection closes with "console unavailable".
- Depends on: platform (`platform.Console` or `platform.ConsoleDialer`), the hlab CA,
  which issues the listener's certificate for `console.hetzner.internal`
  at every cloud start (`console.Service` gets it as a `tls.Certificate`).

### Management API (named pipe)

HTTP/1.1 over `\\.\pipe\hlab`, JSON. All paths under `/mgmt/v1`:

| Method and path | Purpose |
|---|---|
| `GET /status` | `{"state":"running","version":"...","problems":[Problem],"shadowing_zones":[{"zone":"example.com","project":"p"}],"appliance_generation":n,"faults":n}` (`faults`: active faults of all projects, phase 25); besides the hostnet problems, a non-fatal `custom_server_types` problem when the own server types are invalid or collide and are not served, and a non-fatal `custom_isos` problem for an invalid or colliding own ISO or a local file that cannot be copied |
| `GET /projects` | `{"projects":[{"name":"web-coding-cat","display_name":"Web Coding Cat","created":"RFC3339","resources":n,"resources_by_type":{"servers":n,...}}]}`; `resources_by_type` has a key per resource kind with a count above zero, one key per console tab, so each count opens exactly one tab (`servers`, `volumes`, `load_balancers`, `networks`, `firewalls`, `floating_ips`, `primary_ips`, `zones`, `certificates`, `ssh_keys`, `placement_groups`, `snapshots`, `backups`, `storage_boxes`; images are split by type into `snapshots` and `backups`) |
| `POST /projects` | body `{"display_name":"Web Coding Cat"}` (trimmed, 1-255 chars, no control characters); the name is derived by hlabd (lower case; ä ö ü ß as ae oe ue ss; other accents dropped; every run of other characters as `-`; no `-` at either end; cut to 255 chars); `201` with the project; `400 invalid_input` for an invalid display name or an empty derived name; `409 conflict` if the derived name exists. A display name never changes |
| `DELETE /projects/{name}` | `202 {"action_id":n}`; revokes the project's tokens at once and ends its faults (phase 25), then in one action deletes every resource through its module's `resource.Deleter`, storage boxes through the storage box module (storage document applied, IP released), the rest through the store, then the project together with its actions; `409 conflict` while a deletion of that project runs, its error object carrying the running action as `"action_id":n` (phase 17, additive); on failure the project stays listed. `hlab project delete` waits for the action |
| `GET /actions/{id}` | `200 {"action": <Hetzner action object>}`; `404 not_found` for an unknown ID or an action of a project |
| `GET /projects/{name}/tokens` | `{"tokens":[{"name":"t","read_only":false,"created":"RFC3339"}]}` (never the value) |
| `POST /projects/{name}/tokens` | body `{"name":"t","read_only":false}`; `201 {"name":"t","read_only":false,"token":"<64 chars [A-Za-z0-9]>"}`, the only time the value is returned |
| `DELETE /projects/{name}/tokens/{token-name}` | `204` |
| `ANY /projects/{name}/api/v1/{rest}` | forwards to the Hetzner API handlers with that project and read/write rights |
| `ANY /projects/{name}/api/hetzner/v1/{rest}` | the same for the Hetzner API (Storage Boxes) under `/hetzner/v1` |
| `GET /faults` | `{"faults":[Fault]}`, the active faults of all projects (phase 25) |
| `DELETE /faults` | `204`; ends every fault |
| `GET /projects/{name}/faults` | `{"faults":[Fault]}` |
| `POST /projects/{name}/faults` | body: the fault object without `id`, `project`, `created` and `ends`, with an optional `duration`; `201 {"fault": Fault}` with the seed chosen when missing; `400 invalid_input` for an unknown kind or a missing or invalid parameter, with `details.fields: [{"name": "params.percent", "messages": ["..."]}]` naming the refused field (phase 28); `404 not_found` for an unknown target; `409 conflict` for a second fault of the same kind on the same target |
| `DELETE /projects/{name}/faults/{id}` | `204`; `404 not_found` |
| `DELETE /projects/{name}/faults` | `204`; ends every fault of the project |
| `POST /catalog/update` | body `{"hetzner_token": "..."}` (required, used once, never stored or logged); `200 {"server_types":n}`; `400 invalid_input` without a token; `502 server_error` with Hetzner's message when the real API refuses |
| `GET /logs?follow=1` | log lines as newline-delimited JSON; followers end when the cloud stops |
| `GET /ca.pem` | the hlab CA certificate |
| `PUT /trust` | body `{"on": bool}`; `200 {"on": bool}`; `400 invalid_input` without `on`; `500 server_error` when the trust store or the settings file fails |
| `POST /settings/reload` | re-read the settings file (applies `logging.level`), the own server types (refreshes the `custom_server_types` problem), the own storage box types (refreshes the `custom_storage_box_types` problem) and the own ISOs (copies new local files, refreshes the `custom_isos` problem); `200 {}` or `500 server_error` |

Fault object (phase 25):

```json
{"id": 3, "project": "p", "kind": "api_error",
 "target": null,
 "params": {"code": "server_error", "percent": 20, "only": "write", "resource": "servers"},
 "seed": 12345, "created": "RFC3339", "ends": "RFC3339 or null"}
```

| `kind` | `target` | `params` |
|---|---|---|
| `server_crash`, `server_freeze` | `{"type":"server","id":n}` | none |
| `network` | `{"type":"server","id":n}` | `traffic` `public`, `private` or `all`; `loss_percent` 1-100 (100 cuts) |
| `latency` | `{"type":"server","id":n}` or `{"type":"locations","from":"fsn1","to":"hel1"}` | `delay_ms` 1-10000, `jitter_ms` 0 to `delay_ms` |
| `api_error` | null (the project) | `code` a Hetzner error code of `api.Status`, `percent` 1-100, `only` `read`, `write` or absent, `resource` a top-level path segment (`servers`, `storage_boxes`, ...) or absent |
| `rate_limit` | null | `per_hour` 1-3600 |
| `volume_unavailable` | `{"type":"volume","id":n}` (attached) | none |
| `disk_slow` | `{"type":"volume","id":n}` or `{"type":"server","id":n}` (system disk) | `iops` 10-1000000 |
| `storage_box_unavailable` | `{"type":"storage_box","id":n}` | none |

`seed` (unsigned 64 bit) applies to `api_error` and to `network` with
`loss_percent` below 100, and is null for the others; `duration` in the
request is a Go duration string ("5m", 1 s to 24 h), `ends` is null
without one.

Errors: `{"error":{"code":"...","message":"..."}}` with codes
`invalid_input`, `not_found`, `conflict`, `cloud_not_running`,
`server_error`. The handlers get `mgmt.Deps` with, among others,
`Faults` (the `*faults.Manager`; nil leaves the fault routes out and
`faults` in `/status` at 0, phase 25), `Actions`, `Deleters` (the modules implementing `resource.Deleter`),
`UpdateCatalog` (nil leaves the route out), `ServerTypes` (the count
returned by the catalog update) and `PushAgent` (pushes the agent document
after a project deletion), `CACert` (the PEM for `/ca.pem`), `Trust`
(`hostnet.TrustCA` with the CA) and `SettingsPath` (where `PUT /trust`
stores `trust_ca` through `settings.Save`, which writes the whole file),
`Reload` (serves `POST /settings/reload`; nil leaves the route out) and
`Done` (closed at stop, ends log followers).
`PUT /trust` answers `200 {"on":bool}`. A running project deletion is an action that
locks a resource of type `project`.

### hlab-agent (appliance)

- Purpose: everything that needs a Linux network stack: routing, VRFs for
  private networks, nftables (port isolation backstop, firewalls, floating
  IP routes), HAProxy per load balancer, DNS server, metadata service, API
  proxy, and the worker for jobs that need Linux tools.
- Faults (phase 27, `research/fault-injection.md`, E26-E29): the Applier
  `faults` (after `firewall`) applies `Config.Faults`. Cuts (`network`
  with 100 %) and the `storage_box_unavailable` drops are rules of their
  own table `inet hlab_fault` (forward hook at priority -10, before
  `hlab` and `hlab_fw`, and for cuts also input and output chains, so a
  cut server reaches no appliance service either: DNS, metadata, API
  proxy, console forward). Private addresses are matched together with
  their VLAN (`iifname "vrf<vlan>"` or `meta sdifname "t<vlan>"` in the
  forward hook; in input `iifname "vrf<vlan>" meta sdifname "t<vlan>"`,
  in output `oifname "t<vlan>"`, since output supports neither `sdifname`
  nor `iifname`, E40), never by address alone, since private ranges of
  projects may overlap; public addresses are matched on the public device.
  The tc trees sit only on the public device and the `t<vlan>` links,
  never on `vrf<vlan>` (E41). Packet loss below 100 % and latency are `tc` qdiscs on
  egress of the appliance's interfaces toward and away from the server:
  HTB or prio with netem children, selected by flower filters on the
  addresses or by a packet mark set in `hlab_fault` and matched by a `fw`
  filter (never a root netem, which also sees ARP and neighbour traffic
  and loses repeatability). Each flow reaches one netem child, so the
  agent merges the faults that hit the same flow (a server's loss and a
  location latency) into one netem, for example `netem delay 50ms 10ms
  loss random 10% seed 42 limit 100000`. The agent runs the `tc` command
  of iproute2 (the netlink library has no netem seed). While a loss fault
  is active it turns off GRO, GSO, TSO and LRO on the physical adapters
  (public and trunk), so loss counts real packets, and turns GRO, GSO and
  TSO on again when the last one ends; LRO stays off, since it breaks
  forwarded TCP. Removing an entry removes its rules and
  qdiscs; an empty list leaves no `hlab_fault` rule and no netem qdisc,
  and the server reaches everything again without a restart.
- Firewalls: `CompileFirewalls(agentapi.Config) ([]ServerFilter, error)`
  turns the document into one filter per server; the Applier `firewall`
  (after `isolation`) replaces table `inet hlab_fw` (forward chain at
  filter priority + 10, stateful) and matches only the public interface,
  never private networks or appliance services; table `inet hlab` stays
  unchanged.
- Interface: HTTP on `198.19.0.1:9100` (transit only), header
  `Authorization: Bearer <agent secret>` (random, generated by hlabd at
  appliance creation, passed in the appliance's cidata):

  | Method and path | Purpose |
  |---|---|
  | `PUT /v1/config` | full `agentapi.Config`, applied idempotently; returns the applied generation |
  | `GET /v1/status` | applied generation, per LB target health, LB metrics counters |
  | `POST /v1/jobs` | `agentapi.Job`: `mkfs` (LUN, ext4/xfs; formats a new volume attached to the appliance), `rescue-prepare` (LUN; gives the attached copy of the Debian image new partition and filesystem UUIDs and labels and points its boot configuration at them), returns when done |

  `agentapi.Config` (Go package `internal/agentapi`, shared by both sides,
  versioned by `schema: 1`):

  ```go
  type Config struct {
      Schema, Generation int
      PublicRange  netip.Prefix          // e.g. 198.19.0.0/16
      Servers      []Server              // public IPv4, MAC, location, firewall IDs
      FloatingIPs  []FloatingIP          // IP -> server public IPv4
      Networks     []Network             // ID, VLAN, range, gateway, routes, members (IP, aliases, MAC)
      Firewalls    []Firewall            // ID, rules in Hetzner's shape
      LoadBalancers []LoadBalancer       // ID, public IP, private IPs, services, targets resolved to IPs
      Zones        []Zone                // name, TTL, RRSets in Hetzner's shape
      PTR          map[netip.Addr]string // IPv4 only; filled by primary IPs, floating IPs and load balancers (the LB's own IPv4; primary IPs held by an LB are left to it) through internal/rdns; a server's change_dns_ptr writes to its primary IP
      Metadata     []Metadata
      API          APIProxy              // listen 198.19.0.1:80, backend 198.19.0.2:8780
      Console      ConsoleForward        // TCP 198.19.0.1:443 -> 198.19.0.2:8781, TLS passes through; the agent DNS answers console.hetzner.internal with 198.19.0.1 (phase 23, additive)
      Upstream     []netip.AddrPort      // DNS forwarders: the host's DNS servers, else 1.1.1.1:53, 9.9.9.9:53
      Uplink       string                // phase 32, additive: MAC of the appliance's user-network NIC (Linux); empty: no uplink rules
      Storage      StorageVM             // the storage VM; Addr invalid while it does not exist
      StorageBoxes []StorageBoxRoute     // routed /32 to Storage.Addr, DNS names, host/WSL2 filter, allowed ports
      Faults       []NetFault            // phase 27, additive: network, latency and storage box faults
  }

  type NetFault struct {
      ID          int64         // the fault's ID
      Kind        string        // "network" | "latency" | "storage_box_unavailable"
      Server      *FaultServer  // network, latency on a server
      Traffic     string        // network: "public" | "private" | "all"
      From, To    []FaultServer // latency between locations: the project's servers in each location
      BoxIP       netip.Addr    // storage_box_unavailable
      LossPercent int           // network: 1-100 (100 cuts)
      Seed        uint64        // network with LossPercent below 100
      DelayMs, JitterMs int     // latency
  }
  type FaultServer struct {
      ID         int64
      PublicIPv4 netip.Addr     // invalid without one
      Private    []FaultPrivate // private ranges of projects may overlap, so always with the VLAN
  }
  type FaultPrivate struct { VLAN int; IP netip.Addr; AliasIPs []netip.Addr }

  type StorageVM struct {
      Addr netip.Addr // Addrs.Storage
      MAC  string     // "02:48:4c:00:00:03"
  }

  type StorageBoxRoute struct {
      IP                  netip.Addr
      Names               []string // "u100000", "u100000-sub1": labels below storagebox.hetzner.internal
      ReachableExternally bool     // box or any of its subaccounts; false: drop from host and WSL2
  }

  type Server struct {
      ID          int64
      Location    string               // "fsn1"
      MAC         string               // public adapter, "02:48:4c:..."
      PublicIPv4  netip.Addr           // invalid if the server has no public IPv4
      FirewallIDs []int64              // applied firewalls, label selectors already resolved
  }
  type FloatingIP struct { IP netip.Addr; Target netip.Addr } // Target: the server's public IPv4; unassigned: invalid
  type Network struct {
      ID       int64
      VLAN     int
      IPRange  netip.Prefix
      Gateway  netip.Addr                 // first address of IPRange
      Routes   []Route
      Members  []Member
  }
  type Route struct { Destination netip.Prefix; Gateway netip.Addr }
  type Member struct { ServerID int64; MAC string; IP netip.Addr; AliasIPs []netip.Addr }
  type Firewall struct { ID int64; Rules []Rule }
  type Rule struct {                          // Hetzner's firewall rule
      Direction       string                // "in" | "out"
      Protocol        string                // "tcp" | "udp" | "icmp" | "esp" | "gre"
      Port            string                // "80", "1000-2000", "any", "" for icmp/esp/gre
      SourceIPs       []netip.Prefix        // direction in
      DestinationIPs  []netip.Prefix        // direction out
  }
  type LoadBalancer struct {
      ID         int64
      PublicIPv4 netip.Addr                 // invalid if the public interface is disabled
      Private    []LBNetwork                // one per attached network
      Algorithm  string                     // "round_robin" | "least_connections"
      Services   []LBService
      Targets    []LBTarget                 // resolved from servers, label selectors, IPs
      MaxConn    int                        // the type's max_connections, HAProxy maxconn
  }
  type LBNetwork struct { NetworkID int64; VLAN int; IP netip.Addr }
  type LBService struct {
      Protocol        string                // "tcp" | "http" | "https"
      ListenPort, DestinationPort int
      ProxyProtocol   bool
      HTTP            *LBHTTP               // nil for tcp
      HealthCheck     LBHealthCheck
  }
  type LBHTTP struct { CookieName string; CookieLifetime, TimeoutIdle int; StickySessions, RedirectHTTP bool; CertPEM, KeyPEM []string }
  type LBHealthCheck struct { Protocol string; Port, Interval, Timeout, Retries int; Path, Domain, Response string; StatusCodes []string; TLS bool }
  type LBTarget struct { Key string; IP netip.Addr; ViaNetworkID int64 } // Key: "server:<id>" or "ip:<addr>"; ViaNetworkID 0 = public
  type Zone struct { Name string; TTL int; RRSets []RRSet }
  type RRSet struct { Name string; Type string; TTL int; Records []string } // Hetzner's shape, Name relative ("@", "www")
  type Metadata struct {
      VLAN      int                         // 0 = public segment
      IP        netip.Addr                  // source address of the asking server
      ServerID  int64
      Hostname, Region, AvailabilityZone, PublicIPv4 string
      PublicKeys []string
      UserData  string
      PrivateNetworks []MetadataNetwork
      PasswordReset *PasswordReset           // pending root password reset, or nil
      Volumes   []int64                      // attached volumes with automount
  }
  type MetadataNetwork struct { IP netip.Addr; AliasIPs []netip.Addr; MAC string; NetworkID int64; NetworkName string; Subnet netip.Prefix; Gateway netip.Addr; InterfaceNum int; Network netip.Prefix } // InterfaceNum, Network written only when set
  type PasswordReset struct { ID int64; SHA512Crypt string } // crypt(3) hash, never the clear text
  type APIProxy struct { Listen netip.AddrPort; Backend netip.AddrPort }

  type Job struct {
      Kind string // "mkfs" | "rescue-prepare"
      LUN  int    // disk attached to the appliance's SCSI controller 0
      FS   string // "ext4" | "xfs" (mkfs)
  }
  type JobResult struct { OK bool; Message string }
  type Status struct {
      Generation int
      Targets    map[int64][]TargetHealth   // per load balancer
      LBMetrics  map[int64]LBCounters
      PasswordResetsDone []int64          // reset IDs the guest hook confirmed
  }
  type TargetHealth struct { Key string; ListenPort int; Status string } // "healthy" | "unhealthy" | "unknown"
  type LBCounters struct { OpenConnections, ConnectionsTotal, RequestsTotal, BytesIn, BytesOut uint64 }
  ```

  Metadata service (agent, on `169.254.169.254:80`, answers by source
  address and segment): Hetzner's paths under `/hetzner/v1/metadata`
  (`/hostname`, `/instance-id`, `/public-ipv4`, `/private-networks`,
  `/region`, `/availability-zone`, `/public-keys`, and the full YAML
  document at `/hetzner/v1/metadata`; user_data raw at
  `/hetzner/v1/userdata`). The agent drops TCP to 169.254.169.254:80 from a
  known guest MAC whose source address is not its own (`input` chain of
  table `inet hlab`). hlab's own paths for the guest
  hook: `GET /hlab/v1/password-reset` returns `204` or `200
  {"id":n,"sha512_crypt":"$6$..."}`; `POST /hlab/v1/password-reset/{id}/done`
  confirms (accepted only from the server whose pending reset has that ID;
  afterwards GET answers 204 for it), after which hlabd ends the action with `success` (no
  confirmation within 120 s: `error`, code `server_error`).
  CA revocation list: `http://api.hetzner.internal/hlab/v1/ca.crl` serves an
  empty CRL signed by the hlab CA, renewed at every cloud start and weekly,
  `nextUpdate` 8 days ahead; every leaf certificate names it as its CRL
  distribution point, the root CA has none.
- Depends on: nothing on the host; the Debian packages listed in SPEC.md.

### Storage VM (`hlab-agent` in role `storage`)

- Purpose: the data and protocols of Storage Boxes
  (`decisions/storage-box.md`).
- One VM `<prefix>-storage` (Debian 13, cidata like the appliance), created
  with the first storage box of any project and deleted with the last; it
  starts and stops with the cloud and follows `stop_behaviour`. Data disk
  `<data folder>\storage\data.vhdx` (dynamic, btrfs); one subvolume per box
  and a level-1 qgroup over it and its snapshots with the type's size as
  limit (SBOX-06, E18), snapshots as read-only btrfs snapshots outside the
  account chroots, shown under `.zfs/snapshot/<name>` with zfs_enabled.
- Network: each storage box gets a public IPv4 of the range like a server,
  routed `/32` by the appliance to the storage VM's public adapter; the
  agent DNS answers `u<n>.storagebox.hetzner.internal` and
  `u<n>-sub<m>.storagebox.hetzner.internal` with it. The appliance drops traffic
  from the host and WSL2 to a box without reachable_externally and allows
  TCP 21, 22, 23, 443, 445 and the passive FTP range 50000-50099 to box
  IPs (E17; phase 19 opens only 22 and 23). Each box IP has its own
  nftables chain that only drops or returns, so the servers' outbound
  firewalls still apply. The storage agent puts every box IP as a /32 on
  its interface.
- Accounts: box `u<n>` (`n` from 100000 upward, never reused), subaccounts
  `u<n>-sub<m>` (`m` from 1 upward per box), with the box's UID so files
  belong to the box (E17); passwords follow Hetzner's policy, and the VM
  gets only a sha512-crypt and an NT hash per account (E19), never logged
  or returned by an API. Services of the boxes (sshd and vsftpd answer on
  every address and tell boxes apart by account, Samba and Apache bind
  each box IP): OpenSSH on 22
  (SFTP/SCP, chrooted) and 23 (SFTP/SCP, rsync, borg serve; only with
  ssh_enabled), Samba on 445 (share `backup`, a subaccount's share named
  after it), Apache with mod_dav on 443 (certificate from the hlab CA),
  vsftpd on 21 (FTP and explicit FTPS); read-only subaccounts write
  nothing.
- Address: `Addrs.Storage`, a fixed address of the public range (default
  `198.19.255.253`, never handed out to servers), routed by the appliance
  like a server's; the box IPs are further `/32` routes to it.
- Interface: like the appliance agent, HTTP on `Addrs.Storage:9100` with
  its own secret from its cidata:

  | Method and path | Purpose |
  |---|---|
  | `PUT /v1/storage` | full `agentapi.Storage`, applied idempotently; returns the applied generation |
  | `POST /v1/jobs` | `agentapi.StorageJob`, returns `agentapi.StorageJobResult` when done; a failed job answers `agentapi.StorageJobError{"error": code}` with `not_found` or `invalid_path` (hlabd maps them to 404 and 422) |

  ```go
  type Storage struct {
      Schema, Generation int
      PublicRange        netip.Prefix // sources outside it, or inside HostNet, are external
      HostNet            netip.Prefix // the host's transit /30
      TLS                TLS          // wildcard *.storagebox.hetzner.internal for WebDAV and FTPS
      Boxes []Box
  }
  type TLS struct { CertPEM, KeyPEM string } // from the hlab CA, key never logged
  type Box struct {
      ID         int64
      User       string     // "u100000"
      IP         netip.Addr
      QuotaBytes int64      // size of the type
      Hashes     Hashes
      SSHKeys    []string   // OpenSSH public keys
      Access     Access     // ssh, samba, webdav, zfs
      Subaccounts []Subaccount
      Snapshots  []string   // stored snapshot names; the agent removes only unlisted snapshot subvolumes
  }
  type Subaccount struct {
      User     string     // "u100000-sub1"
      HomeDir  string     // relative to the box's data, no leading slash
      Hashes   Hashes
      Access   Access     // ssh, samba, webdav, readonly
  }
  type Hashes struct { Crypt, NT string } // sha512-crypt and NT hash (E19), never logged
  type Access struct { SSH, Samba, WebDAV, ZFS, ReadOnly, ReachableExternally bool }
  type Usage struct { Data, Snapshots int64 } // bytes, from the qgroups
  type StorageJob struct {
      Kind     string // "snapshot" | "rollback" | "delete-snapshot" | "folders" | "usage" | "trim"
      Box      string // box user; empty for "trim" (btrfs subvolume sync, filesystem sync, fstrim on the data file system)
      Snapshot string // snapshot name for snapshot, rollback, delete-snapshot
      Path     string // for folders
      Newer    []string // rollback: the snapshots created after the target, deleted with it
  }
  type StorageJobResult struct {
      Folders []string
      Usage   struct{ Data, Snapshots int64 }       // bytes, from the qgroups (E18)
      SnapshotSizes map[string]int64 // exclusive bytes per snapshot
      SnapshotFS    map[string]int64 // referenced bytes per snapshot
  }
  ```

  The snapshot plans are run by the scheduler in hlabd, which sends
  `snapshot` and `delete-snapshot` jobs.

### Guest integration

- cidata ISO in DVD slot 0 and user ISO in DVD slot 1 (SCSI controller 1), server disk at SCSI controller 0 LUN 0,
  volumes from LUN 1 upward.
- Seed swap hold (phase B4, E48): within `Deps.SeedHold` (90 s) after a
  boot hlab started (create, power on, reset, reboot, rebuild, change type,
  end of rescue, power on of an Off VM at cloud start) slot 0 is not
  changed while the VM runs (a VM found Off swaps at once, phase 16); the server record's internal `seed_due` is set before the eject
  or the deferral and cleared after the insert, and when the hold ends the
  seed file is rebuilt from the record as it is then and swapped in. A boot hlab starts waits
  for a running swap of that server (per-server seed lock). A Saved VM
  resumed at cloud start is no boot; `Restore` swaps every seed still
  marked `seed_due`, which also refills a slot 0 left empty by a crash.
- `vendor-data` installs two hooks into every server created from an hlab
  image: a udev rule that creates `/dev/disk/by-id/scsi-0HC_Volume_<id>`
  from the disk's Page 83 identifier (hlab creates volume disks with the identifier `484C4142-0000-4000-8000-<volume ID as 12 hex digits>`; the last 6 bytes survive in both the T10 and the NAA designator the guest sees), and
  `hlab-guest.timer`, which asks the metadata service every 5 seconds for a
  pending root password reset and applies it with `chpasswd`, and rescans every
  `scsi-0HC_Volume_*` disk so a grown volume shows its new size; it also
  configures hot-added private adapters (MAC `02:48:4c:2x:xx:xx`, only
  links not yet carrying their private IP, so the seed's config stays in
  charge of the others; a link that carried its IP when the hook first saw
  it after boot, listed in `/run/hlab-guest/boot-links.json`, and a link the
  hook took over, listed in `networks.json`, are not configured again during
  that boot even after a carrier drop removed the address, phase B4, E47) live from
  `/hetzner/v1/metadata/private-networks` (`/32` plus the route to the
  network range via the gateway, no alias IPs) through networkd files in
  `/run` or `ip` without networkd. The script also writes the cloud-init
  drop-in `99-hlab-network.cfg` (`updates: network: when: [boot-new-instance,
  boot]`), so every boot renders the current seed's network-config. Servers whose
  disks were not created by hlab (ISO installs) lack the hooks; listed as a
  deviation.
- `vendor-data` is a multipart MIME document: a cloud-config part with
  only `disable_root`, `ssh_pwauth`, `chpasswd`, `hostname` and `fqdn`
  (both the server's name; Q25, E46: with `hostname` alone EL and Fedora
  prefer the reverse-DNS name) and (phase 29) `users: []`, so no image creates its default user and root is the only
  login, like Hetzner (users from user_data still apply, since user-data
  replaces that key), and a
  `text/x-shellscript` part (run once per instance) that writes the hooks,
  their units and the `00-hlab-root.conf` sshd drop-in. The hooks are
  Python 3.6 compatible (no `capture_output` or `text` arguments), and the
  script writes the interpreter it finds (`/usr/bin/python3`, else
  `/usr/libexec/platform-python` on EL8) into their shebangs, `ExecStart=`
  lines and the udev `PROGRAM=` (E32, phase 29). They run with SELinux
  enforcing on the EL, Fedora and openSUSE images (E31-E34). User cloud-config
  keys such as `runcmd` or `write_files` cannot replace the hooks.
  The script installs `hlab-sync.service` (After=cloud-final.service, runs
  `sync` once) and queues it, so a hard poweroff right after the first boot
  does not leave empty host keys, hook files or files user_data wrote.
- Every VM has COM1 on `\\.\pipe\<vm>-com1` (Debian 12 panics without a
  serial port). hlabd serves that pipe itself before every start, with the
  SD `D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;S-1-5-83-0)`, drains it and
  closes it on delete; a start fails if the pipe cannot be served, because
  a pipe Hyper-V creates itself is readable by Everyone.
- Volumes with `automount` are mounted by a `user-data` part merged by
  cloud-init at creation, or by the udev rule plus the templated unit `hlab-volume@.service` when
  attached later: the unit asks the metadata service `GET /hlab/v1/volumes`
  (the server's attached volumes with `automount`, by ID) and mounts at
  `/mnt/HC_Volume_<id>` with an fstab entry (DECISIONS.md Q4).
- Rescue: hlab keeps one rescue base disk (Debian 13 `generic`, prepared
  once by the agent job `rescue-prepare` so that no UUID or label matches
  any image). Enable rescue creates a differencing disk from it at SCSI
  LUN 63 with its own cidata (root password, SSH keys) and puts it first in
  the boot order; the server disk stays at LUN 0 (`/dev/sda`). The rescue
  rescue ends at the first boot hlab drives into it (poweron, reset or
  reboot; the rescue seed stays 90 s), after 60 minutes without such a
  boot, or at `disable_rescue`; the rescue disk is detached and deleted at
  the next hlab-driven boot without rescue or when the VM is seen off.

### Installer

- Purpose: install, update and uninstall.
- Interface: WiX bundle `hlab-setup-<version>.exe` (built by
  `task installer VERSION=x.y.z`, sources in `installer/`) chaining
  `hlab-<version>.msi` and then the WebView2 Evergreen bootstrapper
  (detected by its `pv` registry value), with a "Keep projects, servers and
  settings" checkbox on uninstall (`KeepData`, passed as `KEEPDATA`) and
  "Launch" through WixStdBA's LaunchTarget in the user's process. The MSI installs to `%ProgramFiles%\hlab`, runs
  `hlabd install` as a deferred elevated custom action (service, security
  descriptor, `%ProgramData%\hlab` and ACLs), checks Hyper-V first (a custom
  action names what is missing), and creates the shortcuts. Uninstall runs `hlabd uninstall-cleanup
  [--keep-data]` as a deferred custom action, which removes every
  Hyper-V and host object tagged `hlab` (see hostnet) even without a
  readable state, then the files; without KEEPDATA an impersonated custom
  action then runs `hlabd remove-user-data` for the uninstalling user. An
  upgrade runs `hlabd stop-service` in the old product and never the
  cleanup; before InstallValidate the new product ends `hlab-tray.exe`
  (`taskkill` through WixQuietExec, failure ignored) and runs
  `hlabd stop-service` from its Binary table (failure stops the upgrade),
  both only with `WIX_UPGRADE_DETECTED AND NOT REMOVE`. The MSI sets
  `MSIRESTARTMANAGERCONTROL=Disable`. The bundle uses WixStdBA with
  `Theme="hyperlinkLicense"`, an empty `LicenseUrl` and the own
  `theme.xml`/`theme.wxl`.

## Network

All addresses below derive from the configured public range
(`network.public_range`, default `198.19.0.0/16`); the addresses shown are
those of the default range. `internal/transit.For(range)` returns them
(`Addrs{Host, Appliance, APIListen, APIProxy, Agent, Storage, StorageAgent}`; `StorageAgent` is `Storage:9100`) for every component;
the agent reads its own from the `transit` file of its seed.

- Virtual switch `hlab` (internal). The host adapter `vEthernet (hlab)` has
  `198.19.0.2/30`; the appliance's first adapter has `198.19.0.1/30` plus
  `172.31.1.1/32` (the guests' gateway, as at Hetzner), `169.254.169.254/32`
  (metadata) and `185.12.64.1/32`, `185.12.64.2/32` (resolvers, as at
  Hetzner).
- Host route: public range via `198.19.0.1`. NRPT: `.hetzner.internal`, the
  reverse zone(s) of the public range and every user zone point to
  `198.19.0.1`. `api.hetzner.internal` and `console.hetzner.internal` resolve to `198.19.0.1`; the agent
  proxies port 80 to `198.19.0.2:8780`, so hlabd never needs port 80 on the
  host.
- Servers get public IPv4 addresses from `.4` upward as `/32` with on-link
  gateway `172.31.1.1`. Allocation continues after the last address handed
  out (counter in `kv`) and wraps to `.4` only at the end of the range,
  skipping addresses in use and `Addrs.Storage`, so a freed address is not reused at once (SSH
  host key conflicts).
- hlabd listens on `198.19.0.2:8780` and, for the server console,
  `198.19.0.2:8781` only; one inbound Windows Firewall rule
  (group `hlab`) allows TCP 8780 and 8781 for all firewall profiles (the internal
  adapter is an unidentified network in profile Public), restricted to
  interface `vEthernet (hlab)`, local address `198.19.0.2`, remote address
  `198.19.0.1` and the program `hlabd.exe` of the running profile. `Up`
  removes any rule of the group first and creates it again, so a crash
  leaves no duplicate or stale rule. Nothing listens on the host's port 80.
- The agent's DNS server answers hlab zones itself and forwards everything
  else to `Config.Upstream`. The appliance routes each `/32` to the server's
  adapter. Floating IPs are `/32` routes to the server's public IPv4.
- Port isolation on the public segment by private VLAN: the appliance's
  public adapter is promiscuous (primary VLAN 4094, secondary 4093), the
  host adapter (`-ManagementOS`) and every guest public adapter are
  isolated (primary 4094, secondary 4093). Guests reach only the appliance
  and the host only the appliance (E1). Private adapters get MAC deny ACLs
  for the other members of their network, updated when members change (an
  allow-appliance-deny-`ANY` ACL drops legitimate traffic, E1). All guest
  adapters: `-MacAddressSpoofing Off`, `-RouterGuard On`, `-DhcpGuard On`.
- Private networks: each network has a VLAN ID (allocated from 2..4092) and
  a VRF on the appliance (a VLAN subinterface on the appliance's second,
  trunk adapter, gateway = first address of the network range). Ranges of
  different projects may overlap. A server's private adapter is an access
  port in that VLAN.
- Load balancers: one network namespace and one HAProxy process per load
  balancer on the appliance, with its public IPv4 (routed `/32`) and one
  interface per attached network's VRF.
- Firewalls: nftables in the appliance's forward chain, per server public
  IPv4 and its floating IPs; private-network traffic is not filtered.
- Outbound: the appliance's default route is `198.19.0.2`; the host NATs the
  public range with WinNAT (`New-NetNat -Name hlab
  -InternalIPInterfaceAddressPrefix <public range>`); forwarding on the hlab
  adapter is not needed for it (E3). Windows allows one WinNAT instance; if
  another exists, `hostnet.Check` reports it. The host route is created in
  `ActiveStore` (gone after a reboot); NAT and NRPT rules persist and are
  removed by `Down` and the uninstaller.
- WSL2 (NAT mode): hostnet enables IPv4 forwarding on `vEthernet (WSL*)`
  and `vEthernet (hlab)`; traffic from the WSL subnet reaches the servers
  with its WSL source address, replies return via the appliance's default
  route; NRPT applies inside WSL with dnsTunneling (E4). hostnet records the
  previous forwarding state and restores it in `Down`, and re-applies
  forwarding when WSL recreates its adapter. WSL's fallback mode
  (VirtioProxy), mirrored and other modes are detected from the
  interactive user's `%UserProfile%\.wslconfig` (`networkingMode`, `dnsTunneling`,
  read through the WTS user token) plus the host adapters; hlabd runs no
  `wsl.exe` or `wslinfo` for this. The one exception is the CA trust switch:
  `TrustCA` runs `wsl.exe` with the interactive user's token (see
  "Interactive user") to add or remove the hlab CA in each WSL2 distro,
  only while trust is on (pending until the next logon when there is no
  interactive user).
- NRPT: one suffix rule per zone (`.example.net`) also covers the zone
  apex (E5).

## Data schema

SQLite file `%ProgramData%\hlab\state.db`, `PRAGMA user_version` = schema
version (2; the migration from 1 adds `projects.display_name`, filled with
the name). Resources are stored as JSON documents so that adding a field is
no migration:

```sql
CREATE TABLE projects (id INTEGER PRIMARY KEY, name TEXT UNIQUE NOT NULL, display_name TEXT NOT NULL, created TEXT NOT NULL);
CREATE TABLE tokens   (id INTEGER PRIMARY KEY, project_id INTEGER NOT NULL REFERENCES projects ON DELETE CASCADE,
                       name TEXT NOT NULL, sha256 BLOB UNIQUE NOT NULL, read_only INTEGER NOT NULL, created TEXT NOT NULL,
                       UNIQUE(project_id, name));
CREATE TABLE resources (kind TEXT NOT NULL, id INTEGER NOT NULL, project_id INTEGER REFERENCES projects ON DELETE CASCADE,
                       name TEXT, labels TEXT NOT NULL DEFAULT '{}', created TEXT NOT NULL, doc TEXT NOT NULL,
                       PRIMARY KEY(kind, id));
CREATE INDEX resources_project ON resources(project_id, kind);
CREATE TABLE actions  (id INTEGER PRIMARY KEY, project_id INTEGER, command TEXT NOT NULL, status TEXT NOT NULL,
                       progress INTEGER NOT NULL, started TEXT NOT NULL, finished TEXT, error TEXT, resources TEXT NOT NULL);
CREATE TABLE ids      (kind TEXT PRIMARY KEY, next INTEGER NOT NULL);
CREATE TABLE kv       (key TEXT PRIMARY KEY, value TEXT NOT NULL);   -- allocations: IPs, VLANs, appliance secret, storage.tls_cert and storage.tls_key (wildcard certificate of the storage VM)
```

- `doc` holds the resource in Hetzner's API shape plus an `_hlab` object for
  internal fields (VM name, disk paths, VLAN, MACs). IDs are global per
  kind across projects, like Hetzner. Catalogs (locations, server
  types, system images, ISOs) are not stored here; hlabd serves them from
  the catalog files in memory.
- An incompatible `user_version` (newer than the binary, or older without a
  migration) leads to the warning of LIFE-08; until a 1.0 the user may
  discard the state.

## Files and formats

| Path | Format | Writer |
|---|---|---|
| `%ProgramData%\hlab\settings.toml` | TOML, keys in "Settings" below; ACL: Interactive Users modify, kept when hlabd rewrites the file | tray, user, hlabd (`PUT /trust` through `settings.Save`) |
| `%ProgramData%\hlab\isos.custom.json` | JSON array of Hetzner `iso` objects (`type` `private`, IDs from 100000, `name` null, `description` the shown name, `deprecation` null, `architecture` x86 or arm) plus `_hlab.name` (cache file `<data>\isos\<_hlab.name>`, derived by the tray as `own-<id>-<hash of the source>.iso`) and `_hlab.source`: `{"url","sha256"}` or `{"path","sha256"}` (sha256 optional; path a local `.iso` file); hlabd serves them without `_hlab` in `/isos` of every project, matches them by ID only, and copies a `path` source into the cache when it reads the file (start, `/settings/reload`), verifying sha256 when given; an invalid file or a duplicate ID or `_hlab.name` leaves out all own ISOs, a source that cannot be copied leaves out only that ISO, both as the non-fatal problem `custom_isos`; cache files no own ISO names are deleted at start and reload once no server has them attached | tray, user; hlabd creates it as `[]` with the settings.toml ACL at start when missing |
| `%ProgramData%\hlab\server-types.custom.json` | JSON array of Hetzner `server_type` objects (IDs from 100000) | tray, user; hlabd creates it as `[]` with the settings.toml ACL at start when missing |
| `%ProgramFiles%\hlab\catalog\server-types.json` | `{"server_types": [...]}` as returned by Hetzner's API | `task catalog` (release) |
| `%ProgramData%\hlab\catalog\server-types.json` | same; written by `hlab catalog update`, preferred when present | hlabd |
| `%ProgramFiles%\hlab\catalog\{images,isos,locations,load-balancer-types,pricing}.json` | Hetzner API shapes plus `_hlab.source` (URL, checksum URL, format); locations, load balancer types and pricing from `task catalog`, images and ISOs by hand | release |
| `%ProgramData%\hlab\storage-box-types.custom.json` | JSON array of Hetzner `storage_box_type` objects (IDs from 100000), served in `/storage_box_types` after the catalog types; an invalid file or an ID or name colliding with a catalog type leaves out all own types as the non-fatal problem `custom_storage_box_types` | tray, user; hlabd creates it as `[]` with the settings.toml ACL at start when missing |
| `%ProgramFiles%\hlab\catalog\storage-box-types.json` | `{"storage_box_types": [...]}` as returned by Hetzner's API, prices included | `task catalog` (release) |
| `%ProgramFiles%\hlab\catalog\storage-debs.json` | same shape as `appliance-debs.json`: the Debian 13 packages of the storage VM, pinned by version and SHA-256; cached in `<data>\cache\debs\` and put on the storage VM cidata | release |
| `%ProgramFiles%\hlab\catalog\appliance-debs.json` | `{"debs":[{"name","urls","sha256"}]}`: Debian packages missing from the appliance image; cached in `<data>\cache\debs\` and put on the appliance cidata as `<name>.deb` | release |
| `%ProgramData%\hlab\state.db` | SQLite, see "Data schema" | hlabd |
| `%ProgramData%\hlab\logs\hlabd.log` | JSON lines (`time`, `level`, `msg`, fields), 10 MB x 5 rotated | hlabd (writes); hlab logs and the tray (read, also during rotation) |
| `%ProgramData%\hlab\ca\` | `ca.pem`, `ca.key` (SYSTEM only), `ca.crl` | hlabd |
| `%ProgramData%\hlab\uninstall-stop` | one word, `off` or `shutdown`; read and deleted at the next service stop | `hlabd uninstall-cleanup` |
| `<data folder>\{disks,volumes,images,isos,cache,appliance,storage,vms}\` | VHDX, server seed ISOs (in `disks`), VM configuration folders (in `vms`) | hlabd |

Settings (`settings.toml`), all optional with defaults:

```toml
[cloud]
stop_behaviour = "save"          # "save" | "shutdown"
[network]
public_range = "198.19.0.0/16"
[storage]
data_folder = 'C:\ProgramData\hlab\data'
[resources]
reserve_ram_mb = 4096
reserve_disk_gb = 50
[certificates]
trust_ca = false
[logging]
level = "info"
```

## Cloud start and stop

- Start (`hlabd` service start): read settings, `hostnet.Check` (abort on a
  problem with a status message), open store, create switch and appliance
  if missing, create `server-types.custom.json` if missing, open the hlab CA (created if missing) and renew its CRL,
  apply `hostnet.TrustCA` when `trust_ca` is on (a failure is a status
  problem, not an abort), start appliance, `hostnet.Up`, serve the Hetzner API, push agent document,
  restore servers and the storage VM (a stored server whose VM is missing, as after a KeepData uninstall, is first recreated from its kept disk; resume saved ones; power on those marked running), push the storage document
  in the background with retries (also when only the `storage` folder is left, so an orphaned storage VM is deleted), start
  the management API and scheduler (with the weekly `crl` job), set status `running`.
  The start has an overall deadline of 1 hour, the first agent document
  push 2 minutes and the server restore 10 minutes; a start past a
  deadline fails, writes `stopped` with the error and tears down.
- Stop (SCM stop or `SERVICE_CONTROL_PRESHUTDOWN` at Windows shutdown):
  stop jobs, end every fault (`faults.Manager.EndAll`; not at a Windows
  shutdown, where the next cloud start undoes what is left), close the log followers' `Done`, stop the APIs, record which servers ran, then per `stop_behaviour`
  (read again from settings.toml; overridden once by the file
  `uninstall-stop` in the state folder, which hlabd reads and deletes:
  "off" skips halting the servers, "shutdown" replaces the configured
  behaviour) save or
  shut down every running VM (Shutdown integration service, 60 s, then
  hard off), then the storage VM the same way (before a shutdown hlabd
  sends it the storage job `trim`, 5-minute deadline, a failure is logged)
  and, when it is off, compact its data disk with `CompactDisk` (a failure is logged; skipped
  and logged with `save`, at a Windows shutdown and with the "off"
  override), stop the appliance, `hostnet.Down`, close store. At Windows
  shutdown `vmms` runs before hlabd in `PreshutdownOrder` and already
  applies each VM's `AutomaticStopAction` (set at the last cloud start on
  Off and Saved VMs; Hyper-V refuses a change on a running VM); hlabd's
  preshutdown handler changes no VM and no stored status and runs
  `hostnet.Down`.
  hlabd sets its preshutdown timeout to 180 s
  (`SERVICE_CONFIG_PRESHUTDOWN_INFO`).

## Linux host

Milestone 2. Everything in this document holds on Linux as well unless
this section says otherwise: the API, the store and its schema, the
resource modules, actions, faults, cidata, the catalog, the appliance, the
storage VM, the guest integration, the management API and the tray
frontend are the same code. `%ProgramData%\hlab` reads as `sysint.Paths`.
Sources and versions: `research/linux-host.md`.

### One code base (phase 31)

- `internal/cloud` (the composition of hlabd) carries no build tag and
  imports no platform package. `cmd/hlabd` passes it one value:

  ```go
  type Host interface {
      NewHostNet(stateDir string) hostnet.HostNet
      NewPlatform(dataDir, switchName string) (platform.Platform, error)
      Listen() (net.Listener, error)   // management API
      FreeDisk(dir string) (uint64, error)
      Uplink(a transit.Addrs) Uplink   // phase 32, additive
  }
  ```

  `Uplink` says where hlabd listens (`APIListen`, `ConsoleListen`), the
  backends the agent proxies to (`APIBackend`, `ConsoleBackend`) and
  whether the appliance gets a user-network NIC (`UserNet`). On Windows it
  returns the transit addresses as before; on Linux `127.0.0.1:8780`/`8781`,
  backends at `10.0.2.2` and `UserNet` true.

  It is `cloud.Deps.Host`, next to `Deps.Paths`; the platform and host
  network are created at every start, because the data folder comes from
  the settings. Uninstall stays in `cmd/hlabd`.

  `cmd/hlabd` and `cmd/hlab` each have a `main_windows.go` and a
  `main_linux.go`, `cmd/hlab-tray` a `host_windows.go` and a
  `host_linux.go`; they build the `cloud.Host`, the
  `sysint.ServiceControl`, `sysint.ServiceHost` and the management dialer
  from `sysint/windows` or `sysint/linux` (on Linux, phase 31 only has the
  dialer and a refusing service control, and hlabd exits without a cloud).
  Everything in `platform/hyperv`, `hostnet/windows` and `sysint/windows`
  carries the `windows` build tag, everything in the Linux packages
  `linux`.
- Added to `platform.Platform` (both implementations):
  `DiskExt() string` (`"vhdx"` | `"qcow2"`; every shared package builds
  disk file names with it, none writes `.vhdx`), and
  `ImportImage(ctx, src string, format string, dst string) error`
  (format `raw` | `qcow2`, the verified download; replaces the VHD footer
  step in `internal/images` and the `ConvertToDynamic` assertion: Hyper-V
  converts as before, QEMU runs `qemu-img convert -O qcow2`).
- Optional interface for a hypervisor that speaks RFB itself:

  ```go
  type ConsoleDialer interface { // platform/qemu
      DialConsole(ctx context.Context, vm string) (conn net.Conn, password string, err error)
  }
  ```

  `internal/console` relays the WebSocket's binary frames to `conn` when
  the platform is a `ConsoleDialer`, and keeps its own RFB server for a
  `platform.Console` (Hyper-V). Token, wss endpoint and the response of
  `request_console` are the same; the password in the response is the
  one `DialConsole` returns.
- Contracts reworded without changing Hyper-V's behaviour: `Segment`
  means "public, isolated from other guests", "the appliance's port" and
  "access port of VLAN n" or "trunk"; `NICSpec.DenyMACs` and `SetNICDeny`
  may be a no-op where the segment already isolates; `SetStopAction` is a
  no-op where hlabd itself saves the VMs at a host shutdown;
  `CreateDisk`'s `page83` is "the disk identity the guest sees";
  `CompactDisk` may be a no-op.
- `hostnet.Problem` codes are per host; shared code treats them as opaque
  apart from `Fatal`. `HostNet.WatchWSL` is a no-op on Linux; WSL trust
  removal is part of the Windows `uninstall.Host` only.
- `internal/profile` holds the names of the profile table below per
  platform (`profile_windows.go`, `profile_linux.go`; Linux adds `Group`
  and `Socket`), and `internal/settings` takes its default data folder
  from `profile.DefaultDataFolder()`; neither contains a path of the other
  platform.
- The store schema does not change. Disk paths stored in records stay
  absolute paths with the extension of the platform that wrote them, so a
  v0.1.0 state on Windows is read as it is (PLAT-03). A state is never
  moved between platforms.
- `internal/disks` builds every disk file name (`Server`, `ServerRescue`,
  `Volume`, `Image`, each from data folder, ID and `Platform.DiskExt()`,
  and `ImageGlob`); no other package writes a disk extension.
  `images.Options` takes `Import` (the platform's `ImportImage`) and
  `Ext` instead of a converter.
- Until phase 44 the user ran the Windows end-to-end tests on a Windows
  machine: `/wcc:project` stopped Build after phase 31 for the first
  run, phase 38 asked for the second (PLAT-02). From phase 44 the Windows run happens in the
  Windows VM of the test machine ("End-to-end tests on Linux").

### Profiles on Linux

| | `release` | `dev` |
|---|---|---|
| Unit | `hlabd.service` | `hlabd-dev.service` |
| Group | `hlab` | `hlab-dev` |
| Management socket | `/run/hlab/hlab.sock` | `/run/hlab-dev/hlab.sock` |
| Config, state, logs | `/etc/hlab`, `/var/lib/hlab`, `/var/log/hlab` | `/etc/hlab-dev`, `/var/lib/hlab-dev`, `/var/log/hlab-dev` |
| Shipped catalogs and agent binary | `/usr/share/hlab/catalog`, `/usr/lib/hlab/hlab-agent` | `catalog/` and `bin/` of the working copy |
| Bridge, host link, TAP prefix, nftables table, VM name prefix | `hlab`, `hlab-host`, `hlab-t`, `hlab` | `hlabdev`, `hlabdev-host`, `hlabdev-t`, `hlabdev` |

`sysint.Paths` on Linux: Config `/etc/hlab`, State `/var/lib/hlab`
(`state.db`, `status.json`, `hostnet-restore.json`), CA
`/var/lib/hlab/ca` (key mode 0600 root), Logs `/var/log/hlab`, Catalog
the shipped catalogs (`/usr/share/hlab/catalog`, as on Windows), Programs `/usr/lib/hlab`; default data folder
`/var/lib/hlab/data`. `/etc/hlab` and its files are `root:hlab` mode
2775/0664, because the tray writes `settings.toml` and the custom catalog
files itself, as on Windows; `/var/lib/hlab` is `root:hlab` 0750 and
`status.json` and the logs are group-readable.

### platform/qemu

- One QEMU process per VM, child of hlabd, running as root:
  `qemu-system-x86_64 -machine <pinned q35 type>,accel=kvm|tcg -cpu
  host|max -display none -S`, legacy BIOS (QEMU's own SeaBIOS, no
  pflash drives and no firmware files of hlab's own), one
  `virtio-scsi-pci` controller, QMP on a Unix socket in the VM's
  folder (`-chardev socket` plus `-mon mode=control`, which every QEMU
  from 9.0 accepts; `-object monitor-qmp` exists only from QEMU 11), VNC on a
  Unix socket there (`vnc.sock`, `password=on`), std `VGA` at `pcie.0`
  `addr=0x1` and `qemu-xhci` at `0x2` with a `usb-tablet` (these two PCI
  addresses are reserved; root ports start at `0x10`). hlabd starts the
  guest with `cont`. `DialConsole(ctx, vm) (net.Conn, password, error)`
  (`platform.ConsoleDialer`) sets a random 8-character VNC password with
  `set_password` (`connected: keep`) and `expire_password +60`, then
  dials `vnc.sock`; NotFound for an unknown VM, InvalidState when it is
  off. Powering off or saving a VM ends its QEMU process, so an open
  console closes with it.
  Every VM boots this way, servers and hlab's own, because Hetzner's
  x86 cloud servers do (E77); no image has a boot mode of its own. Windows
  stays on Generation 2 VMs, so UEFI with Secure Boot.
- A small QMP client of our own (`platform/qemu/qmp`): greeting,
  `qmp_capabilities`, commands by `id`, events demultiplexed by a reader
  goroutine, a deadline on every command and every awaited event.
- The VM folder `<data>/vms/<name>/` holds `vm.json`: machine type,
  accelerator, CPU model, QEMU version, and every device with its `id`,
  bus and address. It is the VM's definition (QEMU has no registry): the
  command line is always built from it, `CreateVM`, `AttachNIC`,
  `AttachDisk`, `SetDVD` and `SetBootOrder` write it, and `VMs(prefix)`
  lists the folders. A VM is Off when no process holds its QMP socket.
  Stale QEMU processes of the profile (pid files in the folders) are
  ended at cloud start.
- Every VM has COM1 on a null backend (`-serial null`): Debian 12 hangs
  at boot without a serial port (E76), as on Hyper-V.
- Devices: disks are `scsi-hd` on `scsi0.0` with `scsi-id=0,lun=<lun>`
  and `-blockdev` nodes (qcow2 over file, `discard=unmap`); the DVD slots
  are `scsi-cd`: slot 0 (cidata) at `scsi-id=0,lun=100`, slot 1 (user
  ISO) at `scsi-id=1,lun=0`, always present and empty until a medium is
  inserted (chosen when OVMF never booted LUN 101, E71; SeaBIOS boots it
  there too, E81); its boot index follows
  the boot order, changed on a running VM with `qom-set` and applied at
  the next reset (E82); the rescue disk is not a SCSI disk on Linux (chosen
  when OVMF booted only LUNs 0-7, E52; kept under SeaBIOS so the guest sees
  the same disks, E80), so `AttachDisk` with the rescue LUN 63
  attaches it as `virtio-blk` on a reserved root port (the guest sees `/dev/vda`, the server disk stays the
  first SCSI disk); every disk, DVD and the rescue disk gets
  `bootindex` = its position in the boot order plus 1; NICs are `virtio-net-pci` on pre-created `pcie-root-port`s
  (hot-plug needs them), each on a TAP device the platform creates.
  Hot-add and hot-remove are `blockdev-add`/`device_add` and
  `device_del` (wait for `DEVICE_DELETED`) then `blockdev-del`/`netdev_del`.
- Disk identity: a disk created with a `page83` identity (volumes) gets
  `vendor=HC,product=Volume,device_id=<volume id>` and no `wwn`, the
  volume ID being the last 6 bytes of `page83`; the guest then shows it
  as `/dev/disk/by-id/scsi-0HC_Volume_<id>` by itself. The vendor-data
  volume hook, shared by both hosts, recognises this identity next to the
  Hyper-V one.
- Disks: `CreateDisk` and `CreateChildDisk` are `qemu-img create -f qcow2`
  (with `-b <parent> -F qcow2` for a copy-on-write child; a full copy is
  `qemu-img convert`; a new disk without parent of 1 TiB or more gets
  `cluster_size=2M`, so a guest's fstrim does not allocate all L2
  tables), `ResizeDisk` is `qemu-img resize` on a stopped and
  `block_resize` on a running VM, `Snapshot` is `blockdev-backup` with
  `sync=full` to a new qcow2 on a running VM and `qemu-img convert` on a
  stopped one, `SetDiskIOPS` is `block_set_io_throttle` on the device `id`
  `dev-<id>` with `iops`=max, `iops_size`=8192 (only with a limit) and all
  other limits 0; 0 removes the limit. The limits are held in memory per VM
  and disk and re-applied after every QEMU start before `cont` and after a
  disk is plugged in again. `CompactDisk` rewrites the detached qcow2 with
  `qemu-img convert` to a temp file and renames it over the original.
- Power: `PowerStop` is `quit`, `PowerShutdown` `system_powerdown`,
  `PowerReset` `system_reset`, `PowerPause`/`PowerResume` `stop`/`cont`.
  `PowerSave` is `stop`, `migrate` to `<vm folder>/state` (file channel,
  `multifd` and `mapped-ram`, written as `state.tmp` and renamed when
  complete) with `<vm folder>/state.json` next to it (accelerator, CPU
  model, machine type, QEMU version, size), `quit`; `PowerStart` of a Saved VM starts
  QEMU with `-incoming defer`, runs `migrate-incoming` and `cont` and
  deletes the state file. A state whose recorded accelerator, CPU model
  or machine type no longer fits, or whose load fails (a `failed` migration status, or the
  QEMU process ending, which a damaged file causes, E54), is deleted and
  the VM boots from its disk; `Power` returns `platform.ErrStateDiscarded`
  next to success, which the servers module writes to the log and to a
  finished `start_server` action with error `saved_state_discarded`; the
  appliance and the storage VM only log it (LLIFE-04). `SetStopAction` is a no-op: at a host
  shutdown hlabd gets SIGTERM and runs the same stop as `hlab cloud stop`.
- KVM: chosen at every VM start (`ChooseAccel`): used when `/dev/kvm`
  opens and the setting `[cloud] kvm` is true (passed through the
  optional interface `platform.Accelerator`, `UseKVM`); otherwise
  `accel=tcg` with `-cpu max`, and `HostResources` reports
  `Accelerated: false`, from which the cloud (`applyKVM` after the
  platform is created) adds the non-fatal problem `kvm_missing` to
  `/mgmt/v1/status`.
- Metrics: `query-blockstats`, TAP counters from netlink and the CPU time
  of the QEMU process.
- Network: `EnsureSwitch` creates the VLAN-aware bridge and the veth pair
  to the host link; `AttachNIC` creates a TAP, enslaves it and sets its
  port: public guest ports and the host's port `isolated on` in the
  default VLAN, the appliance's public port not isolated, private ports
  `isolated on` with `pvid <vlan> untagged`, the appliance's trunk port
  not isolated with VLANs 2-4092 tagged. Isolation holds per port across
  VLANs, so `DenyMACs` is not needed (E50). A table `bridge <tag>` in
  nftables drops, in the prerouting hook, frames from a guest port whose
  source MAC is not the port's.
  All through `vishvananda/netlink` and `google/nftables`.

### hostnet/linux

- `Up`: address `198.19.0.2/30` on `hlab-host`, route public range via
  `198.19.0.1` (route protocol 98, so `Down` finds it), names (below).
  No IP forwarding, no NAT and no firewall rule on the host: the host
  only originates traffic to the guests.
- The appliance's way out and its way to hlabd do not cross the host's
  firewall: the appliance has one more NIC on QEMU's user-mode network
  (`-netdev user`). Its default route goes there, so servers reach the
  internet through the appliance and QEMU's own sockets; and the agent
  proxies the API and console ports to the user network's host address
  (`10.0.2.2`), which QEMU delivers to `127.0.0.1`. On Linux hlabd
  therefore listens on `127.0.0.1:8780` and `:8781`, and the agent's
  backends are `10.0.2.2:8780`/`:8781`, both from `cloud.Host.Uplink`
  (`transit.Addrs` is unchanged). The NIC is part of the appliance's
  `VMSpec` (`UserNet bool`, Linux only, MAC `02:48:4c:00:00:03`), written
  to the seed through `cidata.Interface.DHCP4` (`dhcp4` and `optional`),
  and `agentapi.Config.Uplink` carries its MAC; the agent takes the proxy
  target from its seed as before. With an
  uplink of this kind the agent masquerades the guests' traffic on it
  and drops every forwarded packet to the user network itself
  (`10.0.2.0/24`), so no guest reaches a service on the host's loopback,
  hlabd's listeners included (E49); only the agent's own proxy connects
  there.
- `Check`: range collision as on Windows; the other profile running;
  missing prerequisites (`qemu_missing`, `qemu_img_missing`,
  `qemu_too_old` for a QEMU below `platform/qemu.MinVersion` or with an
  unreadable version, `kernel_feature_missing` for bridge VLAN filtering,
  TAP or nftables for bridges), all fatal, several reported together in
  one refusal, one line each; `firewall_blocks` (returned by `Up` as a
  `hostnet.ProblemError`): when
  `br_netfilter` passes bridged frames to a forward chain that drops
  (ufw, firewalld, Docker), the message names the firewall and the
  command that allows traffic on the bridge (for ufw `sudo ufw route
  allow in on hlab out on hlab`); fatal only when a TCP probe through
  the bridge to the appliance fails after its start. The probe is TCP
  because ufw lets forwarded pings through while it drops everything
  else, and the per-bridge switch `nf_call_iptables` does not help
  (E60).
- Names, behind `SetZones` and `DNSServers`, chosen at `Up` in this
  order (`DetectMode` in `hostnet/linux`, a pure function of the `ResolverFacts` it
  reads):
  1. `resolved`: `org.freedesktop.resolve1` answers on D-Bus and
     `/etc/resolv.conf` is its stub: `SetLinkDNS(hlab-host, 198.19.0.1)`
     and `SetLinkDomains` with every zone as routing-only domain, no
     default route; re-applied when resolved restarts; `RevertLink` at
     `Down`. Only hlab's names go to hlab.
  2. `networkmanager` (NetworkManager owns `/etc/resolv.conf`, no
     resolved) and 4. `direct`: hlab writes a regular `/etc/resolv.conf`
     with `198.19.0.1` as the only nameserver, records the original
     (content and mode, symlink target, or absence) in
     `hostnet-restore.json`, rewrites its file every 5 s if another
     program changed it, and `Down` or the next start restores the
     original exactly. 3. `resolvconf` (openresolv only): one exclusive
     entry `resolvconf -x -a <tag>-host`, removed with `resolvconf -f -d`
     at `Down` or the next start; the record holds a `resolvconf` flag
     and the previous content, kept only for `DNSServers`. All names go
     through the appliance, which forwards what is not hlab's.
  `DNSServers` reads the real upstream servers before anything is
  changed. In mode `resolved` it returns `10.0.2.3`, the user network's
  own forwarder to the host's resolver. In the other modes, where the
  host's resolver file points to hlab while the cloud runs, it returns
  the servers that file named before, a server on `127.0.0.1` as
  `10.0.2.2`.
  The package ships `/usr/lib/NetworkManager/conf.d/90-hlab.conf` that
  makes NetworkManager leave hlab's links alone.
- `TrustCA`: writes or removes
  `/etc/ca-certificates/trust-source/anchors/<tag>-ca.crt` and runs
  `update-ca-trust`; on a host that has `update-ca-certificates` instead
  (Debian family) the file is
  `/usr/local/share/ca-certificates/<tag>-ca.crt` and that tool runs,
  with `--fresh` after removing (DEB-06). The store is chosen by which
  tool exists, in one function. Browsers with their own store are not covered; the
  status text and the documentation say so.
- Everything hostnet creates carries the profile's tag in its name
  (bridge, links, nftables table, route protocol, trust anchor file), so
  `Down` and the cleanup find it without the state file.

### sysint/linux

- hlabd is a plain program: `ServiceHost.Run` is a signal loop (SIGTERM
  and SIGINT run `stop` with `StopRequested`, also at a host shutdown,
  so the stop behaviour applies; `StopHostShutdown` is Windows only),
  paths and names come from the profile,
  and it creates its management socket itself (`/run/hlab/hlab.sock`,
  `root:<group>` 0660). When `$NOTIFY_SOCKET` is set it writes `READY=1`,
  `STOPPING=1` and, while VMs are being saved, `EXTEND_TIMEOUT_USEC`
  there; nothing else of systemd is used by hlabd itself.
- The package's unit: `Type=notify`, `KillMode=mixed` (so a stop signals
  hlabd and not the QEMU processes), `TimeoutStartSec=infinity` (a
  `systemctl daemon-reload` during the start drops the extension hlabd asks
  for, and systemd would end the start), `TimeoutStopSec=180`, ordered after
  the network, local file systems and the resolver, no `[Install]`
  section (LLIFE-06).
- `ServiceControl` (hlab and tray): with systemd, `StartUnit`, `StopUnit`
  and the unit's `ActiveState` over the system D-Bus without interactive
  authorization. The package's polkit rule
  (`/usr/share/polkit-1/rules.d/49-hlab.rules`) answers yes for members
  of the group for exactly this unit and the verbs start, stop and
  restart. A refusal becomes `sysint.ErrNotPermitted`, which `hlab` and
  the tray show as "you are not in the group `hlab`; run `sudo usermod
  -aG hlab <user>` and log in again" (LLIFE-02); root is always
  permitted, so `sudo hlab ...` works. Without systemd `ServiceControl`
  reports that this package supports systemd only; another init system
  brings its own implementation behind the same interface.
- `ListenManagement`/`DialManagement`: the Unix socket above; a refused
  dial (EACCES/EPERM) is `ErrNotPermitted` too, and `mgmtclient` passes
  it on instead of reporting the cloud as not running. The text comes
  from `sysint.GroupHint(group, user)` and `sysint.JoinCommand(group,
  user)` (`sudo usermod -aG <group> <user>`); `linux.InGroup()` tells
  whether the group is among the process's groups (root always counts),
  so the tray keeps its notice until the user logs in again.
- Start parameters (such as the confirmation to discard state): systemd's
  `StartUnit` passes no arguments, so `ServiceControl.Start` writes them
  to `<Config>/start-params` (group-writable, 0660; the config folder is
  `root:<group>` with setgid), and hlabd reads and deletes the file at
  start; an empty list removes it.
- No `Installer` on Linux: the package installs the release files, and
  for the dev profile `scripts/dev-setup.sh`, run once with `sudo`,
  writes everything itself and needs no built program:
  `hlabd-dev.service` pointing at `bin/hlabd` of the working copy, the
  group `hlab-dev` with the calling user as member, its polkit rule, the
  folders of the dev profile, the root-owned wrapper
  `/usr/local/libexec/hlab-dev-mount` (`mount <options> <unc> <name>`,
  `umount <name>`; only `-t cifs` below `/run/hlab-dev/mnt`, names with
  `/` or a leading dot refused), and `/etc/sudoers.d/hlab-dev`, which lets
  members of `hlab-dev` run that wrapper without arguments and without a
  password (sudo-rs refuses argument wildcards, E148), for the end-to-end
  test of LHOST-10 only. Phase 31 delivers the script; the user runs it before
  phase 32. `scripts/dev-setup.sh --remove` takes all of it away again.
- `hlabd uninstall-cleanup` on Linux: stop the unit (waiting up to
  3 min for it to stop), `hostnet.Down` with what
  `hostnet-restore.json` records, remove the trust anchor through
  `TrustCA`, end and remove the profile's VMs and bridge, remove `/run/hlab`, then print
  the one command that deletes the data: `sudo rm -rf /etc/hlab
  /var/lib/hlab /var/log/hlab`, the configured data folder when it lies
  outside `/var/lib/hlab` (quoted for the shell), and
  `~/.cache/hlab-tray ~/.local/share/hlab-tray` of the calling user. It
  always keeps the data. The `.deb` passes `--purge-list <file>`: the run
  then writes `/var/lib/hlab/purge-paths` for `apt purge` (see
  "Package") and prints that `sudo apt purge hlab` deletes the kept data
  instead of the delete command. The list holds config, state and logs,
  the tray folders of the calling user and of every member of the group
  hlab, and for a data folder outside `/var/lib/hlab` hlab's own
  subfolders there plus the folder itself only if empty; never `/` or a
  relative path.

### Tray on Linux

- The same `cmd/hlab-tray` and frontend, built with Wails on GTK4 and
  WebKitGTK 6.0 (cgo). The tray icon is a StatusNotifierItem with its
  menu; windows open where the compositor places them (Wayland does not
  let a program position them); single instance and file dialogs come
  from Wails (session D-Bus, desktop portal). Icons are PNG on Linux.
- `internal/bridge` takes the console origin per platform instead of
  one constant: the webview's origin is `wails://localhost` on Linux and
  `wails.localhost` on Windows (E59). The check compares the whole
  origin, scheme included, so a browser page on `http://localhost` is
  not let in.
- Build: plain `go build` with cgo and no build tags (GTK4 and WebKitGTK
  6.0 are the default of the pinned Wails version); `main.go`, the
  icons (`.ico` on Windows), the tray refresh and window raise
  (`tray_linux.go`, `tray_windows.go`) and the WebView2 options are the parts of
  `cmd/hlab-tray` that are per platform today (E59).
- Wails v3.1.0 workarounds on Linux: the tray label `HLab` is set before
  `Run` (the item's `Id` is fixed then); the menu is handed over again with
  `SetMenu` instead of `menu.Update` (which freezes the D-Bus menu); the
  icon is set again after the tooltip (Plasma re-reads only on a new
  icon); a window shown but not focused is hidden before it is shown,
  so KWin raises it (E104, E105, E107). `Linux.ApplicationID` is
  `com.webcodingcat.hlab-tray` in both profiles, the Wayland app_id of
  every tray window; the window icon comes from the `.desktop` file of
  that name, not from Wails; `Linux.ProgramName` stays `hlab-tray`, which
  names the WebKitGTK data and cache folders (E119 to E122).
- Tests: the frontend runs in Playwright's Chromium against the tray's
  e2e build in Wails server mode (`-tags e2e,server`, `CGO_ENABLED=0`),
  which serves the frontend and the bound services on `127.0.0.1` at the
  port in `HLAB_E2E_SERVER_PORT`, starts the cloud poll directly
  (server mode never fires ApplicationStarted) and admits the origin
  `127.0.0.1:<port>` at the console proxy and replaces the clipboard by
  an in-memory one that `TrayTest.SetClipboard` sets; the fixture posts
  bound calls to `/wails/runtime` (E102, E103) (LUI-02, LUI-03, UI-19). One native test
  starts the GUI e2e build in the user's Plasma Wayland session, reads
  its StatusNotifierItem and D-Bus menu with godbus and finds its window
  through a KWin script (E104, E106) (LUI-01). Windows keeps the CDP path.
- Desktops (phase 41): the tray runs under the session the desktop
  starts, Wayland or X11; under X11 the window class is `hlab-tray`
  (E156), so the `.desktop` file says `StartupWMClass=hlab-tray`, and
  GTK4 sets the window icon from the icon named like the application ID. At start the tray asks the
  session bus whether a StatusNotifierWatcher
  (`org.kde.StatusNotifierWatcher`) with a registered host exists,
  waiting a few seconds for a desktop that is still starting. Without
  one it opens the main window directly and shows a notice in it that
  names what to install (the AppIndicator extension on GNOME, the
  status applet on MATE); closing the last window then ends nothing,
  the tray stays reachable through its menu entry. The decision (host
  present or not, which hint for which desktop from
  `XDG_CURRENT_DESKTOP`) is a pure function with its unit test
  (DUI-05); the D-Bus query is glue.

### Package

- One package `hlab`, `PKGBUILD` and `hlab.install` in `packaging/arch/`,
  packaging release-profile binaries that `tools/package` builds
  (`task build` builds the dev profile); `task package` runs
  `makepkg`. Depends on `qemu-system-x86`, `qemu-img`,
  `gtk4`, `webkitgtk-6.0`, `libx11` (Wails links it also under
  Wayland, E59), `polkit`.
- Files: `/usr/bin/{hlab,hlabd,hlab-tray}`, `/usr/lib/hlab/hlab-agent`,
  `/usr/share/hlab/catalog/`, the unit, the polkit rule,
  `/usr/lib/sysusers.d/hlab.conf` (group `hlab`),
  `/usr/lib/tmpfiles.d/hlab.conf` (the folders with their modes), the
  NetworkManager file, `/usr/share/applications/com.webcodingcat.hlab-tray.desktop` and
  the scalable icon twice in hicolor, as `hlab-tray.svg` and as
  `com.webcodingcat.hlab-tray.svg` (GTK4 sets the window icon only from
  the name of the application ID, E157). `settings.toml` is created by hlabd when missing, not shipped.
- `post_install` and `post_remove` run `nmcli general reload conf` when
  NetworkManager is active, ignoring failures, so the NetworkManager file
  takes effect without a restart (E160); `post_install` prints how to join the group (the group itself is
  created by the sysusers hook after it, E58); a failing `pre_remove`
  does not stop pacman, so the cleanup reports what it could not remove
  and the printed command covers it; `pre_remove` runs `hlabd
  uninstall-cleanup` (data kept), which also prints the delete command,
  because only it can still read the settings. An upgrade runs neither; the
  running cloud keeps its old binary until it is stopped.
- Package tests (LPKG-01 to 04, LLIFE-01) run inside an Arch Linux VM
  that the test boots with QEMU from the official Arch cloud image, with
  nested KVM, as root in the VM over SSH; nothing is installed on the
  developer's machine and no root rights are needed there.
- Debian family (phase 39): `packaging/deb/` holds `postinst`, `prerm`,
  `postrm`, the needrestart conffile and the build image's Containerfile
  (the control file is generated by `tools/package`) and takes the unit, polkit rule, sysusers,
  tmpfiles, NetworkManager and `.desktop` files from `packaging/arch/`,
  so both packages install the same files. `tools/package` builds the
  release-profile binaries and the `.deb` inside the `debian:13`
  container (`task package` builds both packages, `package:arch` and
  `package:deb` one each; on a machine without `makepkg`, the Arch one
  is built in `archlinux:base-devel` under rootless podman with
  `--userns=keep-id:uid=1000,gid=1000` on a copy of the tracked files,
  E149). `postinst configure`
  runs `systemd-sysusers` and `systemd-tmpfiles` for hlab's entries and
  prints how to join the group. `postinst configure` and `postrm`
  (remove, purge) reload NetworkManager's configuration as the Arch
  package does. `postinst` acts only on `configure`. `prerm remove` runs `hlabd
  uninstall-cleanup` (data kept) and always ends with success, because
  a failing `prerm` would make `apt` abort the removal (E136); the
  cleanup reports what it could not remove. It also writes the folders of the
  user data to `/var/lib/hlab/purge-paths`, because only it can read the
  settings; `postrm purge` deletes those folders and the file, and
  nothing else (without the file only `/etc/hlab`, `/var/lib/hlab` and
  `/var/log/hlab`). An upgrade runs no cleanup. The package ships no AppArmor
  profile: Ubuntu's own profile for the sandbox of the web view covers
  the tray (E133).
- Debian-family package tests (DEB-01 to DEB-06) run in `test/debpkg`
  like the Arch ones, once in the Debian 13 and once in the Ubuntu 26.04
  cloud image; DEB-02 starts the cloud of the installed package inside
  that VM and reaches one server, with KVM, which both images offer one
  level deeper (E134); the VM gets 8 GB and an 80G disk overlay for it
  (`test/pkgvm` `Config.DiskSize`, default 20G), and the test drives the
  cloud API from the outer host through an SSH tunnel (`VM.Forward`).
- QEMU minimum (DEB-07): the start check that names missing parts
  (LHOST-03) also reads the version of `qemu-system-x86_64`
  (`Probe.QEMUVersion`, compared with `qemu.ParseVersion` and
  `qemu.AtLeast`) and refuses below `platform/qemu.MinVersion` (9.0), or
  when the version cannot be read, with the fatal problem `qemu_too_old`
  and both versions in the message. Nothing in hlab reads the name or release of the
  distribution to decide anything.

### End-to-end tests on Linux

`task e2e` picks the harness of the host: the same tests, with the host
checks (`Get-VM`, routes, NRPT) behind a small `hostprobe` helper with a
Windows and a Linux implementation (QMP and `vm.json`, netlink, the
resolver mode). Tests of requirements that exist on one platform only
carry that platform's build tag. Ansible runs natively. The dev service
is `hlabd-dev.service`; the tests run as a member of `hlab-dev` without
root rights. On Linux `task e2e` runs the suite (`task e2e:suite`, `test/e2e`
only) and then the package tests in
`test/archpkg` and, from phase 39, `test/debpkg` (tags `e2e && linux`,
also alone as `task e2e:package`) one after the other with `-p 1`, so a
test VM never runs beside the dev cloud's tests. `scripts/dev-setup.sh`
and the harness keep to what both families have (`groupadd`, `usermod`,
a file below `/etc/sudoers.d`, systemd); the known differences are the
trust store tool, the package names and that `makepkg` is missing on the
Debian family, so the Arch package is built in its container there.

From phase 42 the full run happens on the test machine (SPEC.md "Machine
prerequisites"): a command creates one development VM per checked system
and runs `task e2e:suite` inside each (TM-01, TM-02,
DEB-10); the package tests run once on the test machine itself. The tray
test of LUI-01 drives KWin and runs only where the desktop is KDE
Plasma; the other desktops are covered by the desktop VMs of phase 43,
which are operated and photographed from the test machine (TM-03 to
TM-05). The Linux VMs are started by QEMU directly from scripts, as the
Windows VM is, each with a QMP socket and a serial socket in its folder
below `~/vm/`; SPEC.md "Machine prerequisites" has the way each system
is installed and the sizes. A development VM gets the commit as the
Windows VM does and runs the end-to-end tests of `test/e2e` without the
package tests. A guest's screen is read and operated through QMP only
(`screendump`, `input-send-event`, `send-key`) by a helper on the test
machine, never by tools inside the guest.

From phase 44 the Windows run happens there too (TM-06 to TM-08; SPEC.md
"Machine prerequisites" has the conditions of the guest). The commands
of the test machine are Task targets with the prefix `tm:`, implemented
by scripts in `scripts/testmachine/`; they run on the test machine only
and keep their VMs outside the repository, below `~/vm/`. `tm:windows:create`
builds the Windows VM from the ISO named by `HLAB_WINDOWS_ISO`;
`tm:windows:e2e` starts it, brings the commit of the checkout into the
guest over SSH (not from GitHub, so a commit that is not pushed can be
tested), runs `task e2e` (whose harness builds) in the guest's desktop session,
shuts the VM down and writes the report. The report is one text file
per system and commit with the counts and the names of the tests that
passed, failed and were skipped, next to the full log; phase 42 uses the
same form for the Linux systems (TM-02). The exit code is 0 only when
no test failed.

For Linux, `tm:linux:create -- <system>` builds one development VM in
`~/vm/linux/<system>` and runs in it the command blocks of
`docs/development/setup.md` marked `<!-- tm: <systems> -->`, which
`go run ./tools/tmguide <system> [guide.md]` prints in order (a marker
applies to the next fenced block only; exit 2 for an unknown system).
`tm:linux:e2e` runs the suite in the VMs and writes one report per
system plus a combined one with `tmreport -combine -commit <sha> -out
<file> <system>=<report>...`; an empty or missing system report counts
as aborted, and the exit code is 0 when all passed, 3 when one aborted,
otherwise 1.

## Extension to the target vision

- Linux hosts of other distribution families: another package format
  next to `packaging/arch/` and `packaging/deb/` with the same files;
  another init system implements `sysint.ServiceControl` and ships its
  service file; a host without polkit keeps `sudo`. The resolver
  detection and the trust store are the two places that differ per
  distribution, each behind one function.
- Further checked desktops (for example MATE): the tray needs a
  StatusNotifierItem host and otherwise opens its window directly;
  nothing in the tray is specific to one desktop.
- Possible later: QEMU below 9.0 (Ubuntu 24.04, Linux Mint 22) needs a
  second way to save the server state behind the same save and resume
  functions of `platform/qemu`, chosen by the QEMU version; a package
  repository serves the same `.deb`.
- Possible later, not ruled out: libvirt would be a third
  `platform.Platform`; containers on the host reaching the servers need
  only routing on the host side.

## Verified assumptions

- Guests isolated from each other on the public segment, host and WSL2 still reach the appliance: confirmed with a private VLAN, refuted with allow/deny-ANY MAC ACLs (E1, E3).
- Ubuntu cloud image (qcow2) and Debian 13 generic (raw) boot on Gen2 with Secure Boot (Microsoft UEFI CA) after conversion in Go plus `Convert-VHD`; NoCloud from a go-diskfs ISO; netplan renders /32 with on-link gateway on both (E2).
- Host route, WinNAT for the public range, NRPT for hlab names, zone apex and reverse zone from host and WSL2: confirmed (E3, E4, E5).
- A chosen VHDX UniqueId appears in the guest's VPD page 0x83; hot-added disks appear without rescan (E6).
- Server disk at LUN 0 stays `sda` when booting a rescue disk at LUN 63 (E7).
- libopenapi-validator validates responses against Hetzner's 3.1.2 description in about 1 ms (E8).
- Wails v3.1.0 ignores WebView2 environment variables; CDP works through `AdditionalBrowserArgs` (E9).
- A non-admin interactive user starts and stops a service whose DACL grants IU RP/WP, using minimal SCM rights (E10).
- Save/resume keeps the guest running; vmms precedes services at Windows shutdown (E11).
