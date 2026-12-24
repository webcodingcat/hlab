# REQUIREMENTS: hlab

One line per requirement: one checkable capability, its goal in IDEA.md, its
test level. IDs are a category prefix and a number; they never change and
are not reused.

Test levels: `unit` (checked in code), `e2e` (against the real environment
or a browser), `none` (wiring or configuration the tests around it cover),
`manual` (only what no test can judge; the user checks it).

"Client" means the unmodified hcloud CLI, OpenTofu provider
hetznercloud/hcloud and Ansible collection hetzner.hcloud in the versions
SPEC.md names, or newer ones of the same major version. "Hetzner behaviour" means the behaviour described in the
frozen OpenAPI description and Hetzner's API documentation.

## Milestone 1

### API core (`API`)

Behaviour all resource types share; tested once, table-driven over the
resource types.

- API-01 clients reach the API at `http://api.hetzner.internal/v1` from the host, from WSL2 and from servers (goal 1) [e2e]
- API-02 a request without a valid token gets `401 unauthorized`; a valid token selects its project (goal 1) [unit]
- API-03 a read-only token can read everything, every write returns `403 token_readonly` (goal 1) [unit]
- API-04 resources of one project are invisible and inaccessible to tokens of another project (goal 1) [unit]
- API-05 every list endpoint paginates with `page`, `per_page` and `meta.pagination` like Hetzner (goal 1) [unit]
- API-06 every list endpoint filters by `name` and `label_selector` (all Hetzner selector operators) and sorts by the documented `sort` keys (goal 1) [unit]
- API-07 every resource with labels accepts labels on create and update and rejects invalid keys or values with `invalid_input` (goal 1) [unit]
- API-08 every asynchronous operation returns an action whose status and progress move from `running` to `success` or `error`, readable at `/actions/{id}` and the resource's action endpoints (goal 1) [unit]
- API-09 errors use Hetzner's error object and codes, with `details.fields` for `invalid_input` (goal 1) [unit]
- API-10 every response of every endpoint validates against the frozen Hetzner OpenAPI descriptions, `cloud.spec.json` for `/v1` and `hetzner.spec.json` for `/hetzner/v1` (goal 1) [unit]
- API-11 a name that Hetzner requires to be unique per project returns `uniqueness_error` when reused (goal 1) [unit]
- API-12 a resource with delete (or rebuild) protection refuses that operation with `protected` until protection is removed (goal 1) [unit]
- API-13 a second conflicting action on a resource with a running action returns `locked` (goal 1) [unit]
- API-14 a request to an unknown path or with malformed JSON returns `not_found` or `json_error` (goal 1) [unit]

### Projects and tokens (`PROJ`)

- PROJ-01 user creates, lists and deletes projects with the `hlab` management command (goal 1) [unit]
- PROJ-02 user creates a token of exactly 64 characters with permission read or read/write; it is shown only once (goal 1) [unit]
- PROJ-03 user lists and revokes tokens; a revoked token gets `401 unauthorized` (goal 1) [unit]
- PROJ-04 deleting a project deletes all of its resources including VMs and disks (goal 4) [unit]
- PROJ-05 an interactive user without administrator rights runs the management command without an admin prompt (goal 3) [e2e]
- PROJ-06 a project has a display name of 1 to 255 characters, fixed at creation; its name, the key in the management command and API, is derived from it (lower case, ä ö ü ß as ae oe ue ss, other accents dropped, every other run of characters as `-`, no `-` at either end), and a display name whose derived name exists or is empty is refused (goal 1) [unit]

### Catalog (`CAT`)

- CAT-01 the API lists the six Hetzner locations fsn1, nbg1, hel1, ash, hil and sin with their network zones; datacenter fields and endpoints behave as the frozen OpenAPI description says (`/datacenters` is gone at Hetzner since 2026-10-01) (goal 1) [unit]
- CAT-02 server types come from the shipped catalog file plus the user's own types file, and appear in `/server_types` with their per-location availability (goal 1) [unit]
- CAT-03 user updates the server type catalog from the real Hetzner API with a real Hetzner token they enter (hidden prompt, or an environment variable named with `--hetzner-token-env`, or the token field in the tray); hlab never stores the token and needs no hcloud for it (goal 1) [unit]
- CAT-04 creating a server of an ARM type (CAX) returns `resource_unavailable` (goal 1) [unit]
- CAT-05 `/pricing` returns prices for every server type, load balancer type, volume, primary IP and floating IP from the catalog (goal 1) [unit]
- CAT-06 system images ubuntu-22.04, ubuntu-24.04, ubuntu-26.04, debian-12 and debian-13 are listed under Hetzner's names and attributes (goal 1) [unit]
- CAT-07 an image is downloaded from its official source on first use, verified by checksum, converted once and reused from the cache (goal 2) [unit]
- CAT-08 `/isos` lists the ISO catalog; an ISO is downloaded on first attach, verified by checksum and cached (goal 2) [unit]
- CAT-09 system images rocky-8, rocky-9, rocky-10, alma-8, alma-9, alma-10, centos-stream-9, centos-stream-10, fedora-43, fedora-44 and opensuse-16 are listed under Hetzner's names, IDs and attributes from `research/hetzner-system-images.json` (fedora-43 with Hetzner's deprecation), and are downloaded and verified like CAT-07, also from mirrors that refuse unknown clients and with checksum files in GNU, BSD or PGP-signed BSD format (goal 1) [unit]
- CAT-10 the user's own ISOs file adds ISOs to `/isos` for every project as type `private` (name null, shown by their description, attached by ID; a name matches only catalog ISOs); an own ISO comes from a URL (downloaded on first attach, verified when a SHA-256 is given) or from a local `.iso` file that hlabd copies into its cache when it reads the file, and attaches like a catalog ISO; a local file that cannot be copied leaves out only that ISO (goal 2) [unit]

### Servers (`SRV`)

- SRV-01 a server created from a system image boots with its name as hostname, the given SSH keys and the given user_data executed by cloud-init (goal 2) [e2e]
- SRV-02 a server created without SSH keys returns a root password that logs in via SSH (goal 2) [e2e]
- SRV-03 a server gets a public IPv4 as /32 with gateway 172.31.1.1 and is reachable via SSH from the host (goal 2) [e2e]
- SRV-04 a server gets a formal IPv6 /64 in the API that carries no traffic (goal 1) [unit]
- SRV-05 a server reaches the internet outbound (goal 2) [e2e]
- SRV-06 a server is not reachable from the LAN or the internet: hlab creates no inbound NAT, port mapping or route that exposes the public range beyond the host (goal 2) [unit]
- SRV-07 power off, power on, shutdown, reboot and reset change the VM's real state and the server status (goal 2) [e2e]
- SRV-08 rebuild replaces the disk with the given image and keeps ID, IPs and networks (goal 2) [e2e]
- SRV-09 change type of a stopped server changes vCPUs and RAM, and grows the disk if `upgrade_disk` is set; a running server is refused (goal 2) [e2e]
- SRV-10 reset root password sets a new root password on a running server that works for SSH login (goal 2) [e2e]
- SRV-11 enable rescue boots a Linux rescue system that does not run from the server disk, with the given SSH keys and the returned root password; the server disk stays `/dev/sda`; after disable and reboot the installed system runs (goal 2) [e2e]
- SRV-12 create image (snapshot) stores the server's disk as an image; a server created from it boots with the same content (goal 2) [e2e]
- SRV-13 a server with backups enabled gets one backup per day while the cloud runs; the oldest beyond 7 is deleted; a command of the user is not refused with `locked` because such an automatic backup runs (goal 2) [unit]
- SRV-14 create image with type backup creates a manual backup of a server with backups enabled (goal 2) [unit]
- SRV-15 attach ISO inserts the ISO into the server's virtual DVD drive and the server boots from it after reset; detach ISO removes it (goal 2) [e2e]
- SRV-16 deleting a server removes its VM and disk and releases its IPs, except primary IPs with `auto_delete` false (goal 4) [e2e]
- SRV-17 request console returns a `request_console` action, a `wss_url` and a `password` in Hetzner's form as SPEC.md describes (goal 1) [unit]
- SRV-18 a VM always gets the full RAM of its type; a server that would exceed RAM or disk minus the Windows reserve, or a type with more vCPUs than the host's logical cores, returns `resource_unavailable` (goal 2) [unit]
- SRV-19 server disks are dynamic (thin-provisioned) VHDX files in the configured data folder (goal 2) [e2e]
- SRV-20 the server status follows Hetzner's states (initializing, starting, running, stopping, off, rebuilding, migrating, deleting) for every action (goal 1) [unit]
- SRV-21 `/servers/{id}/metrics` returns cpu, disk and network time series measured on the VM (goal 2) [e2e]
- SRV-22 placement groups of type spread hold at most 10 servers and list their servers (goal 1) [unit]
- SRV-23 a server created from each system image of CAT-06 and CAT-09 boots with its name as hostname, SSH keys, root password and user_data, is reachable via SSH and outbound, joins a private network at create and later, mounts a volume with automount, applies a root password reset, and `cloud-init status` reports done without error (goal 2) [e2e]
- SRV-24 a server logs in as root only, like Hetzner's images: the image's default user (`ubuntu`, `debian`, `rocky`, `almalinux`, `cloud-user`, `fedora`, ...) is not created, while users from user_data are (goal 2) [e2e]

### Server console (`CON`)

- CON-01 a VNC client connecting to the `wss_url` of request console with its `password` sees the server's screen and its keyboard and mouse input reaches the server; the serial console replaces the screen if the graphical path fails its experiment (SPEC.md "Server console") (goal 2) [e2e]
- CON-02 a console connection is refused with a wrong password, an unknown or expired token or a token of another server (goal 1) [unit]

### SSH keys (`KEY`)

- KEY-01 user creates, lists, updates and deletes SSH keys; the fingerprint is computed like Hetzner and a duplicate key returns `uniqueness_error` (goal 1) [unit]

### Metadata service (`META`)

- META-01 a server reads its Hetzner metadata (hostname, instance-id, public-ipv4, private-networks, region, availability-zone, public-keys, userdata) at `http://169.254.169.254/hetzner/v1/metadata` (goal 2) [e2e]

### Private networks (`NET`)

- NET-01 user creates networks with IP range, subnets and routes, adds and deletes subnets and routes, and changes the IP range, validated like Hetzner (goal 1) [unit]
- NET-02 servers attached to the same network get their private IP and reach each other on it; servers in different networks do not (goal 2) [e2e]
- NET-03 alias IPs of a server are reachable from other servers in the network (goal 2) [e2e]
- NET-04 traffic to a network route's destination is delivered to the route's gateway server (goal 2) [e2e]
- NET-05 Hetzner's location rules hold: a subnet belongs to a network zone, a server attaches only to a subnet of its location's zone (goal 1) [unit]
- NET-06 a subnet of type vswitch returns `invalid_input` with the message documented in SPEC.md (goal 1) [unit]

### Primary IPs (`PIP`)

- PIP-01 user creates, assigns, unassigns and deletes primary IPv4 and IPv6 addresses following Hetzner's rules (datacenter, server powered off, `auto_delete`) (goal 1) [unit]
- PIP-02 a primary IPv4 reassigned to another server reaches that server (goal 2) [e2e]

### Floating IPs (`FIP`)

- FIP-01 user creates, assigns, unassigns and deletes floating IPs with a home location following Hetzner's rules (goal 1) [unit]
- FIP-02 traffic to a floating IP reaches the assigned server once the guest has configured the address, and reaches the new server after reassignment without a change on the old one (goal 2) [e2e]

### Reverse DNS (`RDNS`)

- RDNS-01 change DNS PTR sets and resets the PTR record of servers, primary IPs and floating IPs, with Hetzner's default when unset (goal 1) [unit]
- RDNS-02 a PTR record resolves from servers, the host and WSL2 (goal 2) [e2e]

### Firewalls (`FW`)

- FW-01 user creates firewalls with rules (direction, protocol, ports, port ranges, source and destination IPs), sets rules, and applies them to servers and label selectors, validated like Hetzner (goal 1) [unit]
- FW-02 an applied firewall lets only allowed inbound traffic reach a server's public interface; a server without firewall accepts all (goal 2) [e2e]
- FW-03 outbound rules of an applied firewall restrict outbound traffic of the server (goal 2) [e2e]
- FW-04 firewalls do not filter traffic in private networks, like Hetzner (goal 2) [unit]
- FW-05 a server that gets a label matching an applied label selector is filtered by that firewall (goal 1) [unit]

### Load balancers (`LB`)

- LB-01 user creates load balancers with type, location, algorithm and network, changes type and algorithm, and enables or disables the public interface, validated like Hetzner (goal 1) [unit]
- LB-02 a TCP service distributes connections across its healthy targets by the chosen algorithm (goal 2) [e2e]
- LB-03 an HTTP service forwards requests, sets sticky session cookies when enabled and redirects HTTP to HTTPS when enabled (goal 2) [e2e]
- LB-04 an HTTPS service terminates TLS with its certificates (goal 2) [e2e]
- LB-05 a failing target is marked unhealthy by the health check, gets no traffic and is reported in `health_status` (goal 2) [e2e]
- LB-06 targets can be servers, label selectors and IPs, over the public or the private network (goal 1) [unit]
- LB-07 the proxy protocol option sends a PROXY header to the targets (goal 2) [unit]
- LB-08 `/load_balancers/{id}/metrics` returns open connections, connections and requests per second and bandwidth (goal 2) [unit]
- LB-09 change DNS PTR sets and resets the PTR record of a load balancer's IPs, and it resolves like other PTR records (goal 1) [unit]

### Certificates (`CERT`)

- CERT-01 an uploaded certificate is stored with its chain and key; fingerprint, domain names and validity are read from it (goal 1) [unit]
- CERT-02 a managed certificate is issued by the hlab CA when all its domains lie in hlab DNS zones, fails with an error otherwise, and retry issues it again (goal 1) [unit]
- CERT-03 managed certificates are renewed before they expire (goal 2) [unit]
- CERT-04 the trust switch adds the hlab CA to the Windows trust store and to every WSL2 distro of the interactive user (the user at the console, else the user of the single active Remote Desktop session), and removes it again (goal 2) [e2e]
- CERT-05 `GET /mgmt/v1/ca.pem` and `hlab ca export <file>` return the hlab CA certificate (goal 2) [unit]

### Volumes (`VOL`)

- VOL-01 user creates, resizes and deletes volumes of 10 to 10240 GB in a location, validated like Hetzner (goal 1) [unit]
- VOL-02 an attached volume appears in the server at `/dev/disk/by-id/scsi-0HC_Volume_<id>` and keeps its data across detach and attach (goal 2) [e2e]
- VOL-03 a volume created with `format` and `automount` is formatted and mounted at `/mnt/HC_Volume_<id>` (goal 2) [e2e]
- VOL-04 resizing a volume grows the disk the server sees (goal 2) [e2e]
- VOL-05 a volume attaches only to one server at a time in its own location (goal 1) [unit]

### DNS zones (`DNS`)

- DNS-01 user creates, updates and deletes zones and RRSets of all record types Hetzner supports, with TTLs and zone file import and export, validated like Hetzner; zone names may also lie under the private-use suffixes `.internal`, `.test` and `.home.arpa` (e.g. `lab.internal`), except `hetzner.internal` and its subdomains, while `.local` stays refused (goal 1) [unit]
- DNS-02 records of hlab zones resolve from servers, the host and WSL2 while the cloud runs (goal 2) [e2e]
- DNS-03 every zone has exactly one NRPT rule on the host while the cloud runs; deleting the zone or stopping the cloud removes it (goal 4) [e2e]
- DNS-04 `/mgmt/v1/status` lists every zone that shadows a domain resolving publicly, so tray and `hlab cloud status` can warn (goal 2) [unit]
- DNS-05 names outside hlab zones resolve normally for servers (goal 2) [none]

### Storage Boxes (`SBOX`)

The Hetzner API (`http://api.hetzner.internal/hetzner/v1`), with the cloud tokens of the project.

- SBOX-01 the Hetzner API lists and shows the storage box types of the catalog with their prices per location (goal 1) [unit]
- SBOX-21 storage box types come from the shipped catalog file plus the user's own types file `storage-box-types.custom.json`, and appear in `/storage_box_types`; an invalid or colliding own file gives a warning and only the catalog types (goal 1) [unit]
- SBOX-09 storage boxes are created, listed with Hetzner's filters and sort keys, shown, updated and deleted with Hetzner's fields; create and delete run as actions, and a new box is `initializing` until it is `active` (goal 1) [unit]
- SBOX-10 the actions change_protection, change_type, reset_password and update_access_settings change a box as at Hetzner, and a delete-protected box refuses deletion (goal 1) [unit]
- SBOX-20 enable_snapshot_plan validates max_snapshots, minute, hour, day_of_week and day_of_month as at Hetzner and sets the plan, replacing an existing one, and disable_snapshot_plan removes it (goal 1) [unit]
- SBOX-11 `folders` lists the real folders of a box under a path (goal 2) [e2e]
- SBOX-02 subaccounts are created, listed, updated and deleted through the API, with change_home_directory, reset_subaccount_password and update_access_settings (goal 1) [unit]
- SBOX-12 a subaccount logs in with its own username and password and sees only its home directory; a read-only subaccount reads but writes nothing (goal 2) [e2e]
- SBOX-03 SFTP and SCP on port 22 of `u<n>.storagebox.hetzner.internal` read and write a box's data with its password or its SSH keys (goal 2) [e2e]
- SBOX-13 port 23 serves SFTP, SCP, rsync and BorgBackup, only while ssh_enabled is on (goal 2) [e2e]
- SBOX-14 SMB on port 445 serves the share `backup` of a box and a subaccount's share named after it, only while samba_enabled is on (goal 2) [e2e]
- SBOX-22 the Windows host maps a box's share `backup` and a subaccount's share with `net use \\u<n>.storagebox.hetzner.internal\<share>` and reads and writes them (goal 2) [e2e]
- SBOX-15 WebDAV over HTTPS on port 443 serves a box's data, only while webdav_enabled is on (goal 2) [e2e]
- SBOX-16 FTP and explicit FTPS on port 21 serve a box's data (goal 2) [e2e]
- SBOX-04 a storage box is reachable from the servers; from the host and WSL2 only with reachable_externally (goal 2) [e2e]
- SBOX-05 manual snapshots are created, listed, updated and deleted, and the snapshot limit of the type holds (goal 2) [e2e]
- SBOX-17 the snapshot plan takes an automatic snapshot at its time and keeps at most max_snapshots of them, deleting the oldest (goal 2) [unit]
- SBOX-18 rollback_snapshot restores a box's data to the snapshot and deletes newer snapshots (goal 2) [e2e]
- SBOX-19 with zfs_enabled the snapshots are visible as read-only folders under `.zfs/snapshot` (goal 2) [e2e]
- SBOX-06 the size of the type is a hard quota, and change_type refuses a type smaller than the stored data (goal 2) [e2e]
- SBOX-07 data, accounts and snapshots of storage boxes survive a stop and start of the cloud (goal 3) [e2e]
- SBOX-08 the uninstall cleanup removes the storage VM by its exact name, and the data of storage boxes are user data that only `--keep-data` keeps (goal 4) [unit]

### Host integration (`HOST`)

- HOST-01 all guest traffic, east-west included, passes the appliance; a guest cannot reach another guest directly even with a hand-made route (goal 2) [e2e]
- HOST-02 the public IPv4 range is configurable; the cloud refuses to start and names the colliding interface or route if the range overlaps a host network (goal 2) [unit]
- HOST-03 from WSL2 in NAT mode with dnsTunneling, servers are reachable via SSH (goal 2) [e2e]
- HOST-04 hlab detects WSL2 in mirrored mode or with dnsTunneling off and reports it as not supported, without changing `.wslconfig` or a distro (goal 2) [unit]

### Cloud lifecycle (`LIFE`)

- LIFE-01 an interactive user without administrator rights starts and stops the cloud without an admin prompt (goal 3) [e2e]
- LIFE-02 with stop behaviour "save", stop saves the state of running VMs and start resumes them (goal 3) [e2e]
- LIFE-03 with stop behaviour "shutdown", stop shuts servers down cleanly and start powers on the servers that were running (goal 3) [e2e]
- LIFE-04 after stop and start all resources still work: servers, IPs, networks, firewalls, load balancers, volumes and DNS (goal 3) [e2e]
- LIFE-05 a Windows shutdown with a running cloud follows the stop behaviour; after the reboot the cloud is stopped (goal 3) [manual]
- LIFE-06 the cloud never starts with Windows (goal 3) [none]
- LIFE-07 stopping the cloud removes the host routes, forwarding settings and NRPT rules it added; starting adds them again (goal 4) [e2e]
- LIFE-08 the state carries a version; an incompatible state is discarded after a warning the user confirms (goal 3) [unit]
- LIFE-09 the service writes a log with rotation that `hlab logs` shows and follows (goal 3) [unit]
- LIFE-10 the cloud of one profile (`release` or `dev`) refuses to start while the cloud of the other profile runs, naming it (goal 3) [unit]

### Tray program (`UI`)

- UI-01 the tray icon shows the cloud status and starts and stops the cloud (goal 3) [e2e]
- UI-02 the console window lists, shows, creates, configures and deletes every resource type of the Cloud API in the active project (goal 3) [e2e]
- UI-03 the settings view changes every setting of the settings file (goal 3) [e2e]
- UI-04 the server types view shows the catalog, adds, edits and removes own types and starts the catalog update (goal 3) [e2e]
- UI-05 the projects view creates and deletes projects and tokens (goal 3) [e2e]
- UI-06 the logs view shows the service log and follows it (goal 3) [e2e]
- UI-07 every view opens its help text inside the program (goal 3) [unit]
- UI-08 the console looks and behaves as UI-SPEC.md describes (goal 3) [manual]
- UI-09 the example environment of the success criterion can be created and deleted by hand in the console (goal 3) [manual]
- UI-10 the ISOs view in the Administration lists the catalog and the own ISOs and adds, edits and removes own ISOs from a URL or a local file (goal 3) [e2e]
- UI-11 the project list shows the projects as cards in a grid or as rows in a list (switch remembered), sorted by display name or creation date in either direction, each with display name, name, a menu (Delete) and its resources per type that open their section ("Create server" when empty), and a dashed "New project" tile that creates a project (goal 3) [e2e]
- UI-12 the console lists, shows, creates, configures and deletes the storage boxes of the active project (goal 3) [e2e]
- UI-13 the console lists, creates, configures and deletes the subaccounts and snapshots of a storage box and rolls a box back to a snapshot (goal 3) [e2e]
- UI-14 the storage box types view shows the catalog types and adds, edits and removes own storage box types (goal 3) [e2e]
- UI-15 the server's actions menu entry "Console" opens a console window that shows the server's screen and sends keyboard input, also while the hlab CA is not trusted (goal 3) [e2e]
- UI-16 the project console's entry "Faults" lists the project's active faults with kind, target, parameters, seed and remaining time, creates a fault of every kind with its parameters, and ends one or all of them (goal 6) [e2e]
- UI-17 while any fault of any project is active, the top bar shows "N faults active", which opens the list of all active faults with their project and "End all" (goal 6) [e2e]
- UI-18 while faults are active, the tray menu has the item "End all faults", which ends every fault of every project (goal 6) [unit]

### Installer (`INST`)

These run in the elevated end-to-end suite (see SPEC.md, "Machine
prerequisites").

- INST-01 the installer EXE installs hlab and WebView2 if it is missing (goal 3) [e2e]
- INST-02 the installer stops and names exactly what is missing when Hyper-V or a required Windows feature is not available (goal 3) [unit]
- INST-03 the installer creates start menu and desktop shortcuts that open only the tray program (goal 3) [none]
- INST-04 uninstalling removes all VMs, virtual switches, host routes, forwarding settings, NRPT rules, the service, the CA and its trust entries (goal 4) [e2e]
- INST-05 uninstalling asks whether to keep user data; with the default answer no file of hlab remains (goal 4) [e2e]
- INST-06 installing a newer version over an older one keeps settings and state (goal 3) [e2e]

### Client compatibility (`CLI`)

One requirement per client; the test map has one row per resource type.

- CLI-01 the hcloud CLI manages every Cloud API resource type it supports against hlab with only the endpoint changed (goal 1) [e2e]
- CLI-02 the OpenTofu provider manages every Cloud API resource and reads every Cloud API data source against hlab with only the endpoint changed (goal 1) [e2e]
- CLI-03 the Ansible collection runs every Cloud API module and the inventory plugin against hlab from WSL2 with only the endpoint changed (goal 1) [e2e]
- CLI-04 each client builds the example environment of the success criterion, it is reachable via SSH from host and WSL2, and the client deletes it completely (goal 1) [e2e]
- CLI-05 the hcloud CLI manages storage boxes, subaccounts and snapshots and reads storage box types against hlab with only its cloud and Hetzner endpoints changed (goal 1) [e2e]
- CLI-06 the OpenTofu provider manages every storage box resource and reads every storage box data source against hlab with only its cloud and Hetzner endpoints changed, and one `tofu destroy` removes a box together with its subaccounts and snapshots (goal 1) [e2e]
- CLI-07 the Ansible collection runs every storage box module against hlab from WSL2 with only its cloud and Hetzner endpoints changed (goal 1) [e2e]

### MCP server (`MCP`)

- MCP-01 `hlab mcp` serves MCP over stdio with the tools `cloud_status`, `cloud_start`, `cloud_stop`, `project_create`, `project_list`, `project_delete`, `token_create`, `token_list`, `token_revoke`, `logs`, `ca_export`, `ca_trust` and `version`, each doing what its `hlab` command does; `project_list` gives the resource counts per type, `logs` the last N lines (default 200, at most 1000), `ca_export` the CA as PEM text (goal 5) [unit]
- MCP-02 while the cloud is stopped, `cloud_status`, `logs` and `version` work, every other tool returns the tool error "the cloud is not running", and the MCP server stays up (goal 5) [unit]
- MCP-03 `cloud_start` and `cloud_stop` wait until the cloud is running or stopped, return a failed start or a refusal with its message as a tool error, and give up after about 5 minutes; `project_delete` waits for its action (goal 5) [unit]
- MCP-04 `token_create` returns the token value once, `token_list` never returns values, and no tool discards the state or updates the catalog (goal 5) [unit]
- MCP-05 an MCP client starts `hlab mcp` against the running dev service and creates a project, creates a token and deletes the project (goal 5) [e2e]
- MCP-06 `hlab mcp` also serves the tools `fault_create`, `fault_list` and `fault_delete`, each doing what its `hlab fault` command does (goal 5) [unit]

### Fault injection (`FAULT`)

Faults belong to a project, live in memory only and are set through the
tray, the management API, `hlab fault` and the MCP tools
(`decisions/fault-injection.md`). The kinds share their model and
lifetime (FAULT-01, FAULT-02), tested once where they are implemented.

- FAULT-01 the management API creates a fault of a project with its kind, target, parameters, an optional duration and, for `api_error` and `network` with packet loss, an optional seed (chosen by hlab and returned when missing), rejects invalid input, an unknown target and a second fault of the same kind on the same target, lists the active faults of a project and of all projects, and ends one fault, all of a project or all (goal 6) [unit]
- FAULT-02 a fault ends when its duration runs out, when its target or project is deleted and at cloud stop, and ending it undoes its effect; after a cloud start no fault is active (goal 6) [unit]
- FAULT-03 an `api_error` fault answers a share (1-100 %) of the project's token requests with the chosen Hetzner error code and its status, optionally only reads or only writes and only one resource type, in the Cloud API and the Storage Box API; with the same seed and the same sequence of requests it hits the same requests; requests through the management API's project proxy are never affected (goal 6) [unit]
- FAULT-04 a `rate_limit` fault limits the project's token requests to N per hour like Hetzner, answering `429 rate_limit_exceeded` when none is left; every response of both APIs carries Hetzner's `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset` headers, with 3600 and no limiting while no `rate_limit` fault is active (goal 6) [unit]
- FAULT-05 a `server_crash` fault turns the server's VM off hard and the server shows `off`; while it is active, every action that would run the VM (poweron, reboot, reset, rebuild) fails with an action error; ending it leaves the server off (goal 6) [e2e]
- FAULT-06 a `server_freeze` fault pauses the server's VM while the API keeps showing `running` and the server answers no packet; ending it, or a power action on the server, resumes the VM where it stopped (goal 6) [e2e]
- FAULT-07 a `network` fault on a server cuts its public traffic, its private traffic or both, including the appliance's DNS and metadata service, or drops a share (1-100 %) of those packets; with the same seed and the same order of packets the same packets are dropped; after the fault ends the server reaches DNS, the metadata service and other servers again without a restart (goal 6) [e2e]
- FAULT-08 a `latency` fault delays the packets between the project's servers in two locations, or all packets of one server, by a delay with an optional jitter (goal 6) [e2e]
- FAULT-09 a `volume_unavailable` fault removes the volume's disk from its server so I/O on it fails, while the API keeps showing it attached; ending it attaches the disk again, and after a remount in the guest the volume's data is readable (goal 6) [e2e]
- FAULT-10 a `disk_slow` fault limits a volume or a server's system disk to N I/Os of 8 KiB per second; ending it removes the limit (goal 6) [e2e]
- FAULT-11 a `storage_box_unavailable` fault makes a storage box unreachable on every protocol from servers, host and WSL2; ending it restores access (goal 6) [e2e]
- FAULT-12 `hlab fault create`, `hlab fault list` and `hlab fault delete` do what the management API does, with every kind and parameter as flags (goal 6) [unit]

### Repository, CI and releases (`REL`)

They serve the constraint "Open source on GitHub under Apache-2.0" in
IDEA.md rather than a numbered goal. They are checked by looking at
GitHub (repository, workflow runs, release assets) at the close of
phase 30, the first release after `/wcc:project` has published it; a test
inside the repository cannot see them.

- REL-01 the repository `webcodingcat/hlab` on GitHub holds the history of `main` under Apache-2.0, with a `LICENSE` file and README links pointing to it; the repository is public [manual]
- REL-02 every push to `main` and every pull request against `main` runs the build, the Go unit tests, the linter, the frontend unit tests and the installer build on a GitHub-hosted Windows runner; end-to-end tests are not part of it [manual]
- REL-03 a pushed tag `vX.Y.Z` builds `hlab-X.Y.Z.msi` and `hlab-setup-X.Y.Z.exe` with version X.Y.Z and publishes both with a SHA-256 checksum file as a GitHub release; phase 30 provides the workflow and a green installer build in the CI, and the first release v0.1.0 is made by `/wcc:project` from `main` after milestone 1; README describes installing from the releases and `docs/development/releasing.md` describes CI and making a release [manual]

### Documentation (`DOC`)

They hold at the close of every phase, measured against what is built so
far, and belong to no single phase. They serve the "Documentation" section
of IDEA.md rather than a numbered goal.

- DOC-01 every command and flag of `hlab` and every tool of `hlab mcp` is described in `docs/commands.md` [unit]
- DOC-02 every key of every configuration file is described in `docs/configuration.md` [unit]
- DOC-03 every API endpoint hlab serves differently from Hetzner, and every `unsupported_error`, is listed in `docs/development/api-coverage.md`, and `docs/deviations.md` describes the deviations for users by topic without routes [unit]
- DOC-04 every link in README.md and docs/ resolves [unit]
- DOC-05 every view of the tray has a help text and every help text belongs to a view, with the app taking its view list from `views.json` [unit]; that each help text names only views and buttons that exist is checked by hand with DOC-07
- DOC-06 every command in the developer guide exists in the Taskfile [unit]
- DOC-07 README and guides are understandable for their audience, and the help texts name only views and buttons that exist [manual]
- DOC-08 `docs/development/release-checks.md` describes how to set up the two test VMs of the release checks with the repository's scripts, which the developer runs (Hyper-V, fresh Windows, nested virtualization; one with the development tools for the elevated installer suite, one without them for the user's flow), and what runs in which [manual]

## Milestone 2

The Linux host with QEMU: Arch Linux and CachyOS with KDE Plasma, and the
Debian family (checked on Debian 13, Ubuntu 26.04, Kubuntu 26.04 and Linux
Mint 27 with GNOME, KDE Plasma, Cinnamon and Xfce;
`decisions/linux-releases.md`). "The end-to-end
requirements of milestone 1 for X hold on a Linux host" means: the
end-to-end tests of those categories pass unchanged in what they check
against a cloud on Linux; requirements about WSL2, NRPT, `net use`, the
Windows installer and Windows itself are left out, their Linux
counterparts are listed here.

### Two platforms (`PLAT`)

- PLAT-01 the service, the management command and the tray build for Windows and for Linux from one code base, and the fast tests pass on both (goal 3) [none]
- PLAT-02 after the restructuring for two platforms every end-to-end test of milestone 1 still passes on Windows with Hyper-V (goal 2) [e2e]
- PLAT-03 a state written by v0.1.0 on Windows is read unchanged by the new version, without a migration (goal 3) [unit]

### Linux host (`LHOST`)

- LHOST-01 on Linux the cloud starts with QEMU alone, without libvirt, and uses KVM when `/dev/kvm` is usable (goal 2) [e2e]
- LHOST-02 without KVM the cloud starts with emulation, `hlab cloud status` and the tray say that it runs slower, and a server boots and is reachable (goal 2) [e2e]
- LHOST-03 on Linux the cloud refuses to start and names exactly what is missing when QEMU, `qemu-img` or a needed kernel feature is not available (goal 3) [unit]
- LHOST-04 the Linux host reaches the API at `http://api.hetzner.internal/v1` and a server via SSH, and a guest cannot reach another guest directly even with a hand-made route (goal 2) [e2e]
- LHOST-05 on Linux servers reach the internet outbound while hlab changes neither the host's forwarding settings nor the configuration of the user's firewall (goal 2) [e2e]
- LHOST-06 the end-to-end requirements of milestone 1 for catalog, servers, SSH keys, metadata and volumes hold on a Linux host (goal 2) [e2e]
- LHOST-07 the end-to-end requirements of milestone 1 for private networks, primary and floating IPs, reverse DNS, firewalls, load balancers, certificates and DNS zones hold on a Linux host, with the host in place of host and WSL2 (goal 2) [e2e]
- LHOST-08 the end-to-end requirements of milestone 1 for the server console, fault injection, Storage Boxes and the MCP server hold on a Linux host (goals 2, 5, 6) [e2e]
- LHOST-09 when a firewall of the host (ufw, firewalld) blocks hlab, cloud start names the firewall and the command that allows hlab, and changes nothing itself (goal 3) [unit]
- LHOST-10 the Linux host mounts a box's share `backup` and a subaccount's share over SMB and reads and writes them (goal 2) [e2e]
- LHOST-11 on Linux every server boots with legacy BIOS, as Hetzner's x86 cloud servers do, so a guest has no `/sys/firmware/efi` (goal 2) [e2e]

### Linux names and trust (`LDNS`)

- LDNS-01 with systemd-resolved, names of hlab zones and `*.hetzner.internal` resolve on the host while the cloud runs, all other names keep their resolver, and stop removes the entries (goals 2, 4) [e2e]
- LDNS-02 hlab detects how the host resolves names in the order systemd-resolved, NetworkManager, resolvconf, plain `/etc/resolv.conf`, and uses the first that applies (goal 3) [unit]
- LDNS-03 where the host cannot split by domain, `/etc/resolv.conf` points to hlab while the cloud runs, hlab forwards all other names, and stop (or the next start after a crash) restores the file exactly (goal 4) [unit]
- LDNS-04 the trust switch adds the hlab CA to the trust store of the Linux system and removes it again (goal 2) [e2e]

### Linux lifecycle and rights (`LLIFE`)

- LLIFE-01 a member of the group `hlab` starts and stops the cloud and uses `hlab` and the tray without a password, and for a user outside the group `sudo hlab` works (goal 3) [e2e]
- LLIFE-02 for a user outside the group `hlab`, `hlab` and the tray name the group and the command to join it (goal 3) [unit]
- LLIFE-03 on Linux stop with "save" saves the state of running servers and start resumes them, stop with "shutdown" shuts them down and start powers them on, and afterwards all resources still work (goal 3) [e2e]
- LLIFE-04 a saved server state that cannot be loaded, for example after an update of QEMU, makes the server boot from its disk, and the action and the log say so (goal 3) [unit]
- LLIFE-05 shutting the Linux machine down with a running cloud follows the stop behaviour; after the reboot the cloud is stopped (goal 3) [manual]
- LLIFE-06 the cloud never starts with the Linux machine (goal 3) [none]
- LLIFE-07 on Linux stopping the cloud removes the network interfaces, routes, DNS entries and firewall rules it added; starting adds them again (goal 4) [e2e]
- LIFE-11 on Windows and Linux `hlab cloud start` prints each step of the start as it happens, downloads with their progress, and ends when the cloud runs (exit code 0) or the start fails or is refused (exit code 1, with the reason); Ctrl+C ends only the display and the cloud goes on starting (goal 3) [unit]

### Tray on Linux (`LUI`)

- LUI-01 on KDE Plasma under Wayland the tray program starts, shows its icon with the cloud status in the system tray and opens its window (goal 3) [e2e]
- LUI-02 every view of the tray console works against the service on Linux, checked through the same bridge the tray window uses (goal 3) [e2e]
- LUI-03 the console window of the tray shows a server's screen on Linux and takes keyboard and mouse input (goal 2) [e2e]
- LUI-04 tray icon, menu, window and console window look and feel right on KDE Plasma 6 under Wayland (goal 3) [manual]
- UI-19 on Windows and Linux the console window's button "Paste text" types the text of the clipboard into the server as characters of a US keyboard, whatever keyboard the user has, and the window says that the server expects a US keyboard (goal 3) [e2e]

### Linux package (`LPKG`)

- LPKG-01 `pacman -U` of the package file installs hlab with its dependencies on a fresh Arch Linux, creates the group `hlab` without members, adds a menu entry for the tray and prints how to join the group (goal 3) [e2e]
- LPKG-02 installing a newer package over an older one keeps settings and state (goal 3) [e2e]
- LPKG-03 `pacman -R` stops the cloud and removes VMs, network interfaces, routes, DNS entries, firewall rules, the service and the CA from the trust store; it keeps the user data and prints the one command that deletes them (goal 4) [e2e]
- LPKG-04 after `pacman -R` and the printed command no file of hlab remains on the machine; only the group `hlab` stays, as is usual on Arch (goal 4) [e2e]
- LPKG-05 a pushed tag `vX.Y.Z` also builds `hlab-X.Y.Z-1-x86_64.pkg.tar.zst` in the hosted CI and publishes it with the Windows files and its checksum in the GitHub release (goal 3) [none]
- LPKG-06 every push to `main` and to a milestone branch and every pull request against `main` runs build, fast tests and linter for Linux as well as for Windows, and from phase 37, which adds that job, the package build (goal 3) [none]

### Debian family (`DEB`)

- DEB-01 `apt install ./hlab_X.Y.Z-1_amd64.deb` installs hlab with its dependencies on a fresh Debian 13 and on a fresh Ubuntu 26.04, creates the group `hlab` without members, adds a menu entry for the tray and prints how to join the group (goal 3) [e2e]
- DEB-02 on Debian 13 and on Ubuntu 26.04 a member of the group `hlab` starts the cloud from the installed package, a server boots and is reachable via SSH from the host under its name, and stopping the cloud removes the network interfaces, routes, DNS entries and firewall rules (goals 2, 4) [e2e]
- DEB-03 installing a newer `.deb` over an older one keeps settings and state (goal 3) [e2e]
- DEB-04 `apt remove` stops the cloud and removes VMs, network interfaces, routes, DNS entries, firewall rules, the service and the CA from the trust store; it keeps the user data (goal 4) [e2e]
- DEB-05 `apt purge` also deletes the user data; afterwards no file of hlab remains on the machine, only the group `hlab` (goal 4) [e2e]
- DEB-06 on Debian 13 and Ubuntu 26.04 the trust switch adds the hlab CA to the trust store of the system and removes it again (goal 2) [e2e]
- DEB-07 when QEMU on the host is older than the minimum version, as can happen with an hlab built from source, the cloud refuses to start and names the version it found and the version it needs (goal 3) [unit]
- DEB-08 a pushed tag `vX.Y.Z` also builds `hlab_X.Y.Z-1_amd64.deb` in the hosted CI, built on the oldest checked system so that its programs start on every system whose components meet the minimums, and publishes it with the other files and its checksum in the GitHub release (goal 3) [none]
- DEB-09 every push to `main` and to a milestone branch and every pull request against `main` also builds the `.deb` (goal 3) [none]
- DEB-11 the dependencies written into the `.deb` carry the minimum version of every component, and the one for QEMU is the same minimum the check at cloud start uses, so `apt` refuses the installation and names the component where one is too old (goal 3) [unit]
- DEB-10 every end-to-end test of the Linux host passes on the test machine in a development VM of each checked system (CachyOS, Kubuntu 26.04, Ubuntu 26.04, Debian 13, Linux Mint 27) set up as the developer guide says; the tray test of LUI-01 runs where the desktop is KDE Plasma, and the package tests run once, directly on the test machine (goal 2) [e2e]

### Tray on Debian-family desktops (`DUI`)

From phase 43 Claude goes through DUI-01 to DUI-04 on the test machine
(TM-03) and the user's part is the look at the screenshot sheet (TM-04).

- DUI-01 on Ubuntu 26.04 with GNOME, tray icon with the cloud status, menu, window with its icon, console window and, for a user outside the group `hlab`, the notice with the command to join work and look right, under the session the desktop starts by default (goal 3) [manual]
- DUI-02 the same on Kubuntu 26.04 with KDE Plasma (goal 3) [manual]
- DUI-03 the same on Linux Mint 27 with Cinnamon (goal 3) [manual]
- DUI-04 the same on Debian 13 with Xfce; that the names of hlab resolve there with the desktop's NetworkManager is TM-05 (goal 3) [manual]
- DUI-05 when the desktop offers no place for a tray icon, the tray program opens its window directly and names what has to be installed for the icon (goal 3) [unit]

### Test machine (`TM`)

The test machine is a physical PC with CachyOS that belongs to Claude
alone. Windows is part of it: the Windows end-to-end tests run in a
Windows 11 VM on it (TM-06 to TM-08).

- TM-01 on the test machine one command creates a development VM of a named checked system from the distribution's own image or installer and sets it up as the developer guide says, without a person (goal 3) [e2e]
- TM-02 one command runs the full end-to-end tests of the Linux host for a commit in the development VMs of all checked systems, several at a time as the memory allows, and ends with one report that names per system the tests that passed, failed and were skipped (goal 2) [e2e]
- TM-03 one command creates a fresh desktop VM of each checked desktop (CachyOS and Kubuntu 26.04 with KDE Plasma, Ubuntu 26.04 with GNOME, Linux Mint 27 with Cinnamon, Debian 13 with Xfce) without development tools, installs the built package as a user would, operates the tray there and saves a screenshot of the tray icon with the cloud status, the menu, the window, the console window and the notice for a user outside the group `hlab` (goal 3) [e2e]
- TM-04 the screenshots of all desktops come out as one sheet, a single file with desktop and step named at each picture; the user's look at it before a release is the manual check of LUI and DUI (goal 3) [e2e]
- TM-05 on Debian 13 with Xfce the same run shows that hlab's names resolve on the host with the desktop's NetworkManager (goal 3) [e2e]
- TM-06 on the test machine one command creates a Windows 11 development VM from the unmodified Windows 11 ISO the user put on its disk: Windows installed with Hyper-V and WSL2, the development tools, the repository built and the dev service registered, without a person (goal 3) [e2e]
- TM-07 one command runs the full Windows end-to-end tests for a commit of the checkout on the test machine in that VM, pushed or not, and ends with a report in the form of TM-02 that names the tests that passed, failed and were skipped (goal 2) [e2e]
- TM-08 every end-to-end test of the Windows host passes on the test machine in the Windows VM (goal 2) [e2e]

### Clients on Linux (`LCLI`)

- LCLI-01 on a Linux host each client passes the same per-resource runs as on Windows with only its endpoint changed, Ansible running natively (goal 1) [e2e]
- LCLI-02 on a Linux host each client builds the example environment of the success criterion, it is reachable via SSH from the host, and the client deletes it completely (goal 1) [e2e]

### Documentation (`DOC`)

- DOC-09 README, guides and help texts say for every step that differs between Windows and Linux what to do on each: installation, the group `hlab`, removal, the known differences, and end-to-end tests against QEMU in the developer guide; like the other documentation rows it holds at the close of every phase, measured against what is built so far [manual]
- DOC-10 `docs/development/release-checks.md` describes the checks on the test machine before a release: the commands that create its VMs and run the full tests on Linux and, from phase 44, on Windows in the Windows VM, the tray check, the screenshot sheet, and what is still done by hand in a fresh VM: shutdown with a running cloud and removal; like the other documentation rows it holds at the close of every phase, measured against what is built so far (goal 3) [manual]
- DOC-11 the README lists the checked Linux systems and desktops, and the components hlab needs on Linux with their minimum versions, saying where a version is only the lowest one checked; like the other documentation rows it holds at the close of every phase, measured against what is built so far (goal 3) [manual]
- DOC-12 the developer guide describes how to set up a development machine on each checked system (CachyOS, Kubuntu 26.04, Ubuntu 26.04, Debian 13, Linux Mint 27) with commands to copy, which are the commands the test machine runs, and how to set up a test machine of one's own (CachyOS on real hardware, what it needs, the rights, and from phase 44 the Windows VM with the Windows 11 ISO it needs); like the other documentation rows it holds at the close of every phase, measured against what is built so far (goal 3) [manual]
- DOC-13 the developer guide describes building and installing hlab from source on Linux, with the minimum versions of the components, for systems the packages do not serve; like the other documentation rows it holds at the close of every phase, measured against what is built so far (goal 3) [manual]

## Later

What the target vision in IDEA.md will need, not built yet.

- LINUX-02 run hlab on Linux distributions of other families, and check further desktops (for example MATE)

## Out of scope

| What | Why |
|------|-----|
| Billing | Non-goal in IDEA.md |
| Security for multi-user or production use | Non-goal in IDEA.md; tokens are fake values, the API is plain HTTP |
| Hetzner's performance, outages and rate limits | Non-goal in IDEA.md; only deliberately injected faults (`FAULT`) |
| Running ARM (CAX) servers | Non-goal in IDEA.md; the types are listed but return `resource_unavailable` |
| Shrinking a server's RAM below its type | Non-goal in IDEA.md |
| vSwitch subnets (Robot coupling) | No dedicated servers exist in hlab; returns `invalid_input` |
| Real IPv6 traffic | Possible later in IDEA.md; addresses are formal only |
| Hetzner's private ISOs | Not downloadable; a public ISO catalog and the user's own ISOs (CAT-10) replace them |

## Coverage

| Requirement | Phase | Done |
|-------------|-------|------|
| API-01 | 01 | x |
| API-02 | 01 | x |
| API-03 | 02 | x |
| API-04 | 02 | x |
| API-05 | 02 | x |
| API-06 | 02 | x |
| API-07 | 02 | x |
| API-08 | 02 | x |
| API-09 | 02 | x |
| API-10 | 01 | x |
| API-11 | 02 | x |
| API-12 | 02 | x |
| API-13 | 02 | x |
| API-14 | 02 | x |
| PROJ-01 | 01 | x |
| PROJ-02 | 01 | x |
| PROJ-03 | 02 | x |
| PROJ-04 | 02 | x |
| PROJ-05 | 01 | x |
| PROJ-06 | 15 | x |
| CAT-01 | 01 | x |
| CAT-02 | 02 | x |
| CAT-03 | 02 | x |
| CAT-04 | 02 | x |
| CAT-05 | 02 | x |
| CAT-06 | 01 | x |
| CAT-07 | 01 | x |
| CAT-08 | 04 | x |
| CAT-09 | 29 | x |
| CAT-10 | 14 | x |
| SRV-01 | 01 | x |
| SRV-02 | 03 | x |
| SRV-03 | 01 | x |
| SRV-04 | 01 | x |
| SRV-05 | 01 | x |
| SRV-06 | 01 | x |
| SRV-07 | 03 | x |
| SRV-08 | 03 | x |
| SRV-09 | 03 | x |
| SRV-10 | 03 | x |
| SRV-11 | 04 | x |
| SRV-12 | 04 | x |
| SRV-13 | 04 | x |
| SRV-14 | 04 | x |
| SRV-15 | 04 | x |
| SRV-16 | 01 | x |
| SRV-17 | 23 | x |
| SRV-18 | 03 | x |
| SRV-19 | 01 | x |
| SRV-20 | 03 | x |
| SRV-21 | 03 | x |
| SRV-22 | 02 | x |
| SRV-23 | 29 | x |
| SRV-24 | 29 | x |
| KEY-01 | 02 | x |
| META-01 | 03 | x |
| NET-01 | 05 | x |
| NET-02 | 05 | x |
| NET-03 | 05 | x |
| NET-04 | 05 | x |
| NET-05 | 05 | x |
| NET-06 | 05 | x |
| PIP-01 | 05 | x |
| PIP-02 | 05 | x |
| FIP-01 | 05 | x |
| FIP-02 | 05 | x |
| RDNS-01 | 07 | x |
| RDNS-02 | 07 | x |
| FW-01 | 06 | x |
| FW-02 | 06 | x |
| FW-03 | 06 | x |
| FW-04 | 06 | x |
| FW-05 | 06 | x |
| LB-01 | 08 | x |
| LB-02 | 08 | x |
| LB-03 | 08 | x |
| LB-04 | 08 | x |
| LB-05 | 08 | x |
| LB-06 | 08 | x |
| LB-07 | 08 | x |
| LB-08 | 08 | x |
| LB-09 | 08 | x |
| CERT-01 | 08 | x |
| CERT-02 | 08 | x |
| CERT-03 | 08 | x |
| CERT-04 | 08 | x |
| CERT-05 | 08 | x |
| VOL-01 | 04 | x |
| VOL-02 | 04 | x |
| VOL-03 | 04 | x |
| VOL-04 | 04 | x |
| VOL-05 | 04 | x |
| DNS-01 | 07 | x |
| DNS-02 | 07 | x |
| DNS-03 | 07 | x |
| DNS-04 | 07 | x |
| DNS-05 | 07 | x |
| SBOX-01 | 18 | x |
| SBOX-21 | 19 | x |
| SBOX-09 | 18 | x |
| SBOX-10 | 18 | x |
| SBOX-20 | 18 | x |
| SBOX-11 | 19 | x |
| SBOX-02 | 18 | x |
| SBOX-12 | 19 | x |
| SBOX-03 | 19 | x |
| SBOX-13 | 19 | x |
| SBOX-14 | 20 | x |
| SBOX-22 | 22 | x |
| SBOX-15 | 20 | x |
| SBOX-16 | 20 | x |
| SBOX-04 | 19 | x |
| SBOX-05 | 20 | x |
| SBOX-17 | 20 | x |
| SBOX-18 | 20 | x |
| SBOX-19 | 20 | x |
| SBOX-06 | 19 | x |
| SBOX-07 | 20 | x |
| SBOX-08 | 19 | x |
| HOST-01 | 05 | x |
| HOST-02 | 09 | x |
| HOST-03 | 02 | x |
| HOST-04 | 02 | x |
| LIFE-01 | 01 | x |
| LIFE-02 | 09 | x |
| LIFE-03 | 09 | x |
| LIFE-04 | 09 | x |
| LIFE-05 | 09 | x |
| LIFE-06 | 01 | x |
| LIFE-07 | 09 | x |
| LIFE-08 | 09 | x |
| LIFE-09 | 09 | x |
| LIFE-10 | 01 | x |
| UI-01 | 10 | x |
| UI-02 | 11, 14 | x |
| UI-03 | 10 | x |
| UI-04 | 10 | x |
| UI-05 | 10 | x |
| UI-06 | 10 | x |
| UI-07 | 10 | x |
| UI-08 | 10 | x |
| UI-09 | 14 | x |
| UI-10 | 14 | x |
| UI-11 | 15 | x |
| UI-12 | 21 | x |
| UI-13 | 21 | x |
| UI-14 | 21 | x |
| INST-01 | 12 | x |
| INST-02 | 12 | x |
| INST-03 | 12 | x |
| INST-04 | 12 | x |
| INST-05 | 12 | x |
| INST-06 | 12 | x |
| CLI-01 | 13 | x |
| CLI-02 | 13 | x |
| CLI-03 | 13 | x |
| CLI-04 | 13 | x |
| CLI-05 | 21 | x |
| CLI-06 | 21, 24 | x |
| CLI-07 | 21 | x |
| CON-01 | 23 | x |
| CON-02 | 23 | x |
| UI-15 | 23 | x |
| MCP-01 | 17 | x |
| MCP-02 | 17 | x |
| MCP-03 | 17 | x |
| MCP-04 | 17 | x |
| MCP-05 | 17 | x |
| MCP-06 | 25 | x |
| FAULT-01 | 25 | x |
| FAULT-02 | 25 | x |
| FAULT-03 | 25 | x |
| FAULT-04 | 25 | x |
| FAULT-05 | 26 | x |
| FAULT-06 | 26 | x |
| FAULT-07 | 27 | x |
| FAULT-08 | 27 | x |
| FAULT-09 | 26 | x |
| FAULT-10 | 26 | x |
| FAULT-11 | 27 | x |
| FAULT-12 | 25 | x |
| UI-16 | 28 | x |
| UI-17 | 28 | x |
| UI-18 | 28 | x |
| REL-01 | 30 | x |
| REL-02 | 30 | x |
| REL-03 | 30 | x |
| DOC-01 | all | x |
| DOC-02 | all | x |
| DOC-03 | all | x |
| DOC-04 | all | x |
| DOC-05 | all | x |
| DOC-06 | all | x |
| DOC-07 | all | x |
| DOC-08 | 16 | x |
| PLAT-01 | 31 | x |
| PLAT-02 | 38 | x |
| PLAT-03 | 31 | x |
| LHOST-01 | 32 | x |
| LHOST-02 | 33 | x |
| LHOST-03 | 32 | x |
| LHOST-04 | 32 | x |
| LHOST-05 | 32 | x |
| LHOST-06 | 33 | x |
| LHOST-07 | 34 | x |
| LHOST-08 | 35 | x |
| LHOST-09 | 34 | x |
| LHOST-10 | 35 | x |
| LHOST-11 | 33 | x |
| LDNS-01 | 32 | x |
| LDNS-02 | 34 | x |
| LDNS-03 | 34 | x |
| LDNS-04 | 34 | x |
| LLIFE-01 | 37 | x |
| LLIFE-02 | 37 | x |
| LLIFE-03 | 33 | x |
| LLIFE-04 | 33 | x |
| LLIFE-05 | 37 | x |
| LLIFE-06 | 37 | x |
| LLIFE-07 | 32 | x |
| LIFE-11 | F2 | x |
| LUI-01 | 36 | x |
| LUI-02 | 36 | x |
| LUI-03 | 36 | x |
| LUI-04 | 36 | x |
| UI-19 | F2 | x |
| LPKG-01 | 37 | x |
| LPKG-02 | 37 | x |
| LPKG-03 | 37 | x |
| LPKG-04 | 37 | x |
| LPKG-05 | 37 | x |
| LPKG-06 | 31 | x |
| LCLI-01 | 38 | x |
| LCLI-02 | 38 | x |
| DOC-09 | all |  |
| DOC-10 | 38 | x |
| DEB-01 | 39 | x |
| DEB-02 | 40 | x |
| DEB-03 | 39 | x |
| DEB-04 | 39 | x |
| DEB-05 | 39 | x |
| DEB-06 | 39 | x |
| DEB-07 | 40 | x |
| DEB-08 | 39 | x |
| DEB-09 | 39 | x |
| DEB-10 | 42 | x |
| DUI-01 | 41 | x |
| DUI-02 | 41 | x |
| DUI-03 | 41 | x |
| DUI-04 | 41 | x |
| DUI-05 | 41 | x |
| DOC-11 | 41 | x |
| DOC-12 | 41 | x |
| DEB-11 | 39 | x |
| DOC-13 | 41 | x |
| TM-01 | 42 | x |
| TM-02 | 42 | x |
| TM-03 | 43 | x |
| TM-04 | 43 | x |
| TM-05 | 43 | x |
| TM-06 | 44 | x |
| TM-07 | 44 | x |
| TM-08 | 44 | x |
