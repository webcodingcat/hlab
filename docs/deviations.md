# Known deviations from Hetzner

HLab speaks Hetzner's Cloud API, so hcloud, OpenTofu and Ansible work
against it as against Hetzner. Because everything runs as Hyper-V VMs on
your own machine, some things differ or are missing; this page says what
you will notice, and [API coverage](development/api-coverage.md) lists
each difference with its route.

The API offers actions, locations, server types, prices, images, ISOs,
SSH keys, servers, placement groups, volumes, networks, primary and
floating IPs, firewalls, DNS zones, load balancers and certificates, and
storage boxes at Hetzner's separate endpoint; anything else answers
`not_found`. Set both endpoints as in [First steps](../README.md#first-steps):
a client without the second one sends its storage box requests, with your
HLab token, to `api.hetzner.com`.

## Servers

Servers are VMs on your machine and run only x86 server types; Arm types
are refused. A server type may have no more vCPUs than your host has
logical CPUs, and its RAM and disk must fit into what is free beyond the
reserves in the [configuration](configuration.md#settingstoml);
otherwise creating, powering on or changing the type answers
`resource_unavailable`. Creating a server finishes when the VM runs; SSH
answers a few seconds later. Early in the first boot the guest has
another hostname (`localhost`, `ubuntu` or its reverse-DNS name) until
cloud-init sets the server's name.

Public IPv4 addresses come from a local range (`198.19.0.0/16` by
default). The IPv6 network of a server is assigned on paper only: it
carries no traffic and the guest has no IPv6 address. A root password
returned for a server without SSH keys does not expire. A shutdown
counts as done once the guest has accepted it, and a guest that is still
booting is asked again for up to 2 minutes; the server shows `stopping`
until the guest turns off. Resetting the root password works through a
small HLab helper in the guest and only while the server runs.
The server console shows the Hyper-V screen of the server at
`console.hetzner.internal`; its certificate comes from the HLab CA, so
your own browser or VNC client accepts it only while you trust the CA
(the console window of HLab works either way). Each open console costs
about 0.7 CPU cores of the Hyper-V service `vmms.exe`. Metrics are sampled every 10
seconds and kept for 24 hours in memory, so they are lost when the cloud
stops. The metadata service offers only Hetzner's paths, not the
EC2-style ones. Placement groups only record their members, since every
server runs on the same machine; a spread group still takes at most 10
servers.

Hetzner has no fault injection. A server that HLab crashes or freezes
with a [fault](guide.md#server-crashes) gets no action for it in its
action list; a crashed server just shows `off`, a frozen one keeps
showing `running`.

## Images, snapshots, backups, rescue and ISOs

The system images are Hetzner's except debian-11; each is downloaded
the first time a server uses it, which takes a while. Rocky Linux 10,
AlmaLinux 10 and CentOS Stream 10 need a host CPU with x86-64-v3 (AVX2).
No image creates a default user such as `ubuntu`, so only root and the
users from your user data can log in. fedora-43 stays usable after its
removal date, 2027-02-09, until an HLab release drops it. A snapshot is taken while the server keeps running and is
crash-consistent, like the disk after a power cut; its size is that of
the uncompressed disk file. Backups ignore the shown backup window: HLab
makes one backup per server and day at its first hourly check of that
day, but only while the cloud runs, and days on which it did not run get
no backup later. Daily and manual backups share seven slots. A command
sent to a server while its daily backup runs waits until the backup ends
(seconds, up to about half a minute for large disks under load) instead of
answering `locked`.

The rescue system is Debian 13 booting from a disk of its own; the
server's disk stays `/dev/sda`, and what you write to the rescue disk is
lost. On Linux the rescue disk is an extra `/dev/vda` next to the server
disk `/dev/sda`. The first rescue takes longer because the rescue disk is prepared.
Rescue ends with the next boot that HLab starts, or after 60 minutes; a
reboot from inside the guest keeps it enabled. The ISOs are five Ubuntu
and Debian installer images of HLab's own list, with HLab's own IDs,
plus the ISOs you add yourself, which appear in every project as private
ISOs without a name, shown by their description, and are attached by
their ID only. The first attach of an ISO downloads it, which takes
minutes. The server sees a second DVD drive with its cloud-init data.

## Volumes

The volume device link, automatic mounting and noticing a grown volume
come from small HLab helpers that every new server installs at its first
boot. A server without them, for example because its user data turns off
cloud-init's vendor data, sees a volume as a plain SCSI disk. A server
holds at most 16 volumes, an attached volume cannot be deleted, and a
volume that does not fit into the free disk space is refused. As at
Hetzner, the filesystem is not grown for you. A volume made unavailable
or slow by a [fault](guide.md#unavailable-volumes) gets no action and
still shows as attached.

## Networks, primary and floating IPs

There is no DHCP server: cloud-init sets up private networks at boot,
the HLab helper in the guest those attached while the server runs. The
MTU is 1500 (Hetzner: 1450), and private adapters have other MAC
addresses than at Hetzner, so tools such as hc-utils do not find them.
vSwitch subnets are not supported. The gateway is the first address of
the network range.

When the cloud starts after a stop with
[`stop_behaviour = "save"`](configuration.md#stop-behaviour), Hyper-V
and the guest's network driver cut each resumed server's network for
about 11 to 25 seconds. A server created with an earlier HLab version
keeps its own netplan settings for a private network through such a cut
only after a rebuild.

Primary and floating IPv4 addresses come from the local public range. A
floating IPv4 reaches its server through the server's public IPv4; as at
Hetzner, you configure it in the guest yourself. IPv6 primary and
floating IPs are assigned on paper only and carry no traffic. A primary
IP held by a load balancer shows the load balancer as its assignee.

## Firewalls

Firewalls filter the public IPv4 of a server and its floating IPs;
private networks are never filtered. IPv6 rules are stored but have no
effect. A firewall shows as applied at once, never as pending. Hetzner's
limits of 500 effective rules per firewall and 50 firewalls per project
are not enforced, while the limits per rule list and per server are.
Addresses in rules must be exact network prefixes such as `10.0.0.0/24`.

## DNS and reverse DNS

Your zones are answered by a DNS server inside HLab, which the host,
WSL2 and the servers ask while the cloud runs; nothing is delegated and
no registrar is involved. Besides real domain names, a zone may be named
one label below `internal`, `test` or `home.arpa`, such as
`lab.internal`; subdomains and reverse zones are refused. A zone name is
unique across all projects. A zone named like a real domain hides that
domain on your machine;
[`hlab cloud status`](commands.md#hlab-cloud-status) warns about it.

Secondary zones are stored but never transferred: their names are looked
up in the public DNS. There is no DNSSEC. The SOA record is managed by
HLab; only its TTL can be changed. Reverse DNS names of IPv4 addresses
resolve through HLab's DNS server; IPv6 entries are stored and shown but
do not resolve.

## Load balancers and certificates

A load balancer is an HAProxy instance inside HLab. Its IPv6 address
carries no traffic. IP targets may be almost any IPv4 address, servers
of the cloud included. The PROXY protocol is sent in version 2, HTTPS
health checks do not verify the target's certificate, and a load
balancer joins at most one network. Uploaded certificates are not
checked for expiry or chain order.

Managed certificates are issued by the HLab CA instead of Let's Encrypt,
only for domains that lie in a DNS zone of the project. They are valid
for 90 days and renewed 30 days before they expire. Clients trust them
only after [`hlab ca trust on`](commands.md#hlab-ca-trust) or with the
exported CA certificate.

## Storage boxes

All storage boxes live in one storage VM on your machine, with up to
2048 MB of dynamic memory, which HLab creates with the first box and
removes with the last; their data stay
on its disk while the cloud is stopped. Host names end in
`storagebox.hetzner.internal`. Every box has an address of its own, but
one SSH server and one FTP server answer on all of them, so the user name
and password or key of one box also log in at another box's address over
SSH and FTP; SMB and WebDAV admit an account only at its own box's
address. For the same reason a box that a
[fault](guide.md#unavailable-storage-boxes) makes unavailable still
takes its logins over SSH and FTP at another box's address.

Port 22 serves SFTP only: scp works in its default SFTP mode, but not
with `scp -O`. Port 23 runs only SFTP, scp, rsync and BorgBackup; Hetzner's
other commands there, such as `ls` or `df`, answer `Command not allowed`.
Every BorgBackup version a client asks for is served by BorgBackup 1.4.
Keys in `.ssh/authorized_keys` work on both ports in OpenSSH and in RFC
4716 format; the keys given at create, one OpenSSH line each, are
written there once. The host
and WSL2 count as outside: they reach a box only when it or one of its
subaccounts is reachable externally, while servers always reach it, and
an account that is not reachable externally is refused from them on
every protocol.

SMB serves SMB 2.1 and newer; `smbclient -L` does not list the shares.
The Windows host maps the shares with `net use` like any SMB server.
Windows logs in to SMB with NTLM, so a future Windows version that turns
NTLM off would no longer reach the shares. WebDAV and FTPS use one
certificate for `*.storagebox.hetzner.internal` from the HLab CA, which
HLab renews before it expires; clients trust it only after
[`hlab ca trust on`](commands.md#hlab-ca-trust) or with the exported CA
certificate.
WebDAV answers only under the account's host name, not under the bare
address. FTP is always on, without a switch, and runs in passive mode
only, on ports 50000 to 50099; plain FTP is accepted besides explicit
FTPS.

A box that is full refuses further writes with a plain failure of the
client, such as SFTP's `Failure`. Changing to a smaller type is refused
while the box holds more data than the new size, and creating a box or
changing to a larger type is refused with `resource_unavailable` while
the drive of HLab's data folder has less than 10 GiB free. The size shown
for a box is refreshed every 5 minutes and after each of its actions.

If creating a box fails, the box is deleted again and the action shows
the error. A box that is not yet active answers `locked` to every action
except delete, to creating subaccounts and to listing folders. Listing
folders shows the folders directly below the path, hidden ones such as
`.ssh` included; a path that does not exist answers `not_found`, and an
absolute path or one with `..` answers `invalid_input`.

Snapshot plans run in UTC within a minute of their time; when both a day
of the week and a day of the month are set, a day must match both. Plan
times while the cloud is stopped are skipped, not made up later. A
manual snapshot beyond the type's snapshot limit is refused with
`resource_limit_exceeded`, and two manual snapshots within one second
get names one second apart. A rollback ends the open sessions of the box
and its subaccounts on every protocol and refuses new connections until
it is done. With ZFS enabled, `.zfs/snapshot` appears only for the box
account, not for subaccounts. Passwords follow Hetzner's rules but are not checked against
known data breaches. Invalid input, such as a home directory with a
leading slash, is refused at once instead of by a failed action. While an
action on a box or one of its subaccounts runs, any other one on that box
answers `locked`, deleting the box included; only deleting a subaccount
or a snapshot waits (see below). The types and prices come from HLab's catalog and your
[own types](configuration.md#own-storage-box-types); `hlab catalog update`
does not refresh them.

## Actions that wait instead of answering locked

Where Hetzner answers `locked` because another action runs, these
actions wait: attaching and detaching volumes, assigning primary and
floating IPs and applying or removing firewalls wait for the server;
network attachments, alias IPs, subnets and routes for the network;
targets and services for the load balancer and its target servers;
record changes for the zone; deleting storage box subaccounts and
snapshots for the box, so one `tofu destroy` removes a box with all of
them; the assignment of a new floating or primary IP created with a
server, network attachments and a server's `change_dns_ptr` beside
actions that only queue on the server or load balancer; and the firewall actions of a new server
for the firewall, so servers created together with one firewall all
succeed. A waiting action shows as `running`, runs in the order sent,
and its change appears when it succeeds. Actions that change a resource
itself, such as its protection, a network's range, a zone's TTL or
deleting it, still answer `locked` while another action holds it.
Some clients do not wait for every action: `hcloud load-balancer
delete-service` returns at once, so a following `change-algorithm` or
`change-type` on the same load balancer can answer `locked` until the
service is gone.

## Projects, server types and prices

There is no Hetzner account: projects and their API tokens are managed
with [`hlab`](commands.md) and in the tray program. Deleting a project
deletes all its resources, protected servers included. Server types and
prices come from HLab's catalog, which
[`hlab catalog update`](commands.md#hlab-catalog-update) refreshes from
Hetzner with your token. Your own server types, defined in the
[configuration](configuration.md#custom-server-types) or in the tray
program, appear after the catalog types; without prices they cost
nothing.

HLab sends Hetzner's rate limit headers and counts each project's
requests against 3600 per hour, but never refuses a request for it unless
you set a `rate_limit` [fault](guide.md#rate-limits); scripts that would
run into Hetzner's limit work in HLab.

## Boot firmware

Servers on Windows boot with UEFI and Secure Boot; Hetzner's servers boot
with BIOS. This difference stays. Servers on Linux boot with BIOS (QEMU's
SeaBIOS), like Hetzner's.

## Linux host

On Linux the cloud runs with QEMU instead of Hyper-V. Servers need
`/dev/kvm` for normal speed; without it they start in slow emulation
(the setting `kvm` in `settings.toml` turns KVM off on purpose). A start
is refused, with one line per item, while QEMU, `qemu-img`, TAP, bridge VLAN
filtering or nftables for bridges is missing. QEMU must be 9.0 or newer; with
an older one, or one whose version cannot be read, the start is refused and
the message names the version found and the version needed.

The names of the cloud resolve on the host on every Linux setup. HLab
looks at how the host resolves names and picks one way for each start:
systemd-resolved (a stub in `/etc/resolv.conf`) gets a rule for the zones
of the cloud only; NetworkManager, or no manager at all, gets
`/etc/resolv.conf` replaced by a file that names HLab's DNS server alone,
and HLab puts it back when the cloud stops (and at the next start after a
crash); openresolv (`resolvconf`) gets HLab's server as its only name
server for as long as the cloud runs. With the last two, other names
resolve through HLab as well, which forwards them to your usual servers.
When another program rewrites `/etc/resolv.conf` meanwhile, HLab writes its
file back within a few seconds.

A start is refused, with the error `firewall_blocks`, when a host firewall
drops the traffic through the bridge (typical with ufw, firewalld or
Docker, because `br_netfilter` sends bridged traffic through the host
firewall). HLab waits up to three minutes for the path to open, changes
nothing on the firewall and prints the command for each firewall it
finds, for example `sudo ufw route allow in on <bridge> out on <bridge>`.
Run it and start the cloud again.

The trust switch for the HLab CA works on Linux for the system store
(`update-ca-trust` with the anchor folder
`/etc/ca-certificates/trust-source/anchors` on Arch-family systems,
`update-ca-certificates` with `/usr/local/share/ca-certificates` on Debian
and Ubuntu). Browsers with their own
store, such as Firefox and Chromium, do not use it; `hlab ca trust on`
says so. Saved server
state works; a saved state that cannot be loaded (for example after a QEMU
update) is discarded and the server boots from its disk. This is reported
on the `start_server` action with the error `saved_state_discarded` and in
the log.

On Linux the server console is served by QEMU's own VNC server, so it
differs from Windows in four points:

- The VNC password has 8 characters, not 32, because QEMU checks only 8.
- A console of a server that is off does not connect: the URL is given,
  but the connection closes until the server runs. Request a new URL after
  the start.
- An open console closes when the server powers off or is saved, because
  its QEMU process ends; on Windows it stays open and shows black.
- A second `request-console` for the same server replaces the password of
  the first; connect with the newest URL and password.

The tray program has the same icon states, menu and window content as on
Windows. It is checked by the automated tray run on the test machine, in fresh
VMs of CachyOS and Kubuntu 26.04 (KDE Plasma), Ubuntu 26.04 (GNOME), Debian 13
(Xfce) and Linux Mint 27 (Cinnamon). The package adds the menu entry "HLab"; a program
built from a working copy is started with `hlab-tray` in a terminal. The
desktop places the window. On GNOME a single click on the icon is expected to open the
menu, not the window.

Some desktops show no tray icons: stock Debian GNOME (without the
extension) and MATE (without the XApp status applet). There the window opens
at start and shows a notice on top: the AppIndicator extension
(`gnome-shell-extension-appindicator`, then log in again and turn it on in
Extensions) on GNOME, the packages `xapp-sn-watcher` and
`mate-xapp-status-applet` on MATE, a tray that shows StatusNotifierItem
icons elsewhere. Closing the window keeps HLab running; the menu entry
"HLab" opens it again. Your user must be in the group `hlab` to
use the cloud, to read the logs and to save settings from the window; the
tray and `hlab` tell a user outside the group the command that adds them.
The change reaches a session only after a new login.

Faults and Storage Boxes work as on Windows. To use a box's share from the
host, mount it with `mount -t cifs` (package `cifs-utils`); it needs the
`cifs` module of the running kernel, so reboot after a kernel update before
the first mount.

## WSL2

Servers and the API are reachable from WSL2 only in NAT networking mode
with DNS tunneling turned on.
