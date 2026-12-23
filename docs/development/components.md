# Components

```
 host (Windows)                                  appliance VM (Debian 13)
 hlab (CLI) --pipe--> hlabd ---- HTTP ---------> hlab-agent
 hlab-tray  --pipe-->   |
                        |  Hetzner API            routes, DNS, API proxy,
                        |  state (SQLite)         nftables isolation,
                        |  HLab CA                firewalls, HAProxy per
                        |                         load balancer
                        |  Hyper-V, host network
                        +---- Hyper-V ----> server VMs (cloud-init seed ISO)
                        +---- HTTP -------> storage VM: hlab-agent --role storage
                                            (btrfs, sshd, Samba, Apache, vsftpd)
```

A client calls `http://api.hetzner.internal/v1`. The name resolves (NRPT
rule on the host) to the appliance at the first address of `public_range`
(`198.19.0.1` by default), whose agent proxies
port 80 to hlabd on the second address, port 8780 (`198.19.0.2:8780`);
[internal/transit](../../internal/transit) derives these addresses from
the range. hlabd keeps the state, drives
Hyper-V and the host network, and pushes the complete network
configuration to the agent as one document after every change. Every
packet of a server passes the appliance.

The server console follows the same path: the agent's DNS answers
`console.hetzner.internal` with the appliance address, whose port 443 the
agent forwards as plain TCP to hlabd's console listener on port 8781: on
Windows the second address of the public range (`198.19.0.2:8781`), on
Linux `127.0.0.1:8781`, which the appliance reaches as `10.0.2.2:8781`
through its user network (`cloud.Host.Uplink`).
[internal/console](../../internal/console) ends TLS there with a
certificate the HLab CA issues in memory at every cloud start, checks
the one-minute, one-connection token before the WebSocket upgrade and
speaks RFB 3.8 to the client: VNC Authentication, Raw encoding, the
DesktopSize pseudo-encoding and changed rectangles found by comparing
frames. The screen, keyboard and mouse come from the optional
`platform.Console` extension, which
[internal/platform/hyperv](../../internal/platform/hyperv/screen_windows.go)
implements over WMI (`Msvm_VideoHead` for the resolution,
`GetVirtualSystemThumbnailImage` for the picture,
`Msvm_Keyboard.TypeScancodes` with scan code set 1 and
`Msvm_SyntheticMouse`), one COM connection per open console. The cloud builds the console service at every start in
[internal/cloud/console.go](../../internal/cloud/console.go); the unit
tests of `internal/console` drive it with a scripted screen.

A platform with its own RFB server implements the other extension,
`platform.ConsoleDialer` (`DialConsole(ctx, vm)`), and the cloud then sets
`console.Config.Dial` instead of `Open`. [qemu](../../internal/platform/qemu/console.go)
sets an 8-character VNC password valid for one minute through QMP and
connects to the VM's VNC socket; `Issue` dials at once, and
[the relay](../../internal/console/relay.go) copies the bytes between the
WebSocket and that connection without parsing them, so on Linux the
client gets whatever encodings it asks QEMU for. A VM that is off yields a
URL whose connection closes; the dialed connection is closed after the
token's minute when unused. A platform with neither extension runs the
cloud without a console.

The appliance has two adapters on the virtual switch. The first is the
promiscuous port of the public segment, a private VLAN in which every
server adapter is an isolated port. The second, the trunk adapter (MAC
`02:48:4c:00:00:02`), carries the VLANs 2 to 4092 tagged; each private
network gets one of them, and each server adapter in that network is an
access port of its VLAN. Each private adapter denies the MACs of the
other members of its network, so servers of a network also talk only
through the appliance. On the appliance every network is a VRF of its
own, so networks with overlapping ranges stay apart.

The storage boxes live in a third kind of VM, `<tag>-storage` (Debian 13,
2048 MB dynamic memory, folder `<data>\storage`), which exists while
there is at least one box.
It sits on the public segment at the second address before the broadcast
address of `public_range` (`198.19.255.253` by default) with the fixed
MAC `02:48:4c:00:00:03`; the appliance routes every box IP to it. Its
`hlab-agent` runs with `--role storage` on port 9100 of that address
([internal/storageagent](../../internal/storageagent)). hlabd pushes the
complete list of boxes and subaccounts with `PUT /v1/storage`; the agent
makes the data disk `data.vhdx` (btrfs, one subvolume with a quota per
box, one chroot per account, snapshots in `.snapshots/<user>/<name>`),
the Unix accounts, the sshd configuration and the protocol services
match it and deletes what the document no longer names. The protocol
services register themselves and are configured at every apply: Samba
([smb.go](../../internal/storageagent/smb.go)), Apache with mpm-itk for
WebDAV ([webdav.go](../../internal/storageagent/webdav.go)) and vsftpd
([ftp.go](../../internal/storageagent/ftp.go)); each renders its files
in a pure function and has a `_linux.go` part that writes and reloads
them. WebDAV and FTPS use the certificate
`*.storagebox.hetzner.internal` that hlabd issues from the HLab CA
([internal/cloud/storage_tls.go](../../internal/cloud/storage_tls.go))
and sends with the document. `POST /v1/jobs` answers `folders`, `usage`,
`snapshot`, `delete-snapshot` and `rollback`
([snapshots_linux.go](../../internal/storageagent/snapshots_linux.go),
[rollback_linux.go](../../internal/storageagent/rollback_linux.go)).
sshd serves internal-sftp
on port 22; on port 23 it runs `hlab-agent storage-shell`, which allows
only sftp-server, scp, rrsync and `borg serve` inside the account's home
([port23.go](../../internal/storageagent/port23.go)), and both ports take
keys from `hlab-agent storage-keys`. The sshd configuration names no account: access follows membership of the Unix groups `hlab-login` (may log in), `hlab-ssh`, `hlab-ssh-ro`, `hlab-write` and `hlab-internal` ([sshd.go](../../internal/storageagent/sshd.go)), which sshd reads at every login, so box and account changes need no sshd reload. The appliance lets only TCP 21,
22, 23, 443, 445 and 50000-50099 through to box IPs and drops traffic
from the host and WSL2 to box IPs that are not reachable externally
([internal/agent/storagebox.go](../../internal/agent/storagebox.go)).

## Programs

| Program | Code | Role |
|---|---|---|
| hlabd | [cmd/hlabd](../../cmd/hlabd) | Windows service and Linux systemd unit; runs the cloud. On Windows its other commands are called by the MSI and `scripts/dev-setup.ps1`: `install` registers the service, `uninstall-cleanup [--keep-data]` removes everything of the profile from the host, `stop-service` stops a running cloud before an upgrade, `remove-user-data` deletes the calling user's tray data, `check-prerequisites [--ui]` lists what the machine lacks. On Linux the only command besides the service is `uninstall-cleanup [--purge-list <file>]`, which the packages run when removing. |
| hlab | [cmd/hlab](../../cmd/hlab), [internal/cli](../../internal/cli) | Management command. `cloud start/stop` use the service controller, the rest the management pipe. |
| hlab-agent | [cmd/hlab-agent](../../cmd/hlab-agent), [internal/agent](../../internal/agent) | Static Linux program in the appliance; it listens on the appliance address that the file `transit` of its seed ISO names: `/32` routes to the servers, API proxy, a plain TCP forward of port 443 to the server console, DNS (see [internal/agent/dns.go](../../internal/agent/dns.go)): authoritative for `hetzner.internal` (with `console.hetzner.internal` on the appliance address), the IPv4 reverse zones of the public range (PTRs from the document) and the users' primary zones, the most specific zone winning, with wildcards per RFC 4592 and CNAME chains followed up to 8 steps; other names, secondary zones included, forwarded to the host's DNS servers, nftables isolation, and the metadata service on `169.254.169.254:80`, which also hands pending root password resets to the guests, collects their confirmations and lists each server's automount volumes at `/hlab/v1/volumes`. Per private network it creates a VLAN subinterface `t<vlan>` of the trunk adapter in the VRF `vrf<vlan>` (table 1000+VLAN) with the network gateway, `/32` routes to the members and their alias IPs, the network's routes, an unreachable default and a metadata listener bound to the VRF; it routes floating IPs to their server's public IPv4. The nftables rules drop forwarded traffic and metadata requests from a server whose source is not one of its addresses: on the public segment its public IPv4 and floating IPs, on each `t<vlan>` its private IP, alias IPs and the destinations of the network routes it is gateway for; each `t<vlan>` has its own conntrack zone; this isolation lives in table `inet hlab`. The server firewalls live in a table of their own, `inet hlab_fw`, replaced as a whole at every push: `CompileFirewalls` turns the document into one filter per server (its public IPv4 and the floating IPs routed to it, the union of the rules of its firewalls, IPv4 prefixes only), and the forward chain, at filter priority + 10, lets packets of established and related connections pass and sends every other packet that leaves the public interface to a filtered address through that server's inbound allow rules, and every packet that arrives on it from a server with outbound rules through its outbound allow rules. It matches only the public interface, so private networks and the appliance's own services (DNS, metadata, API proxy) are never filtered. The `network`, `latency` and `storage_box_unavailable` faults of the document's `Faults` list are the applier `faults` ([faults_linux.go](../../internal/agent/faults_linux.go)), split into a pure planner and the parts that touch the kernel: `PlanFaults` ([faultplan.go](../../internal/agent/faultplan.go)) turns the list into drop rules (cuts and blocked storage boxes; private cuts match `iifname "vrf<vlan>"` with `meta sdifname "t<vlan>"` in input) and per egress device (the public interface and each `t<vlan>`, never a `vrf<vlan>`) HTB classes with a netem child and flower filters by destination and source address, one class per destination server and source group, keyed so that an unchanged class keeps its netem and its random sequence; `TcCommands` ([faulttc.go](../../internal/agent/faulttc.go)) diffs the wanted classes against the applied `TcState` the applier keeps in memory and returns only the `tc` commands that change something (a delay or jitter change without a new seed; with an unknown state, after the agent starts, it deletes the root qdiscs first). The rules live in table `inet hlab_fault` at priority -10, replaced whole on every push and deleted with the last rule; while a loss fault below 100 % is active, GRO, GSO, TSO and LRO are off on the public and the trunk adapter so loss counts real packets. It also runs jobs that need Linux tools on a disk hlabd hot-adds to the appliance (`POST /v1/jobs`): `mkfs` formats a volume, `rescue-prepare` gives a copy of the debian-13 image new partition and filesystem identifiers for the rescue base. Each load balancer of the document gets the network namespace `lb<ID>` ([internal/agent/lb_linux.go](../../internal/agent/lb_linux.go)): a veth to the root namespace for its public IPv4, routed there so the firewalls apply, and while it is in a network a veth into that network's VRF; the root ends all carry `169.254.0.1/32` with onlink routes. In the namespace runs one HAProxy master-worker, whose `haproxy.cfg` [internal/agent/haproxy.go](../../internal/agent/haproxy.go) renders from the document (frontend `fe<port>`, backend `be<port>`, server names are the target keys such as `server:4` or `ip:198.19.0.9`); a changed configuration is checked with `haproxy -c` and loaded through the master CLI. hlabd reads target health and counters every 10 s through the agent's `GET /v1/status`, which answers from HAProxy's `show stat` ([internal/agent/haproxy_stat.go](../../internal/agent/haproxy_stat.go)). |
| hlab-agent `--role storage` | [cmd/hlab-agent](../../cmd/hlab-agent), [internal/storageagent](../../internal/storageagent) | The same binary in the storage VM, installed with the packages of `catalog/storage-debs.json` from its seed ISO; see the storage VM above. The subcommands `storage-shell` (port 23) and `storage-keys` (`AuthorizedKeysCommand`, OpenSSH lines and RFC 4716 blocks) are called by sshd. |
| hlab-tray | [cmd/hlab-tray](../../cmd/hlab-tray), [internal/bridge](../../internal/bridge), [ui/frontend](../../ui/frontend) | Tray program on Wails v3: tray icon (`icons/*.ico` on Windows, `icons/*.png` on Linux: the application icon with a status dot) with its menu and a window with the Svelte frontend (WebView2 on Windows, WebKitGTK on Linux, where the icon is a StatusNotifierItem shown by Plasma), one instance per user and profile. See [The tray program](#the-tray-program). |

## The tray program

[cmd/hlab-tray](../../cmd/hlab-tray) wires the window, the tray icon,
four services of [internal/bridge](../../internal/bridge) and the
services `Files` and `Windows` that the frontend calls by name. The bridge does not
import Wails, so its tests run without a window; `Files`
([cmd/hlab-tray/files.go](../../cmd/hlab-tray/files.go)) holds the native
file dialog (`PickISOFile`) and therefore lives beside the window:

- `Service` forwards `Call(method, path, body)` to the management API
  through [internal/mgmtclient](../../internal/mgmtclient), and edits the
  settings and own server types: it validates with the packages hlabd
  uses ([internal/settings](../../internal/settings),
  [internal/catalog](../../internal/catalog)), writes `settings.toml` and
  `server-types.custom.json` itself and then calls
  `POST /mgmt/v1/settings/reload` while the cloud runs. `Locations` lists
  the catalog's locations for the location checkboxes of an own server
  type, also while the cloud is stopped. `ISOs`, `AddISO`, `UpdateISO`
  and `RemoveISO` do the same for the own ISOs in `isos.custom.json`;
  `ISOs` reads the files and lists the catalog ISOs, every entry of the
  file and why entries are left out, so the Administration's ISOs view
  works while the cloud is stopped. `StorageBoxTypes`,
  `AddStorageBoxType`, `UpdateStorageBoxType` and `RemoveStorageBoxType`
  do the same for the own storage box types in
  `storage-box-types.custom.json` through `AddOwnStorageBoxType`,
  `UpdateOwnStorageBoxType` and `RemoveOwnStorageBoxType` of
  [internal/catalog](../../internal/catalog/storageboxtypes_own.go);
  `StorageBoxTypes` lists the catalog types, the own types with their
  form values and why own types are left out.
- `Cloud` polls every 2 s: the service manager's state, `/mgmt/v1/status`
  while the cloud runs, and `status.json` through
  [internal/cloudstatus](../../internal/cloudstatus) while it is stopped.
  `Tray` maps the state to icon, tooltip and menu; a change goes to the
  window as the event `cloud`. Start and stop go through the service
  manager, like `hlab cloud start/stop`.
- `Logs` follows `GET /mgmt/v1/logs?follow=1` while the cloud runs and the
  log files while it is stopped, and sends the lines to the window in
  100 ms batches as the event `logs`. `Search` and `Older` read the log
  files directly through `logfile.Search` and `logfile.Before` (at most
  1000 lines each), so they work whether the cloud runs or not.
- `Console.Open(wssURL)` ([internal/bridge/console.go](../../internal/bridge/console.go))
  starts a loopback WebSocket proxy for one connection and returns its
  `ws://127.0.0.1:<port>/<random>` URL. The proxy accepts only the origin
  `bridge.ConsoleOrigin` of the platform (scheme included) and the extra
  `ConsoleDeps.Origins`, and dials the console trusting only the HLab CA,
  which it fetches through the management API, so the console window
  works while Windows does not trust the CA. `ConsoleOrigin` names the
  origin of the window per platform (`http://wails.localhost` on Windows,
  `wails://localhost` on Linux), and `ConsoleDeps.Origins` adds more, which
  only the server test build of the tray uses.

On Linux the tray checks once at start whether the session shows tray
icons ([internal/bridge/trayhost.go](../../internal/bridge/trayhost.go)):
`probeTrayHost` in
[cmd/hlab-tray/trayhost_linux.go](../../cmd/hlab-tray/trayhost_linux.go)
asks the session bus for `org.kde.StatusNotifierWatcher` and whether a host
is registered, retrying for up to 5 s. `Windows.TrayNotice()` returns the
notice for the desktop (`bridge.TrayNotice`: GNOME, MATE or other, from
`XDG_CURRENT_DESKTOP`), "" when the icon is shown and always on Windows, and
`TrayNotice.svelte` shows it on top of the main window.

The tray is split by platform: `tray_windows.go` and `tray_linux.go` set
icon, tooltip and menu (Plasma needs all three set again on every change) and
raise the window; `host_windows.go` and `host_linux.go` give the paths, the
management connection and the service manager.

`Windows.OpenConsole(project, id, name)`
([cmd/hlab-tray/windows.go](../../cmd/hlab-tray/windows.go)) opens the
window "Console: <name>" at `#/server-console/<project>/<id>`, or brings
the open one of that server to the front; it keeps one window per server
and closes them all when the tray quits. That route is outside
`views.json` and has no help text; `src/App.svelte` renders it with
[src/views/ServerConsole.svelte](../../ui/frontend/src/views/ServerConsole.svelte),
which requests a console URL through the project proxy, opens the
proxy and loads noVNC (`@novnc/novnc`) with a dynamic `import()`.

"Paste text" in that view types the clipboard into the server. The text
is read in Go by `Windows.ClipboardText` in
[cmd/hlab-tray/windows.go](../../cmd/hlab-tray/windows.go), because the web
view's own clipboard read is denied on Linux and asks on Windows. The pure
[src/lib/pasteKeys.ts](../../ui/frontend/src/lib/pasteKeys.ts) turns the
text into key events of a US keyboard (and lists the characters that have
no key), and the view sends them through noVNC's `rfb.sendKey`, 12 ms per
event. The end-to-end builds of the tray have an in-memory clipboard
instead of the system one, which `TrayTest.SetClipboard` fills
([cmd/hlab-tray/e2e.go](../../cmd/hlab-tray/e2e.go)).

The frontend in [ui/frontend](../../ui/frontend) is Svelte 5 with Vite;
[ui/embed.go](../../ui/embed.go) embeds its build. The views are in
`src/views` and listed in `src/views.json`; the shell has three areas
(project list `#/projects`, project console, Administration
`#/admin/<view>`), routed by `location.hash`.
[src/lib/routes.ts](../../ui/frontend/src/lib/routes.ts) turns routes into
hashes and back; a project console page is
`#/projects/<name>/<section>` for a list, `.../new` for a create form and
`.../<id>/<tab>` for a detail page. `src/state.ts` keeps the current route,
the cloud state and the view titles. The building blocks (top bar, section
sidebar, table, form field, dialogs, toast, help button) are in `src/lib`,
the bridge calls in `src/lib/bridge.ts`.

The project console
([src/views/ProjectConsole.svelte](../../ui/frontend/src/views/ProjectConsole.svelte))
takes its navigation from
[src/lib/consoleNav.ts](../../ui/frontend/src/lib/consoleNav.ts):
`navGroups` holds the sidebar groups Cloud (Servers, Volumes, Storage
Boxes, Firewalls)
and Networking (Load Balancers, Networks, IPs, DNS) and the group
Security without a heading. Each entry lists its views as tabs (Servers:
servers, snapshots, backups, placement-groups; IPs: primary-ips,
floating-ips; DNS: dns; Security: ssh-keys, tokens, certificates) and
opens its first tab; `entryOf(view)` finds the entry of a view.
`SectionSidebar.svelte` renders the groups with a line between them and
collapses a group on a click on its heading; the collapsed groups are kept
in `localStorage` (`collapsedGroups` in `src/state.ts`). The
Administration uses the same component with a flat list.
`SectionTabs.svelte` shows the tabs of the open entry above the open
view's own title row.

Servers, SSH Keys and API tokens are wired in by hand. Every other
section lives in `src/views/<view>/` with the entry component
`Section.svelte` (props `project` and `page`), which renders the title row
with the help button, the "start the cloud" notice while the cloud is
stopped, and then the list, the create form or the detail page by
`page`. The console finds these components with
`import.meta.glob("./*/Section.svelte")`, keyed by folder name. Snapshots
and Backups share `src/views/images/ImageList.svelte` with a `type` prop.
The resource sections reach the project's Cloud API through the
management API's project proxy (`/mgmt/v1/projects/{name}/api/v1/...`,
which faults never affect),
and Storage Boxes its Hetzner API through the second proxy route
`/mgmt/v1/projects/{name}/api/hetzner/v1/...`. They are built from these
parts of `src/lib`:

- `api.ts`: `api` sends one request, `listAll` reads every page of a list,
  `runApi` runs a request under an action toast, and `runOn` does so for
  an action on a named resource. Its toast title comes from
  `actionTitle(type, name, action)` in `format.ts`, for example
  "Network test: Delete", with the type derived from the request path by
  `resourceType`. `hetznerApi`, `hetznerListAll`, `runHetzner` and
  `runHetznerOn` do the same against the Hetzner API; their toasts
  follow the action through the Cloud API's `GET /actions/{id}`.
- `actions.ts`: `runAction` follows the returned action and its next
  actions to the end and shows their progress in a toast (`toast.ts`,
  `Toast.svelte`).
- `DetailPage.svelte` (title row with status, actions menu and tabs),
  `ActionsMenu.svelte`, `FormPage.svelte`, `LabelsField.svelte`,
  `LabelsTab.svelte`, `ProtectionTab.svelte`, `SecretDialog.svelte` (a
  one-time root password) and `LineChart.svelte`; `formErrors.ts` puts an
  API error's field messages under the form fields. `LabelsField.svelte`
  shows the labels as chips in one box; `labels.ts` parses `key=value`
  (`parseLabel`), checks Hetzner's label rules (`checkLabel`) and converts
  between the chips' rows and the API's labels object.
- `serverActions.ts` describes every server action of the actions menu and
  the detail tabs (label, method, path, body, confirmation, whether the
  answer carries a root password); the views in `src/views/servers` only
  render it, so its unit test covers every request.
- [resourceActions.ts](../../ui/frontend/src/lib/resourceActions.ts) does
  the same for the other resources: a `ResourceAction` holds an action's
  label, method, path, body, confirmation (`none`, `plain` or
  `typed-name`), whether it opens a dialog for input first, and an
  optional hint that shows it disabled. `request` turns an entry and its
  input into the request; builders make the common entries (`postAction`,
  `update`, `remove`, `createAt`, `changeProtection`, `changeDnsPtr`).
- `src/lib/resources/<resource>.ts` (volumes, load balancers, networks,
  firewalls, floating IPs, primary IPs, zones, certificates, placement
  groups, images, storage boxes) exports per resource the create form's request
  `create` (images have none), the detail page's actions menu `menu`
  with Delete last, and `tabs`, the actions of the detail tabs and row
  menus by ID. `firewallRules.ts` converts between the rows of the rules
  editor and the API's rules. `storageBoxSubaccounts.ts` and
  `storageBoxSnapshots.ts` hold the requests of the storage box tabs
  Subaccounts and Snapshots, the snapshot plan's body (`planBody`) and
  the snapshots a rollback deletes (`newerThan`). These modules import neither the bridge nor
  the Wails runtime, so their unit tests in `tests/unit` check every
  request without a browser.
- `ResourceActionsMenu.svelte` renders a `menu`: it asks for confirmation
  as the entry says (typing the name for `typed-name`), shows the
  section's input dialog for entries that need input, and runs the request
  under a toast. It and `LabelsTab.svelte` take the prop `hetzner` to send
  their requests to the Hetzner API. `ReverseDnsDialog.svelte` is the shared reverse DNS
  dialog, and `format.ts` formats labels, creation times and ISO names
  (`isoTitle`: the name, or the description of an own ISO) for the
  tables.

A new view needs its ID in `views.json` and in `ViewId` of `src/help.ts`,
its title and area in `src/state.ts` and a help text
`src/help/<view>.md`, which the `?` button shows. An Administration view
also needs its ID in `AdminView` of `routes.ts` and an icon and a
branch in `src/App.svelte`; a project section needs its ID in
`ProjectView` and `projectViews` of `routes.ts` (and in `listOnly` if it
has only a list page, in `noNew` if its `new` route is refused, as for
snapshots and backups), a tab in an entry of `navGroups` in
`consoleNav.ts` (a new entry also needs an icon in
`ProjectConsole.svelte`), and its `src/views/<view>/Section.svelte`; for
its requests, add a module under `src/lib/resources` with a unit test. The build tag `e2e` adds the test hooks of
[cmd/hlab-tray/e2e.go](../../cmd/hlab-tray/e2e.go) (see
[Build and test](build-and-test.md#end-to-end-tests)).

The application icon (a white "H" on a rounded square in the accent
blue), the four tray state icons, the `rsrc_windows_amd64.syso` of each
Windows program that embeds the icon in the EXE, the frontend's
`src/assets/app-icon.svg` and the README banner `docs/images/banner.svg`
are drawn by [tools/icons](../../tools/icons) from one geometry. The
generated files are committed; `task icons` renews them, and `task build`
only links the `.syso` files.

## Packages of hlabd

| Package | Role |
|---|---|
| [internal/cloud](../../internal/cloud) | Start and stop of one cloud: settings, host checks, store, switch, appliance (with its trunk adapter, added at start to an appliance made without one), host network, API, management pipe; the list of resource modules. After the modules recover it sets one NRPT rule per stored zone and starts the shadow check of every public primary zone, whose result the status of the management pipe reports as `shadowing_zones`. Opens the HLab CA (`openCA`, [internal/cloud/ca.go](../../internal/cloud/ca.go)), renews its CRL, serves it without a token at `/hlab/v1/ca.crl` on the API listener and adds the CA to the trust stores while `trust_ca` is on; a failed trust is the status problem `trust_ca`, not a failed start. Runs appliance jobs one at a time (the disk at LUN 1 of the appliance, detached again on every path) and downloads the packages of `catalog/appliance-debs.json` into `<data>\cache\debs` for the appliance's seed ISO. The storage VM ([storage.go](../../internal/cloud/storage.go), [storage_life.go](../../internal/cloud/storage_life.go)): each storage box action calls `applyStorage`, which creates or deletes the VM, waits for its agent and pushes the storage document; at start it powers the VM on and pushes again in the background, at stop it stops the VM before the appliance and compacts `data.vhdx` when the VM is off; before it shuts the VM down it has the storage agent trim the data file system (the storage job `trim`: wait for deleted subvolumes, sync, `fstrim`), so the compaction gives back the space of deleted boxes. Opening the state ([internal/cloud/lifecycle.go](../../internal/cloud/lifecycle.go)) refuses an incompatible state (`state_incompatible`) or one with public IPv4s outside a changed range (`public_range_changed`) unless the start parameter `discard-state` asks for a discard, and records the range of every start. After the first agent push it calls `Restore` of the `Lifecycle` modules; at stop it stops the API and the jobs, reads `stop_behaviour` again, calls `Halt`, then stops the appliance and the host network. At start it creates a missing `server-types.custom.json`, `isos.custom.json` and `storage-box-types.custom.json` with the permissions of settings.toml; `reload` ([internal/cloud/reload.go](../../internal/cloud/reload.go)) applies `logging.level`, the own server types, the own storage box types and the own ISOs while the cloud runs. For the own ISOs ([internal/cloud/isos.go](../../internal/cloud/isos.go)), at start and reload, it reads the file, deletes the `own-*.iso` cache files that no served ISO names and no server has attached, and copies local files into the cache in the background; a failed copy drops that ISO, and every left-out ISO is a line of the status problem `custom_isos`. Every start creates a new `faults.Manager` ([internal/cloud/faults.go](../../internal/cloud/faults.go)) whose `Lookup` finds servers, volumes and storage boxes in the store and locations in the catalog (a volume for `volume_unavailable` or `disk_slow` must be attached) and whose `Effects` come from `faults.Effects` over the run's servers and volumes modules and from a `faults.NetEffects` that pushes the agent document; `PushAgent` fills the document's `Faults` from it after the modules contributed (`netFaults`: a server's public IPv4 and private addresses per VLAN, for a locations target the project's servers in each location, for a storage box its IP), leaving out a fault whose target is gone; the servers, volumes and storage boxes call its `EndTarget` through `Deps.EndFaults` when one is deleted (a volume also when it is detached or resized), the servers module asks `Active` and calls `EndKind` through `Deps.FaultActive` and `Deps.EndFault`, and a stop ends every fault before the API shuts down, except at a host shutdown, where the faults simply go with the process. |
| [internal/api](../../internal/api) | HTTP layer of the Hetzner API: routing under `/v1`, token authentication, read-only guard, JSON checks, error and list helpers. Every response under `/v1` and `/hetzner/v1` gets the default headers `RateLimit-Limit: 3600`, `RateLimit-Remaining: 3600` and `RateLimit-Reset: <now>` before authentication. `Deps.Faults` is an optional layer that runs after token authentication and before the JSON checks; `ByToken` marks a request authenticated by an API token (never one of the management API's project proxy), and `Router.Resources` lists the first path segments of the mounted modules. |
| [internal/faults](../../internal/faults) | Faults of the projects, in memory. `Manager` validates a request per kind (target, parameters with their ranges, seed, duration from 1 s to 24 h), checks the target through the cloud's `Lookup`, refuses a second fault of a kind on a target, chooses a seed below 2^53 when none is given, runs the kind's `Effect.Apply` and ends the fault on expiry (`Undo` first), at `End`, `EndProject`, `EndTarget` and `EndAll`. `api_error` and `rate_limit` act through `Middleware`, the layer of `api.Deps.Faults`: per project a token bucket (the `rate_limit` fault's, or the default of 3600 per hour that never refuses) sets the `RateLimit-*` headers and answers `429 rate_limit_exceeded`, then the `api_error` fault draws on its seeded random source for each request its `only` and `resource` filters match. A kind other than these two needs an entry in `Options.Effects`; without one it is refused as not available yet. [effects.go](../../internal/faults/effects.go) builds the entries of `server_crash`, `server_freeze`, `volume_unavailable` and `disk_slow` over the `ServerInjector` (the servers module: `Crash`, `Freeze`, `Thaw`, `SetSystemDiskIOPS`) and the `VolumeInjector` (the volumes module: `Remove`, `Restore`, `SetIOPS`); `Active` reports whether a kind is listed on a target and `EndKind` ends only that kind. [neteffects.go](../../internal/faults/neteffects.go) is the one effect of `network`, `latency` and `storage_box_unavailable`: it keeps the active net faults, and `Apply` and `Undo` add or remove one and call the push it was given; a failed push removes the fault again and refuses it. |
| [internal/resource](../../internal/resource) | The `Module` interface every resource type implements, and the optional `NetContributor`, `Deleter`, `Reconciler` (make the VM, disk and seed match the stored state), `Scheduled` (time-driven jobs), `Recoverer` (cleans up records an interrupted action left half-made, at cloud start; the servers resume Paused VMs and clear every drive's IOPS limit, the volumes attach the disk of every attached volume again, so nothing a fault did survives an abrupt end) `ActionUser` (receives the action manager to start actions outside a request, as the servers' daily backups do) and `Lifecycle` (`Halt` saves or shuts down the running VMs at cloud stop, `Restore` sets their Hyper-V stop action and resumes or powers on at start what ran; implemented by the servers, whose stored status records which ran). |
| [internal/resources](../../internal/resources) | One package per resource type: actions, locations, datacenters, server types, pricing, images (catalog images and the projects' snapshots and backups), ISOs, SSH keys, placement groups, servers (with snapshots, backups, rescue and ISOs), networks (with the server actions attach, detach and alias IPs), primary IPs, floating IPs, firewalls, volumes, zones, load balancer types, load balancers, certificates, storage box types and storage boxes. Zones keep their RRSets inside the zone's document; every zone action publishes all zones (agent push, then `hostnet` `SetZones` for the NRPT rules) under one lock, and `Shadow` asks the public DNS whether a primary zone outside the private-use suffixes hides a real domain. Servers, primary IPs and floating IPs share `change_dns_ptr` through [internal/rdns](../../internal/rdns); a server's action is applied by the primary IP that holds the address (`SetDNSPtrs`). The other packages reach the servers through hooks of the servers package, which the cloud wires: `VolumeHooks`, `SetPublicIPs` (primary IPs of a new server), `SetNetworks` (networks of a new server), `SetFirewalls` (the server's `public_net.firewalls` and the firewalls of a new server) and `OnDelete` (primary IPs, floating IPs and firewall entries of a deleted server). Firewalls resolve their label selectors at every read and every agent push, so a server whose labels change gets the matching firewalls with the push that follows `PUT /servers/{id}`. The server record holds its network membership; `SyncAdapters` makes the VM's private adapters, their deny lists and the seed match it. The fault injections live in `faults.go` of [servers](../../internal/resources/servers/faults.go) and [volumes](../../internal/resources/volumes/faults.go) and change the VM directly, without an action; the power actions, rebuild and change type check `Deps.FaultActive` for `server_crash` in their work before any Hyper-V call, and the power actions and rebuild end a `server_freeze` through `Deps.EndFault` first. [loadbalancers](../../internal/resources/loadbalancers) is split by feature (create, actions, network, services, targets, status and metrics, reverse DNS, `Contribute` for the agent document); label selector targets resolve when the document is built, and LB-held primary IPs go through `AssignLoadBalancer` of the primary IPs package. [certificates](../../internal/resources/certificates) stores uploaded certificates, issues managed ones through the HLab CA when every domain lies in a zone of the project, and renews them in an hourly job; `UsedBy` (the load balancers) blocks deletion. [storageboxes](../../internal/resources/storageboxes) keeps boxes and subaccounts, assigns each box a public IPv4 and its number `n` (user `u<n>`), builds the storage document (`Boxes`) and the appliance's box entries, and reaches the storage VM through the hooks `Apply`, `Job` and `FreeBytes` of its `Deps`; a delete only finishes after the storage VM confirmed it, and a scheduled job refreshes `stats` every 5 minutes. |
| [internal/actions](../../internal/actions) | Hetzner actions and the worker pools that run their work (storage box actions have a pool of their own, so they do not hold up the others while they wait for the storage VM); `StartAll` starts several actions of one request without them locking each other. |
| [internal/scheduler](../../internal/scheduler) | Runs the jobs of `Scheduled` modules while the cloud runs, with a clock tests can replace; the servers use it for the status watch (every 5 s, which also ends an unused rescue), the metrics sampling (every 10 s) and the daily backups (checked every hour); the load balancers read health and counters every 10 s, and managed certificates are checked for renewal every hour. |
| [internal/metrics](../../internal/metrics) | Keeps the samples of each server's VM in memory for 24 hours and derives Hetzner's cpu, disk and network series from them. |
| [internal/ca](../../internal/ca) | The HLab CA: an ECDSA P-256 root, created at the first start in `%ProgramData%\hlab-dev\ca` (`ca.pem`, `ca.key`, `ca.crl`), that signs 90-day leaf certificates for managed certificates. Every leaf names the CRL URL `http://api.hetzner.internal/hlab/v1/ca.crl`; `RenewCRL` writes the empty CRL, renewed at every start and weekly by the cloud job `crl`. |
| [internal/shacrypt](../../internal/shacrypt) | SHA-512 crypt of root passwords; only the hash leaves hlabd. |
| [internal/store](../../internal/store) | SQLite state: projects, tokens, resources as JSON documents, actions, ID counters. `Open` returns `IncompatibleError` for a schema version it does not know or a file that is no SQLite database; `Discard` renames the file and its `-wal`/`-shm` to `.discarded-<UTC time>`. |
| [internal/discard](../../internal/discard) | `Requested` decides whether a start discards an incompatible state (only with `discard-state`); `Run` does the discard, also for a changed range: renames the state, deletes the profile's server VMs and the folders `disks`, `volumes`, `vms` and `images\image-*.vhdx`. |
| [internal/logfile](../../internal/logfile) | Writer of `hlabd.log` rotating at 10 MB to `.1`..`.5`, and `Tail`, which reads the last lines across the rotated files and follows new ones; used by hlabd, the management API and `hlab logs`. `Search` (case-insensitive text and level filter, newest first, capped) and `Before` (the lines before a given one) read the files backwards in 64 KiB chunks and keep reading a file that is rotated away under its new name; used by the tray's Logs view. |
| [internal/transit](../../internal/transit) | The addresses of host, appliance, API listener, API proxy, console listener, console forward, agent, storage VM and storage agent, derived from `public_range`. |
| [internal/console](../../internal/console) | The server console: `Issue` hands out a console URL and password (kept in memory only), `Serve` checks the token and speaks RFB over WebSocket and TLS, turning keys into scan codes and pointer events into mouse calls of `platform.Console`. |
| [internal/mgmt](../../internal/mgmt) | Management API on the named pipe: status, projects (deletion as an action with its resources), tokens, catalog update, the CA certificate (`GET /mgmt/v1/ca.pem`) and the trust switch (`PUT /mgmt/v1/trust`, which stores `trust_ca` once the trust stores changed), the log (`GET /mgmt/v1/logs[?follow=1]`, the last 1000 lines as NDJSON; followers end when the cloud stops), `POST /mgmt/v1/settings/reload`, and the faults (`GET` and `DELETE /mgmt/v1/faults`, `GET`, `POST` and `DELETE /mgmt/v1/projects/{name}/faults`, `DELETE /mgmt/v1/projects/{name}/faults/{id}`; the status counts them in `faults`). Deleting a project ends its faults right after its tokens are revoked. |
| [internal/catalog](../../internal/catalog) | Loads the shipped catalogs from [catalog/](../../catalog), an updated server type catalog and the own server types; updates the server types from the real Hetzner API. `AddOwn`, `UpdateOwn`, `RemoveOwn` and `ReloadOwn` add, change, remove and re-read own types. For the own ISOs ([isos_custom.go](../../internal/catalog/isos_custom.go)), `AddOwnISO`, `UpdateOwnISO` and `RemoveOwnISO` check and write `isos.custom.json`, `ReloadOwnISOs` re-reads it and leaves out what cannot be served, `OwnISOs` and `AllISOs` return what is served, and `ISOSourceByCacheName` gives the images package the source of an own ISO's cache file. The storage box types come from `storage-box-types.json` plus the own types of `storage-box-types.custom.json` ([storageboxtypes_custom.go](../../internal/catalog/storageboxtypes_custom.go), `ReloadOwnStorageBoxTypes`). |
| [internal/projectname](../../internal/projectname) | Validates a project's display name and derives the project name from it; used by the management API and the tray's create dialog. |
| [internal/labels](../../internal/labels) | Hetzner's label rules and label selectors. |
| [internal/dnszone](../../internal/dnszone) | Hetzner's DNS data rules without API bookkeeping: zone names (Public Suffix List and the private-use suffixes), RRSets and record values (parsed with miekg/dns), SOA serials, and BIND zone file import and export. |
| [internal/rdns](../../internal/rdns) | Reverse DNS entries of an IPv4 or IPv6 /64 owner: Hetzner's default IPv4 PTR, the rules of `change_dns_ptr`, and the effective PTR for the agent document. |
| [internal/images](../../internal/images) | Downloads, verifies and converts system images into cached base disks; downloads and verifies ISOs unchanged, and copies the local file of an own ISO (a `Source` with `Path`, checked against `SHA256` when given; `Options.ISOSource` looks up the sources of own ISOs); prepares the rescue base `rescue-v3` (vhdx on Windows, qcow2 on Linux) once through an appliance job. Every download sends `User-Agent: hlab/<version>` and is tried a second time after an error or a non-200 answer; checksum files may use GNU or BSD lines and may be clear-signed (the signature is not checked). |
| [internal/ipam](../../internal/ipam) | Public IPv4 allocation for servers, primary IPs, floating IPs, load balancers and storage boxes, never the storage VM's address; `Outside` finds addresses outside a changed range, `RecordRange` keeps the range of the last start. |
| [internal/cidata](../../internal/cidata) | Cloud-init seed ISOs for servers and the appliance. A server's vendor-data is multipart MIME, built in [internal/resources/servers](../../internal/resources/servers): a cloud-config part (root login, root password without expiry, `hostname` and `fqdn` set to the server's name, since the seed's meta-data carries no `local-hostname`, and `users: []`, so no image creates its default user) and a shell script part that installs the sshd drop-in, the `hlab-guest` timer for password resets, grown volumes and private adapters attached while the server runs, a cloud-init drop-in that renders the seed's network configuration at every boot, and the udev rule and `hlab-volume@.service` that name volume disks `scsi-0HC_Volume_<id>` and mount automount volumes, so user data with its own `runcmd` or `write_files` cannot drop them. The script writes the guest's Python interpreter (`/usr/bin/python3`, else `/usr/libexec/platform-python`) into the hooks, units and udev rule. `Seed.NoOnLink` leaves `on-link` out of the routes of network-config; the servers module sets it for images whose `os_flavor` does not render with netplan (rocky, alma, centos, fedora, opensuse). An empty user-data or vendor-data is written as `#cloud-config` with `{}`. |
| [internal/disks](../../internal/disks) | The file names of the disks in the data folder (`Server`, `ServerRescue`, `Volume`, `Image`); the extension comes from `Platform.DiskExt()` (`vhdx` for Hyper-V), so no other package writes one. |
| [internal/platform](../../internal/platform), [internal/platform/hyperv](../../internal/platform/hyperv) | VMs, disks (copies, differencing child disks, snapshots of running VMs through a Standard checkpoint, `CompactDisk` through `Optimize-VHD -Mode Full`), adapters (isolated or promiscuous port of the public segment, access port of a private VLAN, trunk; hot add and remove; MAC deny ACLs), DVD drives, boot order, power (with `PowerPause` and `PowerResume` through `Suspend-VM` and `Resume-VM`; `PowerReset` asks Hyper-V for a reset through CIM, asks again for up to 10 s while the guest's own reset is in progress, and counts a VM that booted after the request as reset, see [reset.go](../../internal/platform/hyperv/reset.go)), `SetDiskIOPS` (Hyper-V `MaximumIOPS` of one drive or, with path `""`, every drive of a VM, live, 0 removes the limit), the automatic stop action (`SetStopAction`, which Hyper-V refuses on a running VM), listing VMs by name prefix, deleting the virtual switch, VM samples and host resources; Hyper-V implementation through one PowerShell process. Every VM gets COM1 on a named pipe that hlabd itself serves and drains before each start, with an ACL for SYSTEM, administrators and the VM worker processes only, because the console carries user data output and a pipe Hyper-V creates would be readable by everyone. |
| [internal/hostnet](../../internal/hostnet), [internal/hostnet/windows](../../internal/hostnet/windows) | Host IP, route, NAT, NRPT, firewall rule for the API and console ports, WSL2 forwarding, collision checks, check of the interactive user's `.wslconfig`. `TrustCA` adds or removes the HLab CA in LocalMachine\Root through the Cert* calls ([trust.go](../../internal/hostnet/windows/trust.go)) and in every WSL2 distribution by running `wsl.exe` with the interactive user's token ([trust_wsl.go](../../internal/hostnet/windows/trust_wsl.go)). The interactive user is the user at the console, else the user of the single active Remote Desktop session ([runas.go](../../internal/hostnet/windows/runas.go)); without one the WSL part is retried every 30 s. |
| [internal/agentapi](../../internal/agentapi), [internal/agentclient](../../internal/agentclient) | The documents hlabd pushes to hlab-agent (`Config` to the appliance, `Storage` to the storage VM) with the storage jobs, and the clients that push them. |
| [internal/sysint](../../internal/sysint) | Service, paths, pipe and installer of the operating system; `RemoveService` writes the one-shot stop override `uninstall-stop` that the cloud reads when it halts (`off` skips halting the servers, `shutdown` shuts them down), and `Prerequisites` reads the machine facts for `internal/prereq` without elevation. |
| [internal/sysint/linux](../../internal/sysint/linux) | The Linux counterpart of the Windows system integration: the folders of the profile (`/etc/hlab`, `/var/lib/hlab`, `/var/log/hlab`; `-dev` names for the dev profile), the management socket, a service host (signal loop and `sd_notify`, with extended start and stop timeouts), and a service control over D-Bus that starts and stops the unit through systemd; start parameters reach `hlabd` through a group-writable file in the config folder. |
| [internal/platform/qemu](../../internal/platform/qemu), [internal/platform/qemu/qmp](../../internal/platform/qemu/qmp) | The Linux platform: every VM is a QEMU process (machine `pc-q35`, BIOS boot with QEMU's SeaBIOS, KVM when `/dev/kvm` exists and the setting `[cloud] kvm` allows it) that `hlabd` starts and owns, with a `vm.json` per VM in its folder and its own QMP client for power, state, hot add and remove of adapters and metrics. Adapters are persistent TAP devices on the profile's bridge (access VLAN or trunk); the nftables bridge table lives with the bridge. Disks are qcow2 with child disks; images convert with `qemu-img`. The console is `DialConsole` (see the console paragraph above); IOPS limits are set live through QMP `block_set_io_throttle` and reapplied at every start. |
| [internal/hostnet/linux](../../internal/hostnet/linux) | The Linux host network: `Check` (pure functions over what `ReadProbe` found) lists missing prerequisites and collisions; `Up` adds the host address on a veth link to the bridge and the route to the public range (routing protocol 98), and names of the cloud go to the host resolver in the mode `DetectMode` ([detect.go](../../internal/hostnet/linux/detect.go)) picks at the start: systemd-resolved over D-Bus (reapplied when resolved restarts), NetworkManager, openresolv (`resolvconf`), or, when none applies, a plain `/etc/resolv.conf` that hlab edits and restores; `Down` removes what carries the profile's tag. `TrustCA` writes or removes the HLab CA as an anchor and runs the tool of the distribution: `update-ca-trust` with `/etc/ca-certificates/trust-source/anchors` when it exists, else `update-ca-certificates` with `/usr/local/share/ca-certificates` (removal with `--fresh`) on Debian and Ubuntu. |
| [internal/prereq](../../internal/prereq) | `Missing` turns the machine facts (architecture, Windows build and edition, hardware virtualization, Hyper-V, its PowerShell module, a pending restart) into one English line per missing prerequisite; no Windows calls, so its tests run anywhere. |
| [internal/uninstall](../../internal/uninstall) | On Linux `RunLinux`, called by `hlabd uninstall-cleanup` (which the package runs in `pre_remove`), stops the unit with the "shutdown" override, removes the host network, the CA trust, the profile's VMs and bridge and the run folder, and keeps config, state, logs and data; `DeleteCommand` builds the `sudo rm -rf` line that the cleanup prints. The files of the Arch package are in [packaging/arch](../../packaging/arch), those of the Debian and Ubuntu `.deb` in [packaging/deb](../../packaging/deb); [tools/package](../../tools/package) builds them. With `--purge-list <file>` the cleanup also writes the list of kept files (settings, state, logs, data, the user's tray data) that `sudo apt purge hlab` deletes. On Windows `Run` removes everything of a profile in a fixed order: service, IPv4 forwarding restore, CA trust (thumbprint from `ca\ca.pem` before any file goes), host network, VMs matched by exact name (`<tag>-appliance`, `<tag>-storage`, `<tag>-server-<digits>`), the switch named exactly `<tag>`, files. Every step runs; missing objects are no error, and the error names each existing object that could not be removed. `RemoveFiles` deletes only the folders hlabd creates in a `data_folder` outside the data folder; `RemoveUserData` deletes the tray data of the calling user. |
| [internal/settings](../../internal/settings) | Reads and validates `settings.toml` (including the rules for `public_range`); `Save` rewrites it for the trust switch; `Write` writes the tray's form in place and keeps `trust_ca` from the file. |
| [internal/mgmtclient](../../internal/mgmtclient), [internal/cloudstatus](../../internal/cloudstatus) | Client of the management pipe, used by `hlab` and the tray; reader of the status file `status.json`, which reports a refused or failed start and, while a start runs, its `steps` and the `download` in progress; `hlab cloud start` follows them. |
| [internal/profile](../../internal/profile) | Names of the `release` and `dev` profiles. |

Platform seams: `internal/cloud` has no build tag and imports no platform
package. `cmd/hlabd` (in `main_windows.go`) passes it a `cloud.Host`, an
interface with five methods that make the host network and the platform,
open the management listener, report free disk space and describe the
appliance's uplink (where hlabd listens and how the appliance reaches it). On Linux,
`main_linux.go` builds the Linux host from `platform/qemu`, `hostnet/linux` and
`sysint/linux`; it runs the cloud with the console and listens on `127.0.0.1:8780` (API) and
`127.0.0.1:8781` (console). `platform.Platform`
has `DiskExt()`, the extension of its disk files, and
`ImportImage(ctx, src, format, dst)`, which turns a verified download
(`raw` or `qcow2`) into a base disk; Hyper-V converts it to a dynamic VHDX.
The Hyper-V, Windows host network and Windows system integration packages
carry the `windows` build tag.

Other folders:

- [appliance/](../../appliance): boot files of the appliance VM (cloud-init
  user data, systemd unit that installs the current agent at every boot and
  the packages of `appliance-debs.json`: the xfs packages while
  `mkfs.xfs` is missing, HAProxy while `haproxy` is missing, with Debian's
  own HAProxy service disabled), and of the storage VM
  (`storage-user-data.yaml`, `hlab-agent-storage.service`; the same
  install script installs the packages of `storage-debs.json` while
  `btrfs` is missing).
- [tools/](../../tools): `openapi`, `catalog`, `icons`, `screenshots` and
  `installer`, run by `task openapi`, `task catalog`, `task icons`,
  `task docs:screenshots` and `task installer`; `tmreport` turns the
  `go test -json` log of a test-machine run into its report; `tmguide`
  extracts the command blocks of the developer guide that a
  `<!-- tm: system... -->` marker names for one Linux system; `tmscreen`
  drives and photographs the desktop of a VM over QMP (the tray steps) and
  builds the HTML sheet of the tray run.
- [scripts/testmachine/](../../scripts/testmachine): the test machine's
  commands (`lib.sh` with the SSH helpers, `windows/` with `vm.sh`,
  `create.sh`, `e2e.sh`, the install media and the guest scripts), run by
  `task tm:windows:create` and `task tm:windows:e2e`; `linux/` has the same
  for the five Linux systems: `systems.sh` (the systems table), `media.sh`
  (installer media with checksums), `install.sh` and `install/` (unattended
  installs), `vm.sh` (one QEMU VM), `create.sh` (development VM, run by
  `task tm:linux:create`), `e2e.sh` (the end-to-end suite in those VMs, two
  at a time, `task tm:linux:e2e`), `desktop.sh`, `desktop-prepare.sh` and
  `desktop-guest.py` (desktop base images and run VMs) and `tray.sh` (the
  tray check on all five desktops with one sheet, `task tm:linux:tray`); see
  [Setting up](setup.md) and [Build and test](build-and-test.md).
- [installer/](../../installer): WiX sources of the per-machine MSI
  (`Package.wxs`: files, `PATH`, shortcuts and the custom actions that
  run hlabd) and the setup bundle (`Bundle.wxs` with the theme
  `theme.xml`/`theme.wxl`: WebView2 when missing, the MSI, the checkbox
  that sets `KeepData`). On an upgrade the MSI ends every
  `hlab-tray.exe` and runs `hlabd stop-service` before its files-in-use
  check; the Restart Manager is disabled, so nothing starts the service
  again. Both UpgradeCodes never change; upgrades depend
  on them.
- [internal/apitest](../../internal/apitest): test helper that runs API
  handlers in process and validates every response against Hetzner's
  OpenAPI description; `apitest.ServersDeps` wires the servers module to
  a fake platform.
- [internal/platform/platformtest](../../internal/platform/platformtest):
  in-memory fake of the platform for unit tests, with VM states, host
  resources, samples, injected failures and blocked calls.
- [test/e2e](../../test/e2e), [test/install](../../test/install),
  [test/docs](../../test/docs): end-to-end tests, the elevated installer
  suite (build tag `e2einstall`) and documentation tests. [test/traylaunch](../../test/traylaunch) starts and stops the e2e build of
  the tray program for the UI end-to-end tests and the README screenshots
  and reports its CDP port. [test/testmachine](../../test/testmachine)
  tests the test machine's commands (build tags `testmachine && linux`,
  run by `task tm:test`).

To add an API resource, see [Adding a resource](adding-a-resource.md).
