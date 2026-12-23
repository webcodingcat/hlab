# EXPERIMENTS: hlab

What the feasibility check tried and what came out of it. The code of the
experiments is deleted; every entry contains what is needed to understand and
repeat the result.

The planning of every phase reads this file, so nothing is found out
twice.

Machine for E1 to E48: Windows 11 Pro 10.0.26300, Windows PowerShell
5.1.26100, Go 1.27.4, WSL 3.0.5.0 (kernel 6.18.58.1), user in Hyper-V
Administrators but not elevated unless stated. Hyper-V switch, VM, port ACL,
PVLAN (also `-ManagementOS`), `Convert-VHD`, `Set-VHD` and
`CreateVirtualDisk` work without elevation for members of Hyper-V
Administrators; host IP addresses, routes, WinNAT and NRPT need elevation.

## E1 Guests on an internal switch can be limited to talking to the appliance

- Result: confirmed with private VLAN; refuted with MAC allow/deny-ANY ACLs
- Checked on: 2026-11-18, Hyper-V on 10.0.26300
- By: experiment
- Status: valid

How it was checked: internal switch, Debian 13 "appliance" plus Ubuntu 24.04
and Debian 13 guests with /32 addresses and on-link gateway 172.31.1.1; a
probe in each guest pinged the appliance, a peer routed via the appliance,
and the peer directly after `ip route replace <peer>/32 dev eth0`, every ~7 s.

```
# refuted: legit traffic drops intermittently
Add-VMNetworkAdapterAcl -VMName g1 -RemoteMacAddress 02-48-4C-00-01-01 -Direction Both -Action Allow
Add-VMNetworkAdapterAcl -VMName g1 -RemoteMacAddress FF-FF-FF-FF-FF-FF -Direction Both -Action Allow
Add-VMNetworkAdapterAcl -VMName g1 -RemoteMacAddress ANY -Direction Both -Action Deny
# confirmed
Set-VMNetworkAdapterVlan -VMName appl -Promiscuous -PrimaryVlanId 10 -SecondaryVlanIdList '200'
Set-VMNetworkAdapterVlan -VMName g1 -Isolated -PrimaryVlanId 10 -SecondaryVlanId 200
Set-VMNetworkAdapterVlan -ManagementOS -VMNetworkAdapterName <switch> -Isolated -PrimaryVlanId 10 -SecondaryVlanId 200
```

Observed: no ACL: direct L2 works. Deny-ANY variant: direct blocked but
appliance pings failed in 3 of 13 rounds, guests' neighbour entry for
172.31.1.1 went FAILED. PVLAN: 43/43 rounds appliance ok, routed ok, direct
blocked. Without isolating the host vNIC too, the host lost the appliance
(0/10). MAC deny-list of only the other guests' MACs (no ANY rule): 0
failures, direct blocked.

Consequence: public segment as PVLAN (appliance promiscuous; host vNIC and
guests isolated); reserve the PVLAN IDs from the private VLAN pool; MAC
deny-lists for private adapters. MACs must be written with dashes in ACLs
(`02-48-4C-00-00-01`; the plain form is accepted by the cmdlet but rejected
by the switch with 0x80070057). Not tested: trunk and PVLAN ports on the same
switch. Measure "routed" before "direct" in tests, the order influenced the
first runs.

## E2 Ubuntu and Debian cloud images boot on Hyper-V Gen2 with NoCloud and a /32 network

- Result: confirmed
- Checked on: 2026-11-18, go-qcow2reader v0.8.0, go-diskfs v1.9.4, go-winio v0.6.4
- By: experiment
- Status: valid

How it was checked:

```
qcow2 -> raw: go-qcow2reader, sparse copy via img.Extent / ReadAt
raw -> fixed VHD: append 512-byte footer ("conectix", type 2, CHS geometry, one's-complement checksum)
Convert-VHD -Path x.vhd -DestinationPath x.vhdx -VHDType Dynamic
New-VM -Generation 2 ...; Set-VMFirmware -EnableSecureBoot On -SecureBootTemplate MicrosoftUEFICertificateAuthority
cidata: diskfs.Create(path, size, diskfs.SectorSize(2048)); close every file; Finalize(iso9660.FinalizeOptions{RockRidge: true, VolumeIdentifier: "cidata"})
network-config v2: match macaddress, set-name eth0, addresses [x/32], routes [{to: 0.0.0.0/0, via: 172.31.1.1, on-link: true}], nameservers 185.12.64.1/.2
```

Observed: Ubuntu 24.04 `.img` (3.5 GiB) converted in 16 s + 7 s, Debian 13
generic raw (3 GiB) 2.6 s + 13 s. Both boot with Secure Boot, cloud-init
reports `nocloud config-disk (/dev/sr0)` (Ubuntu cloud-init 26.1, Debian
25.1.4); both render with netplan (Debian 13: netplan + networkd);
`inet 198.19.0.4/32`, `default via 172.31.1.1 dev eth0 proto static onlink`.
Ubuntu reachable after 42-52 s without a COM port; Debian userspace 7-10 s.

Consequence: no qemu-img needed. Pitfalls: an interface without address in
network-config blocks `systemd-networkd-wait-online` ~2 min; New-VM defaults
to override: DynamicMemory, AutomaticCheckpoints, SecureBootTemplate
MicrosoftWindows, AutomaticStartAction StartIfRunning. PowerShell messages
and integration service names are localized: never parse text. A COM-port
named pipe closes on Save-VM; in the guest open `/dev/ttyS0` per write
(serial-getty's vhangup kills long-held handles).

## E3 Host route and WinNAT reach the servers and give them internet access

- Result: confirmed
- Checked on: 2026-11-18
- By: check run by the user (elevated rights)
- Status: valid

How it was checked:

```
New-NetIPAddress -InterfaceAlias "vEthernet (<switch>)" -IPAddress 198.19.0.2 -PrefixLength 30
New-NetRoute -DestinationPrefix 198.19.0.0/16 -InterfaceAlias "vEthernet (<switch>)" -NextHop 198.19.0.1 -PolicyStore ActiveStore
New-NetNat -Name <name> -InternalIPInterfaceAddressPrefix 198.19.0.0/16
appliance: 198.19.0.1/30 + 198.19.0.4/32 on eth0, default via 198.19.0.2
```

Observed: host ping 198.19.0.4 fails before the route, works after; HTTP
answer shows client 198.19.0.2. Appliance outbound (ping 1.1.1.1, TCP 443)
fails before NetNat, works after, with forwarding on the hlab adapter
disabled. All of it also works with the PVLAN of E1 in place.

Consequence: WinNAT for the public range; no forwarding on the hlab adapter
for NAT. Routes in ActiveStore vanish at reboot; NetNat and NRPT persist and
must be removed explicitly. Windows supports one WinNAT instance. Not
tested: Windows Server.

## E4 WSL2 in NAT mode reaches the servers and resolves hlab names

- Result: confirmed
- Checked on: 2026-11-18, WSL 3.0.5.0, distro Ubuntu, `networkingMode` nat, dnsTunneling on
- By: check run by the user (elevated rights)
- Status: valid

How it was checked: as E3, then from WSL `ping 198.19.0.4`, `curl
http://198.19.0.4/`, `getent hosts www.<zone>`, with and without

```
Set-NetIPInterface -InterfaceAlias "vEthernet (WSL (Hyper-V firewall))" -AddressFamily IPv4 -Forwarding Enabled
Set-NetIPInterface -InterfaceAlias "vEthernet (<switch>)" -AddressFamily IPv4 -Forwarding Enabled
```

Observed: without forwarding 100 % loss; with forwarding on both adapters
replies in ~1.4 ms; the appliance sees the WSL source address
(172.26.63.227), replies return through its default route via the host.
WSL resolves hlab names through dnsTunneling + NRPT. WSL outbound internet
unaffected. Hyper-V firewall for WSL: inbound Block, outbound Allow (no rule
needed). The WSL switch is named `WSL (Hyper-V firewall)`.

Consequence: hostnet enables forwarding on both adapters and restores the
WSL adapter's previous value on `Down` (the experiment's cleanup left it
enabled: restore must be tested). The WSL subnet and the forwarding flag
survive `wsl --shutdown`; a newly created WSL adapter starts without
forwarding (E167). The automatic WSL fallback is VirtioProxy; detect modes with
`wslinfo --networking-mode`.

## E5 NRPT rules route hlab names, zone apexes and the reverse zone to the appliance

- Result: confirmed
- Checked on: 2026-11-18, non-domain Windows 11 Pro
- By: check run by the user (elevated rights)
- Status: valid

How it was checked:

```
Add-DnsClientNrptRule -Namespace '.hlabexp.internal' -NameServers 198.19.0.1 -Comment 'hlabexp'
Add-DnsClientNrptRule -Namespace '.19.198.in-addr.arpa' -NameServers 198.19.0.1 -Comment 'hlabexp'
Add-DnsClientNrptRule -Namespace '.example.net' -NameServers 198.19.0.1 -Comment 'hlabexp'
Resolve-DnsName / [Net.Dns]::GetHostAddresses / curl.exe; Resolve-DnsName -Type PTR 198.19.0.4
```

Observed: Resolve-DnsName, .NET and curl.exe return 198.19.0.4; PTR returns
the name; the suffix rule `.example.net` also answers the apex
`example.net`; the appliance logs the queries from 198.19.0.2. `nslookup`
bypasses NRPT (asks the LAN resolver) - expected.

Consequence: exactly one NRPT rule per zone suffices. Tag rules by
`Comment`. Tests use Resolve-DnsName, never nslookup.

## E6 A chosen VHDX identifier is visible to the Linux guest

- Result: confirmed
- Checked on: 2026-11-18, go-winio v0.6.4 `vhd.CreateVirtualDisk`
- By: experiment
- Status: valid

How it was checked: `CreateVersion2.UniqueID = 12345678-9abc-4def-8123-456789abcdef`,
`Add-VMHardDiskDrive` hot-add at LUN 1, read `/dev/disk/by-id` and
`/sys/block/sdb/device/vpd_pg83` in the guest.

Observed: `Get-VHD` shows the identifier; the guest sees the disk within
~10 s without rescan. VPD 0x83 has a T10 designator `MSFT    ` + full GUID
in Windows byte order (`scsi-14d53465420202020` + `78563412bc9aef4d8123456789abcdef`)
and an NAA-6 designator `6 002248 0 78563412bc9a 456789abcdef`, which drops
GUID bytes 6-9.

Consequence: encode the volume ID in the GUID's last 6 bytes (present in both
designators); the udev rule derives `scsi-0HC_Volume_<id>` from them.
x/sys/windows has no virtdisk wrappers; use go-winio/vhd.

## E7 The server disk stays sda when a rescue disk at LUN 63 is booted

- Result: confirmed
- Checked on: 2026-11-18
- By: experiment
- Status: valid

How it was checked: LUN 0 Ubuntu differencing disk, LUN 63 Debian
differencing disk, `Set-VMFirmware -FirstBootDevice (Get-VMHardDiskDrive
-ControllerLocation 63)`, DVD on SCSI controller 1.

Observed: Debian boots with Secure Boot from `/dev/sdb1`; LUN 0 is `sda`,
LUN 63 `sdb`; the DVD is `sr0` and does not shift sdX. The SCSI host number
varied (0/1). Differencing disks and copies keep the parent's DiskIdentifier.

Consequence: rescue at LUN 63 works; reset the identifier of every disk made
from a base (`Set-VHD -ResetDiskIdentifier -Force`, no elevation needed);
never rely on the SCSI host number.

## E8 Responses can be validated against Hetzner's OpenAPI 3.1.2 description

- Result: confirmed
- Checked on: 2026-11-18, libopenapi-validator v0.16.3, libopenapi v0.42.5
- By: experiment
- Status: valid

How it was checked: load `https://docs.hetzner.cloud/cloud.spec.json`
(3,532,416 bytes, SHA-256 `3f90e2a03d37da90cde0b14744419bde101bb20829d0d870c0c3b95c5b3d1225`),
`validator.NewValidator`, `ValidateHttpResponse` for a request to
`http://api.hetzner.internal/v1/locations` with a valid and an invalid body.

Observed: document 23 ms, validator 260 ms, each validation about 1 ms, heap
152 MB; the invalid body was reported with JSON paths. A host other than the
spec's server URL still matches the paths.

Consequence: usable in unit tests; build the validator once per test
binary. `ValidateDocument()` reports the Hetzner spec itself as invalid
against the 3.1.2 meta-schema: do not gate on it.

## E9 Playwright can drive the Wails v3 tray window over CDP

- Result: refuted for the environment variable; confirmed through Wails options
- Checked on: 2026-11-18, Wails v3.1.0, WebView2 157
- By: experiment
- Status: valid

How it was checked: minimal Wails v3.1.0 app started with
`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9340`; then
with `application.Options{Windows: application.WindowsOptions{AdditionalBrowserArgs:
[]string{"--remote-debugging-port=9340"}, WebviewUserDataPath: ...}}`.

Observed: Wails clears the WebView2 variables
(`internal/webview2/webviewloader/env_create.go`,
`preventEnvAndRegistryOverrides()`), no CDP endpoint. With the option,
`/json/version` answers and `Runtime.evaluate` of a bound Go method
returns its result. Playwright itself was not run.

Consequence: the `e2e` build tag passes the flag through the options
(DECISIONS.md, approved by the user).

## E10 A non-admin interactive user can start and stop the service

- Result: confirmed
- Checked on: 2026-11-18
- By: check run by the user (elevated rights for register/cleanup)
- Status: valid

How it was checked: elevated `sc.exe create` + `sc.exe sdset <svc>
"D:(A;;CCLCSWRPWPLOCRRC;;;IU)(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)"`;
then non-elevated Go: `windows.OpenSCManager(nil, nil, SC_MANAGER_CONNECT)`,
`windows.OpenService(h, name, SERVICE_START|SERVICE_STOP|SERVICE_QUERY_STATUS)`,
`StartService`, `ControlService(STOP)`.

Observed: `StartService: <nil>`, state 4 (running); `ControlService(STOP):
<nil>`, state 1 (stopped). `mgr.Connect()` returns access denied;
`ALL_ACCESS` is always denied.

Consequence: tray and `hlab cloud start|stop` use the raw calls with minimal
rights, never `svc/mgr.Connect`.

## E11 Save, resume and shutdown of Linux guests; Windows shutdown order

- Result: confirmed
- Checked on: 2026-11-18
- By: experiment and documentation
- Status: valid

How it was checked: `Save-VM`/`Start-VM` with a running guest probe;
`Stop-VM -Force`; read `HKLM\SYSTEM\CurrentControlSet\Control\PreshutdownOrder`.

Observed: Save 0.9 s, resume 0.7 s, uptime continuous, appliance reaches the
guest again. `Stop-VM -Force` shuts down through the Shutdown integration
service (Ubuntu 6.4 s, Debian 7.6 s, appliance 2.2 s). `PreshutdownOrder`
starts with `vmms`; the default preshutdown timeout is 10 s
(`SERVICE_CONFIG_PRESHUTDOWN_INFO` raises it).

Consequence: per VM `AutomaticStopAction` = stop behaviour,
`AutomaticStartAction Nothing`; hlabd's preshutdown records state and tears
down host networking. A real Windows shutdown was not tested (LIFE-05 is
manual).

## E12 hcloud CLI v1.70.2 uses the Hetzner API under a path prefix over plain HTTP

- Result: confirmed
- Checked on: 2026-11-21
- By: experiment
- Status: valid

How it was checked: a Python fake server (standard library) answered every
path under `/hetzner/v1` with an example generated from the response
schemas of the frozen `hetzner.spec.json` (SHA-256 `3afa18f1...cb688`) and
logged each request; hcloud ran with `HCLOUD_ENDPOINT=http://127.0.0.1:8799/v1`,
`HETZNER_ENDPOINT=http://127.0.0.1:8799/hetzner/v1` and a dummy token:
`storage-box-type list`, `storage-box list|describe|create|enable-snapshot-plan|delete|folders|rollback-snapshot`,
`storage-box subaccount create`, `storage-box snapshot create`.

Observed: every request went to `/hetzner/v1/...` with the cloud token as
Bearer; lists use `page=1&per_page=50&sort=id:asc`. Waiting for an action
calls the Cloud API, `GET /v1/actions?id=<id>&...`; a 404 there fails the
command. The environment variable is `HETZNER_ENDPOINT` (config key
`hetzner_endpoint`, option `hetzner-endpoint`, flag `--hetzner-endpoint`);
a wrong name sends requests to the real `api.hetzner.com`, so tests point
`--config` at a file of their own.

Consequence: storage box actions live in the one action store with IDs
unique across both APIs and are returned by the Cloud API's action
endpoints (ARCHITECTURE.md "resource").

## E13 OpenTofu provider 1.70.2 ignores `endpoint_hetzner`; `HETZNER_ENDPOINT` works

- Result: refuted for the provider attribute, confirmed for the environment variable
- Checked on: 2026-11-21
- By: experiment and source reading
- Status: valid

How it was checked: the fake server of E12; provider block with `endpoint`
and `endpoint_hetzner`, data sources `hcloud_storage_box_types`,
`hcloud_storage_box` and resource `hcloud_storage_box`, `tofu apply` with
`TF_CLI_CONFIG_FILE=/dev/null`.

Observed: storage box requests went to the cloud endpoint (404). In
`hcloud/plugin_provider.go` (v1.70.2 and `main`) a set `endpoint_hetzner`
assigns `data.Endpoint` instead of `data.EndpointHetzner`; the storage box
resources live in that framework part. Without the attribute and with
`HETZNER_ENDPOINT` set, all requests went to `/hetzner/v1` and the apply
succeeded; the provider also waits through `GET /v1/actions?id=`.

Consequence: documentation and the CLI-06 tests set `HETZNER_ENDPOINT` for
OpenTofu (`decisions/storage-box.md`). The bug is worth reporting upstream.

## E14 `day_of_week` of a snapshot plan is 1 to 7 in the API

- Result: confirmed
- Checked on: 2026-11-21
- By: spec reading and experiment
- Status: valid

Observed: the frozen description gives `day_of_week` as integer or null,
1 Monday to 7 Sunday, null every day, in the box and in
`enable_snapshot_plan`. hcloud sends 7 for `sunday`. The provider maps its
own HCL convention (0 Sunday to 6 Saturday) to the API value. Subaccounts
also have a `name` field besides the username.

Consequence: hlab follows the API strictly and refuses 0.

## E15 Ansible hetzner.hcloud 7.2.0 uses `/hetzner/v1` and waits through the Cloud API

- Result: confirmed
- Checked on: 2026-11-21
- By: experiment
- Status: valid

How it was checked: the fake server of E12 inside WSL; ansible-core 2.22.0,
collection 7.2.0, hcloud-python 2.27.0; `module_defaults` with `api_token`,
`api_endpoint` and `api_endpoint_hetzner`; modules `storage_box_type_info`,
`storage_box_info`, `storage_box`, `storage_box_snapshot`.

Observed: all requests go to `/hetzner/v1/...` with the cloud token;
actions are polled with `GET /v1/actions/{id}` on the Cloud endpoint.
`HETZNER_ENDPOINT` alone gives the same result. `connection: local` needs
`ansible_python_interpreter` set to the uv tool's Python.

Consequence: the Cloud API returns storage box actions through both
`GET /v1/actions?id=` and `GET /v1/actions/{id}`.

## E16 The Windows SMB client talks to Samba without AD (NTLMv2, SMB 3.1.1)

- Result: confirmed from the Windows host; from WSL2 not checked (needs elevated rights)
- Checked on: 2026-11-21, Windows 10.0.26300
- By: experiment
- Status: valid

How it was checked: a throwaway Debian 13 VM (Samba 4.22.11) on the Default
Switch with two box IPs; `server role = standalone server`,
`bind interfaces only = yes`, `server min protocol = SMB2_10`,
`map to guest = never`, `restrict anonymous = 2`,
`include = /etc/samba/ip-%i.conf` with `[backup]` and a read-only
subaccount share per IP. From PowerShell without elevation:
`net use \\<ip>\backup <pw> /user:u100000 /persistent:no` and
`New-SmbMapping` for the subaccount share.

Observed: read, write and list work; the read-only share refuses writes;
`smbstatus -b` shows SMB3_11, signing AES-128-GMAC, NTLMSSP. A box's
credentials at another box's IP are refused. `smbclient -L` does not list
`%i` shares; tools without a client IP read `ip-0.0.0.0.conf` (create it
empty). UNC paths must be written to script files: Git Bash eats `\\`.

Consequence: no change. Risk: if a future Windows build blocks NTLM by
default, SMB from the host breaks (`docs/deviations.md`). SMB from WSL2 is
an assumption (DECISIONS.md) proven by the end-to-end tests of SBOX-04 and
SBOX-14.

## E17 One Debian 13 VM serves several boxes per IP over every protocol

- Result: confirmed
- Checked on: 2026-11-21
- By: experiment
- Status: valid

How it was checked: throwaway VM, Debian 13 (kernel 6.12.117), openssh
10.0p1, samba 4.22.11, apache2 2.4.71 with `libapache2-mpm-itk`, vsftpd
3.0.5, rsync 3.5.0, borgbackup 1.4.0. Box users `u100000`, `u100001`
(UID = number), subaccount `useradd -o -u 100000 -g u100000`, login shell
`/bin/sh`. Per account a root-owned chroot `/srv/chroot/<user>` with `/usr`
bind-mounted read-only, `bin`/`lib` links, `dev/{null,zero,urandom}`, `tmp`,
minimal `etc/passwd`/`group`, and `home` bind-mounted from the box data.
One sshd: `Match ... LocalPort 22` `internal-sftp -d /home` (`-R` read-only);
`LocalPort 23` a ForceCommand wrapper allowing only sftp-server, `rsync
--server` through `rrsync [-ro] /home`, `borg serve --restrict-to-path
/home` and scp. Apache: `Listen <ip>:443`, one vhost per box with SSL,
`Dav On`, basic auth from a file, `AssignUserID <box> <box>`. vsftpd: one
process, chroot to `/srv/chroot/$USER/home`, `pasv_min_port=50000`,
`pasv_max_port=50099`, explicit FTPS, per-user `write_enable=NO` for
read-only subaccounts. A routed hop (network namespaces, nftables policy
drop, accepting established/related and new TCP 21 and 50000-50099) for
passive FTP.

Observed: port 22 SFTP and scp in SFTP mode, no shell, legacy `scp -O`
fails (as at Hetzner); port 23 rsync, `scp -O`, sftp and borg work,
escapes are refused by rrsync and borg, other commands get "Command not
allowed"; read-only subaccounts write nothing over any protocol; WebDAV
PUT/MKCOL/PROPFIND work and files belong to the box's UID; FTP and FTPS
passive work through the hop without a conntrack helper, active mode does
not. Credentials of one box work over SSH and FTP at another box's IP
(landing in their own box); SMB refuses that. `nologin` breaks every
ForceCommand but `internal-sftp`; `sftp -b` needs `-o BatchMode=no` for
passwords; `fwd` is reserved in nftables.

Consequence: subaccounts share the box's UID; WebDAV needs mpm-itk (SPEC.md
"Stack"); the appliance allows TCP 50000-50099 to box IPs besides 21. A
rollback must unmount and rebind the chroot bind mounts of the box and its
subaccounts and end the box's open sessions, or users keep seeing the old
data. The scp branch of the wrapper must exec `scp -t|-f <path>` after
strict parsing, never `sh -c`.

## E18 btrfs qgroups limit a box including its snapshots; snapshots, rollback, `.zfs/snapshot`

- Result: confirmed, with rules
- Checked on: 2026-11-21
- By: experiment
- Status: valid

How it was checked: btrfs-progs 6.14 on a 20 GB dynamic data disk:
`btrfs quota enable`, per box a subvolume `home`, a level-1 qgroup
`1/<n>` with `qgroup assign 0/<home> 1/<n>` and `qgroup limit`; snapshots
with `btrfs subvolume snapshot -r -i 1/<n>`; `.zfs/snapshot` as a read-only
bind mount of the snapshot folder; rollback by `mv home home.old`, a
writable snapshot `-i 1/<n>` as new `home`, `subvolume delete home.old`,
`subvolume sync`, `qgroup clear-stale`.

Observed: the limit holds and counts snapshot data (write after snapshot
and delete fails with "Disk quota exceeded"); snapshots are read-only;
rollback restores data and the new `home` is limited again; `.zfs/snapshot`
is visible and read-only over SFTP and SMB; snapshots taken with the bind
mount in place do not nest. In a first run the accounting turned
"inconsistent" (after assigning a snapshot later and `clear-stale` while a
subvolume was still being deleted) and a write passed the limit.

Consequence: quota on `1/<n>`, never on the subvolume; snapshots only with
`-i 1/<n>`; `subvolume sync` before `clear-stale`; after each job check
`qgroup show` for "inconsistent" and run `quota rescan -w`. Snapshots live
outside the chroot (`/srv/sbox/.snapshots/<user>/<name>`). `stats` and the
change_type check come from `btrfs qgroup show --raw`.

## E19 One stored password works for every service without the plain text

- Result: confirmed
- Checked on: 2026-11-21
- By: experiment
- Status: valid

How it was checked: sha512-crypt (`$6$`) set with `usermod -p` (sshd,
vsftpd through PAM) and in `htpasswd` lines (Apache falls back to crypt(3));
the NT hash (MD4 over UTF-16LE) set with `pdbedit -a -t` and
`pdbedit --set-nt-hash`.

Observed: SSH, SFTP, rsync, Borg, FTP/FTPS, WebDAV and SMB (Windows and
smbclient) all accept the same password; `pdbedit -L -w` shows the
computed NT hash.

Consequence: hlabd computes both hashes and the storage document carries
them per account; the NT hash is unsalted and never logged or returned.
yescrypt (`$y$`) was not tested; stay with `$6$`.

## E20 hcloud 1.70.2 runs every storage box command against hlab unchanged

- Result: confirmed (three client-side quirks)
- Checked on: 2026-11-23
- By: experiment
- Status: valid

How it was checked: hcloud 1.70.2 with context `hlab-docs` (`endpoint`
`http://api.hetzner.internal/v1`, `hetzner-endpoint`
`http://api.hetzner.internal/hetzner/v1`) against the dev cloud, with
`HCLOUD_TOKEN`, `HCLOUD_ENDPOINT` and `HCLOUD_CONTEXT` cleared; a 68-step pass
over every command under `storage-box`, `storage-box subaccount`,
`storage-box snapshot` and `storage-box-type`, plus
`hcloud all list --debug --debug-file <tmp>` (the debug file holds the token
and passwords; write it outside the repo and delete it).

Observed: every command returns rc 0; refusals match Hetzner (protected
delete: `the resource is protected (protected)`; `home_directory` with `..`:
422 `invalid_input`). `all list` sends 14 requests, all to
`api.hetzner.internal`, storage boxes via `/hetzner/v1/storage_boxes`; its
`-o json` is one object of arrays incl. `storage_boxes`. hcloud waits for
storage box actions with `GET /v1/actions?id=<n>` on the Cloud endpoint.
`create -o json` prints the create response (`status` `initializing`, empty
`username`/`server`); read them with a later `describe`. Subaccounts have no
label or protection commands; labels only at create. Timings: first box
create 56 s (storage VM start), rollback 9-24 s, snapshot delete ~9 s,
other actions ~2 s.

Client quirks (no hlab change): hcloud resolves a subaccount argument by ID
or `?name=`, never by username; `describe -o json` prints Sunday as
`day_of_week` 0 (Go `time.Weekday`) while the API holds 7; rollback deletes
newer snapshots (by design, SBOX-18). In Git Bash, arguments starting with
`/` are rewritten unless `MSYS_NO_PATHCONV=1`. `hcloud api` needs
`--endpoint .../hetzner/v1` for storage box paths.

Consequence: CLI-05 rows address subaccounts by name or ID, do not check
Sunday in JSON output, and expect newer snapshots gone after a rollback.

## E21 Graphical server console through Hyper-V WMI: frame rate, key delay, CPU

- Result: frame rate and CPU confirmed (gate passed); key delay unclear
  (estimated well below the limit, direct measurement planned for the start
  of phase 23)
- Checked on: 2026-11-23, Hyper-V on 10.0.26300, AMD Ryzen AI Max+ 395
  (16 cores / 32 threads), while the e2e suite ran other VMs
- By: experiment (read-only WMI calls against running hlab-dev VMs; no key
  was sent to any VM)
- Status: valid for frames and CPU; key delay planned

Gate (`decisions/server-console.md`): graphical only with about 5 frames/s
at 1024x768, a key press visible within about 0.5 s and at most one CPU core
of hlabd per open console.

How it was checked: a Go 1.27.4 program (non-elevated, user in Hyper-V
Administrators) in its own module with `github.com/go-ole/go-ole` v1.3.0 and
`golang.org/x/sys` v0.50.0, against `hlab-dev-server-687` (Ubuntu 24.04 at
the tty1 login prompt, `Msvm_VideoHead` 1024x768, 32 bpp). Lookups:
`Msvm_ComputerSystem WHERE ElementName=<vm>` gives `Name` (GUID);
`Msvm_VirtualSystemSettingData WHERE VirtualSystemIdentifier=<guid> AND
VirtualSystemType='Microsoft:Hyper-V:System:Realized'`;
`Msvm_VideoHead WHERE SystemName=<guid>`;
`Msvm_Keyboard WHERE SystemName=<guid>`. Frame call: `ExecMethod` on the
`Msvm_VirtualSystemManagementService` path, method
`GetVirtualSystemThumbnailImage`, in-parameters `TargetSystem` = VSSD path
(BSTR), `WidthPixels`/`HeightPixels` (VT_I4); one in-parameter object is
reused for every frame. Frames polled back to back, or with a 200 ms start
interval for the 5 frames/s cap. CPU from the localized counter
`\Prozess(*)\Prozessorzeit (%)` (English `\Process(*)\% Processor Time`),
sampled every 2 s for 24 s; readable without elevation, while the CPU of
`vmms.exe` in `Get-Process` is not.

Observed (1024x768 unless stated):

| Run | frames/s | ms per frame p50 / p95 | probe process | vmms.exe | vmwp.exe (all) |
|---|---|---|---|---|---|
| idle baseline | - | - | - | 0.11 cores | 0.02 cores |
| 1 console, uncapped | 7.3-7.7 | 126-133 / 145-151 | 0.03 cores | 0.96 cores | 0.09 cores |
| 1 console, capped at 5/s | 5.0 | 131 / 147 | 0.03 cores | 0.69 cores | 0.07 cores |
| 3 consoles at once, uncapped | 5.3-5.6 each | 178-186 / 197-203 | 0.07 cores (all three) | 2.73 cores | 0.16 cores |
| 1 console, 640x480 | 21.7 | 45 / 53 | - | - | - |

- The frame is RGB565 little endian (`r = v>>11`, `g = v>>5&63`,
  `b = v&31`), 1024*768*2 + 4 bytes: four trailing zero bytes. The decoded
  frame showed the real login screen.
- `Msvm_Keyboard.IsKeyPressed` (read-only, same call path as `TypeKey`):
  4.2-4.8 ms p50, max 6 ms.
- The cost is CPU in `vmms.exe` (about 0.13 core-seconds per frame,
  roughly proportional to the requested pixel count), not in the caller.
  The calling process (the later hlabd) stays near 0.03 cores per console.

Key delay (not measured, no input was sent to dev VMs): estimate = `TypeKey`
call (~5 ms) + guest echo (ms) + wait for the next frame (at most one frame
interval, 200 ms at 5/s) + one capture (~130 ms) + a raw frame over the
loopback (<20 ms), about 0.15-0.35 s, below the 0.5 s limit.

Pitfalls:
- Do not use the WbemScripting automation layer (`SWbemLocator`, `oleutil`
  on `SWbemObject`) for frames: it returns `uint8[]` as a SAFEARRAY of
  VARIANTs (VT 12); building and freeing 1.5 million VARIANTs per frame cost
  330 ms and 0.7-0.8 cores in the caller (measured 1.6-2.1 frames/s). Use the
  raw `IWbemServices` / `IWbemClassObject` vtables:
  `CoCreateInstance(CLSID_WbemLocator {4590F811-1D3A-11D0-891F-00AA004B2E24},
  CLSCTX_INPROC_SERVER, IID_IWbemLocator {DC12A687-737F-11CF-884D-00AA004B2E24})`,
  `IWbemLocator.ConnectServer` (vtable index 3),
  `CoSetProxyBlanket(svc, 10, 0, nil, 3, 3, nil, 0)`, IWbemServices
  `GetObject` 6 / `ExecMethod` 24, IWbemClassObject `Get` 4 / `Put` 5 /
  `SpawnInstance` 15 / `GetMethod` 19. `ImageData` then is VT_ARRAY|VT_UI1
  and is copied with `SafeArrayAccessData` in one step; `VariantClear` it
  and release the out-parameter object every frame.
- go-ole's `SafeArrayConversion.ToByteArray` calls `SafeArrayGetElement`
  per byte; equally unusable for frames.
- Parallel consoles share vmms; with three, each drops to about 5.5
  frames/s. Cap the poll rate (5/s), poll only while a client is connected,
  and request a frame right after a key or pointer event instead of waiting
  for the timer.
- The dev host's CPU baseline jumps by several cores while the e2e suite
  runs; per-process counters are needed, a system-wide idle delta is too
  noisy.

Planned for the start of phase 23 (key delay, needs input to a VM): on a
test VM of the phase at a text login prompt (not a dev-service VM in use),
call `Msvm_Keyboard.TypeKey(0x41)` through the raw vtable path five times.
Before each press, record every screen hash seen during 1.5 s (the blinking
cursor gives two states); after the press, poll frames back to back until a
hash appears that was not seen before; then send Backspace (0x08). Pass: the
median of the five delays is at most 0.5 s minus one frame interval at the
chosen cap (about 0.3 s at 5 frames/s, since the check polls uncapped), and
`TypeKey` returns within 100 ms. Repeat the 5 frames/s run of the table on
the same VM: pass if it reaches 5 frames/s at 1024x768 and the probe plus
`vmms.exe` stay at or below one core. Record the values here.

Consequence: the console is graphical (alternative (a)) unless the key
check fails. hlabd's console source calls WMI through raw COM vtables
(go-ole v1.3.0 is already an indirect dependency; `golang.org/x/sys/windows`
alone suffices), caps polling at 5 frames/s, and diffs frames in Go before
sending. Most CPU of one console is in `vmms.exe` (about 0.7 cores at 5/s);
the documentation should say so.

## E22 The tray's WebView2 connects to a loopback WebSocket and runs noVNC 1.7.0

- Result: confirmed
- Checked on: 2026-11-23
- By: experiment
- Status: valid

How it was checked: a minimal Wails v3.1.0 app (`application.New`,
`AssetFileServerFS`, one window) with a Go listener on `127.0.0.1:0` using
`github.com/coder/websocket` v1.8.14 (`websocket.Accept` with
`OriginPatterns: []string{"wails.localhost"}`, then
`websocket.NetConn(ctx, c, websocket.MessageBinary)`). First a plain page
(`new WebSocket("ws://127.0.0.1:<port>/<token>")`, `binaryType =
"arraybuffer"`, binary round trip); then a Svelte 5.58.0 page built by Vite
8.3.8 with the project's `vite.config.ts` (no `build.target`) that does
`import RFB from "@novnc/novnc"` (1.7.0) and `new RFB(el,
"ws://127.0.0.1:<port>/tok", { credentials: { password } })`; the Go side
spoke the RFB 3.8 handshake with VNC Authentication.

Observed: WebView2 `Edg/157.0.0.0`; request `Origin: http://wails.localhost`;
binary bytes round-trip unchanged; noVNC sends no `Sec-WebSocket-Protocol`,
answers `RFB 003.008\n`, picks security type 2, and its response equals
DES-ECB of the challenge with the 8-byte password whose key bytes are
bit-reversed (Go `crypto/des`). No mixed-content block and no local network
prompt. `vite build` succeeds with the default target (211 kB, 66 kB gzip);
the top-level await of noVNC's `core/util/browser.js` stays in the bundle
and runs in WebView2. `svelte-check --fail-on-warnings` fails with TS7016
("Could not find a declaration file for module '@novnc/novnc'"); a local
`src/novnc.d.ts` with `declare module "@novnc/novnc" { export default class
RFB extends EventTarget { ... } }` fixes it (`@types/novnc__novnc` exists
only for 1.6.0).

Pitfalls: Wails creates a WebView2 data folder `%APPDATA%\<exe name>`
(delete it after an experiment); the page origin on Windows is
`http://wails.localhost`, which must be in `OriginPatterns` (coder/websocket
rejects foreign origins by default); the server must not require a
subprotocol.

Consequence: the tray's loopback ws-to-wss proxy works as planned; the
frontend needs a noVNC type declaration file; no Vite target change. Loading
noVNC with a dynamic `import()` in the console window keeps its top-level
await out of the main window's start.

## E23 Port 443 on the appliance address 198.19.0.1 is free

- Result: confirmed
- Checked on: 2026-11-23
- By: code reading of `internal/agent` (not run)
- Status: valid

Observed: in the root namespace the agent binds `Config.API.Listen`
(`198.19.0.1:80`), DNS on `198.19.0.1:53` and `185.12.64.1/2:53`, and the
metadata service `169.254.169.254:80` in the VRFs. HAProxy binds `:<port>`
(also 443) only inside the per-load-balancer netns `lb<ID>`. Port 443 in
`firewall_linux.go` is the storage boxes' WebDAV, filtered by the boxes'
own routed /32 addresses. The nftables `input` chain of `inet hlab` has
policy accept and only drops metadata spoofing. The DNS zone
`hetzner.internal` holds only `api.hetzner.internal` (from
`Config.API.Listen`) and storage box names.

Consequence: the console forward can listen on `198.19.0.1:443`; the
agent's DNS needs a new A record for `console.hetzner.internal` (from
`Config.Console`), as ARCHITECTURE.md already says.

## E24 The tray opens, focuses and closes a second window and Playwright drives it

- Result: confirmed
- Checked on: 2026-11-23
- By: experiment (phase 23), Wails v3.1.0, WebView2 157, playwright-core 1.65.1, noVNC 1.7.0
- Status: valid

Observed: a bound service creates a `WebviewWindow` at runtime with
`URL: "/#/console/<id>"` and a title; the hash route loads from the bundled
asset server and noVNC connects. A second `Open` shows, restores and
focuses the existing window. `Close()` and the window's X close it for real
(page gone in under 50 ms, RFB connection ends); the main window's
`WindowClosing` hide hook is per window and still only hides the main
window. Every window builds its own WebView2 environment from the
app-wide `AdditionalBrowserArgs`/`WebviewUserDataPath` of the e2e build
without error. Playwright `connectOverCDP` sees the console page in the
single context, reads canvas pixels with `getImageData` and sends keys,
`Control+Alt+Delete` included, which reach the RFB server as keysyms.
noVNC sends `SetPixelFormat` 32 bpp, little endian, red shift 0, blue
shift 16. Pitfalls: `Close()` is asynchronous and `GetByName` returns the
first match, so the service keeps its own window map under a mutex and
clears it in the window's `WindowClosing` listener; the new page appears
first as `about:blank`, so tests wait for a page whose URL holds
`#/console/<id>`; one run of six hung after `app.Run()` returned, so the
launcher stops the tray hard after a deadline. Not tested: focusing from a
pure background state (Windows may refuse `SetForegroundWindow`).

Repeat: a Wails v3.1.0 probe with a hide-on-close main window and a bound
`Console` service (`Open`, `Close`), a loopback RFB 3.8 server with a
two-colour 320x240 screen that logs KeyEvents, and a Node script that
attaches over CDP, opens, focuses and closes the windows and reads pixels.

## E25 Hyper-V console input, frames in every VM state, and guest input devices

- Result: confirmed (key delay gate passed; two WMI methods unusable)
- Checked on: 2026-11-23
- By: experiment (phase 23) on Windows 11 Pro 10.0.26300, Ubuntu 24.04.5 cloud image (kernel 6.8.0-147), Go raw WMI vtables as in E21, no elevation
- Status: valid

Observed:
- Key delay: `Msvm_Keyboard.TypeKey(0x41)` at the tty1 login prompt was
  visible after a median of 135 ms (max 179 ms) when frames are grabbed
  right after the input; with frames only from a 200 ms timer the median
  was 258 ms (max 311 ms). One input call takes about 5 ms (first call in
  a process about 40 ms).
- 5 frames/s at 1024x768, three runs: 5.01 frames/s, p95 144 ms per frame,
  no errors, caller 0.01-0.02 cores, `vmms.exe` 0.59-0.61 cores (max 0.81),
  idle 0.03.
- Keyboard: `PressKey`/`ReleaseKey`/`TypeKey(UInt32 KeyCode)` with held
  Shift, Ctrl and Alt (left and right VKs) arrive in order. VK_HOME 0x24
  never sends its key-up (the guest keeps HOME held); `TypeText` produces
  garbage; VK_OEM_102, VK_CLEAR and 0x15 return 32773. Hyper-V emulates no
  autorepeat. `TypeScancodes(UInt8Array Scancodes)` takes scan code set 1:
  break = make | 0x80, the 0xE0 prefix precedes make and break, make and
  break may go in separate calls; it releases HOME correctly.
- Mouse: `SetAbsolutePosition(SInt32, SInt32)` takes pixels of the current
  resolution (clamped above, negative values rejected with 32773);
  `SetButtonState(UInt32 ButtonIndex, Boolean IsDown)` index 1 left,
  2 right, 3 middle; `SetScrollPosition(SInt32)` in steps of 120 (+120
  wheel up), smaller deltas do nothing. Each call 6-8 ms.
- `GetVirtualSystemThumbnailImage`: ReturnValue 0 with a frame while
  running and when saved (the last screen); 32775 while off, starting,
  shutting down or saving; 32779 while restoring; never a job. After a
  guest resolution change (1024x768 to 1280x800, `Msvm_VideoHead`
  changes) a request at the old size returns a scaled image and one at the
  new size w·h·2+4 bytes.
- Guest: the stock image loads `hid_hyperv` and `hyperv_keyboard`;
  "Microsoft Vmbus HID-compliant Mouse" (ABS 0..32767, wheel) and
  "AT Translated Set 2 keyboard" appear in `/proc/bus/input/devices` with
  `/dev/input/event*` readable by root over SSH.
- Invalid values come back as ReturnValue 32773 with HRESULT 0; `UInt8Array`
  parameters are built as VT_ARRAY|VT_UI1.

Consequence: the graphical console passes the gate (decisions/server-console.md).
Keys go through `TypeScancodes` with a keysym → set-1 table (down = make,
up = break, client autorepeat forwarded as further makes), never
`TypeText`, and HOME never through a VK. Frames are grabbed right after
an input event as well as on the poll timer. A non-zero thumbnail
ReturnValue means "no picture now": keep the connection, show the last or
a black frame. A changed `Msvm_VideoHead` triggers a DesktopSize update.
RFB button bits 0/1/2 map to Hyper-V indexes 1/3/2, buttons 4/5 to scroll
±120. The e2e test finds the guest input devices by name in
`/proc/bus/input/devices`.

Repeat: a throwaway project and an Ubuntu 24.04 cx23 server in the dev
service; a Go probe that calls the methods above through raw WMI vtables
and hashes frames until one changes; a root `python3` reader of
`/dev/input/event*` over SSH; `Get-Counter` on `vmms.exe`; `Save-VM`,
`Start-VM` and `hcloud server poweroff/poweron` for the VM states.

## E26 Pause, save and hard stop of a paused Hyper-V VM

- Result: confirmed (`Save-VM` and `Stop-VM -TurnOff` both accept a paused VM)
- Checked on: 2026-11-24, Hyper-V on 10.0.26300, Debian 13 server (kernel 6.12.117+deb13-amd64) of a throwaway project in the dev service, no elevation
- By: experiment
- Status: valid

How it was checked: the PowerShell cmdlets the platform uses
(`internal/platform/hyperv`), state read from `Get-VM` and
`Msvm_ComputerSystem.EnabledState`; a guest loop writing `date +%s.%N`
every 0.2 s.

```
Suspend-VM -Name $n                      # 0.46 s; State Paused, EnabledState 9
Suspend-VM -Name $n                      # again: warning "already in this state", no error
Save-VM -Name $n                         # on Paused: 1.35 s, State Saved (EnabledState 6)
Resume-VM -Name $n                       # on Saved or Off: error "cannot be performed in the current state"
Start-VM -Name $n                        # from Saved: 0.77 s, Running
Stop-VM -Name $n -TurnOff -Force         # on Paused: 0.22 s, State Off (EnabledState 3)
Stop-VM -Name $n -Force                  # graceful, on Paused: returns without error, State Off
```

Observed: a 30 s pause left a 30.4 s gap in the guest's tick log; after
`Resume-VM` the guest clock was right at once (no step needed), no
soft-lockup or RCU warning in the kernel log. After Paused, Save, Start
the guest time matched the host within 1 s.

Consequence: `server_crash` on a frozen server can run `PowerStop`
directly, and `PowerSave` (cloud stop with stop behaviour "save") works on
paused VMs; neither needs `Resume-VM` first. `PowerResume` works only on a
Paused VM (it fails on Saved and Off), so ending a freeze checks the state
first. Paused is `EnabledState` 9 on this host (not 32768 as
`research/fault-injection.md` says); the platform already maps 9 and 32788.

## E27 Hyper-V `MaximumIOPS` applies live on Windows 11 client Hyper-V

- Result: confirmed
- Checked on: 2026-11-24, same VM as E26, no elevation (member of Hyper-V Administrators)
- By: experiment
- Status: valid

How it was checked: in the running guest
`dd if=/dev/zero of=<file> bs=8k count=1000 oflag=direct` on the volume
(LUN 1) and on the system disk (LUN 0) before, with and after the limit.

```
Set-VMHardDiskDrive -VMName $n -ControllerType SCSI -ControllerNumber 0 -ControllerLocation 1 -MaximumIOPS 100   # 0.71 s
Set-VMHardDiskDrive -VMName $n -ControllerType SCSI -ControllerNumber 0 -ControllerLocation 0 -MaximumIOPS 200
Get-VMHardDiskDrive -VMName $n | Set-VMHardDiskDrive -MaximumIOPS 0                                              # removes both
```

Observed: volume 0.16 s (51.7 MB/s) unlimited, 9.2 s (892 kB/s) at 100;
system disk 0.12 s unlimited, 4.0 s at 200; 200 writes of 64 KiB at 100
took 15.1 s (8 KiB normalisation: 1600 / 100 = 16 s expected); 500 direct
8 KiB reads at 100 took 4.9 s (reads are limited too); after
`-MaximumIOPS 0` back to 0.13 s. The VM stayed Running throughout.

Consequence: `SetDiskIOPS` as planned; the limit takes effect within a
second without any guest action. The first second runs slightly above the
limit (about 110 IOPS at 100). The unit is 8 KiB I/Os, so UI and
documentation should say so.

## E28 Hot-removing and re-adding a data VHDX on a running Debian 13 guest

- Result: confirmed with a correction: what the guest sees depends on whether the filesystem is busy
- Checked on: 2026-11-24, same VM as E26, ext4 volume mounted by systemd from `/etc/fstab` (`/dev/disk/by-id/scsi-0HC_Volume_<id>`, `nofail`)
- By: experiment
- Status: superseded (phase 26 observed that an idle volume with `automount` is mounted again by hlab's udev rule once the disk is re-added; "Nothing was remounted automatically" holds only for a plain fstab mount as used here, and a busy volume still needs the remount, see ARCHITECTURE.md; 2026-11-24)

How it was checked: a guest loop appending to a file on the volume, then

```
Get-VMHardDiskDrive -VMName $n -ControllerType SCSI -ControllerNumber 0 -ControllerLocation 1 | Remove-VMHardDiskDrive   # 0.95 s, as the user
Add-VMHardDiskDrive -VMName $n -ControllerType SCSI -ControllerNumber 0 -ControllerLocation 1 -Path <volume vhdx>
#   as the user: AccessDenied 0x80070005 "no permission to open the attachment"
# re-add therefore through hlabd (LocalSystem): hcloud volume detach, hcloud volume attach
```

Observed:
- Not busy (the loop opened and closed the file per write): the kernel
  logged `device offline error` and `Aborting journal`, then systemd
  unmounted the filesystem by itself (the fstab mount unit is bound to the
  device). Later writes to the mount point succeeded silently on the root
  disk (`rc=0`), not with an I/O error.
- Busy (a process with an open file and its working directory on the
  volume): unmount failed, the filesystem stayed mounted on the dead
  device, `EXT4-fs (sdb): shut down requested`, every access returned
  `Input/output error`.
- Re-adding at the same LUN: the guest registered the disk within about
  10 s, as `sdb` again when the old one was unmounted, else as the next
  free name `sdc`. `/dev/disk/by-id/scsi-0HC_Volume_<id>` pointed to the
  new device in both cases. Nothing was remounted automatically.
  `mount /mnt/HC_Volume_<id>` worked at once, ext4 replayed its journal
  ("recovery complete"), data written before the removal was there. In the
  busy case the new mount stacks on the dead one, which goes away only
  after its users end (`umount -l` or ending the processes).
- `Remove-VMHardDiskDrive` deletes the VM's own access entry on the VHDX;
  `Add-VMHardDiskDrive` then needs a caller with write access to the file
  (hlabd as LocalSystem has it; the interactive user only has read on
  `C:\ProgramData\hlab-dev\data\volumes`). hlab's `DetachDisk` of a disk
  already missing on the VM completed without error.

Consequence: `volume_unavailable` works as planned; `Restore` re-adds at
the same LUN and the by-id name stays right. The user documentation must
say that the guest either loses the mount (writes then land on the system
disk under the empty mount point) or keeps a dead mount with I/O errors,
and that after the fault the volume is mounted again (`umount -l` first in
the busy case). Tests of this fault run the platform calls through hlabd,
not as the interactive user.

## E29 netem with seed, tc on VRF interfaces and an extra nftables forward table on Debian 13

- Result: confirmed, with corrections (the forward hook sees the VRF device as `iifname`; the agent's netlink library has no netem seed)
- Checked on: 2026-11-24, Debian 13 VM kernel 6.12.117+deb13-amd64 (Debian `generic` image like the appliance), iproute2 6.15.0, nftables 1.1.3 (installed in the throwaway VM; the agent itself uses google/nftables v0.3.0 and vishvananda/netlink v1.3.1)
- By: experiment
- Status: valid

How it was checked: network namespaces in the VM modelled on the
appliance: router `r` with `p0` in the main table (public) and `t20`
enslaved to `vrf20` (table 1020, private); two hosts behind each on a
bridge, each with a `/32` and an on-link gateway, so host-to-host traffic
enters and leaves the same router interface; `send_redirects=0`. Loss
measured as the missing `icmp_seq` of `ping -c 200 -i 0.005`.

```
tc qdisc replace dev p0 root netem loss random 10% seed 42
tc qdisc add dev t20 root handle 1: htb default 1
tc class add dev t20 parent 1: classid 1:1 htb rate 10gbit
tc class add dev t20 parent 1: classid 1:10 htb rate 10gbit
tc qdisc add dev t20 parent 1:10 handle 10: netem loss random 10% seed 42      # or: delay 50ms 10ms limit 100000
tc filter add dev t20 parent 1: protocol ip prio 1 flower dst_ip 10.0.0.7 classid 1:10
tc filter add dev t20 parent 1: protocol ip prio 2 flower src_ip 10.0.0.7 classid 1:10
# prio variant: root handle 1: prio bands 3 priomap 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1, netem on parent 1:3
table inet hlab_fault { chain fw_chain { type filter hook forward priority -10; policy accept;
  ip saddr 10.0.0.5 ip daddr 10.0.0.7 numgen inc mod 10 { 2, 5 } counter drop;
  ip saddr { 198.19.4.10 } ip daddr { 198.19.4.20 } meta mark set 0x10 counter; } }
tc filter add dev p0 parent 1: protocol ip prio 1 handle 0x10 fw classid 1:10   # mark from forward -> netem child
```

Observed:
- Seed: with the netem child behind flower filters for exactly one flow,
  every run with seed 42 lost the same 41 packets (7 14 19 20 ... 193), on
  HTB and prio parents, on `p0` and `t20`, and after a reboot of the VM.
  Seed 43 and no seed gave other patterns. As root qdisc on `p0` (which
  also sees ARP and IPv6 neighbour traffic) runs agreed only for the first
  ~90 packets, then shifted by one. Without `seed`, `tc qdisc show`
  reports the seed the kernel chose. Seeds up to 2^64-1 are accepted. A
  fixed delay in the same netem leaves the loss pattern unchanged; delay
  with jitter changes it (jitter draws from the same generator), and it is
  again identical run to run.
- Latency: `delay 50ms 10ms` on egress of both router interfaces, filtered
  on the server's address (public) or the address pair (VRF): RTT
  86-114 ms, avg 100 ms, public and private alike; other traffic unchanged
  (0.1 ms); deleting the root qdisc restored 0.1 ms. Flower filters on a
  VRF slave work normally.
- nftables: `inet hlab` (forward priority 0, prerouting), `inet hlab_fw`
  (forward priority 10, `ct state established,related accept`) and
  `inet hlab_fault` (forward priority -10) load and work together;
  deleting `hlab_fault` leaves the others intact. The forward chain ran
  once per packet (36 counts for 20 requests and 16 replies). For VRF
  traffic the forward hook sees `iifname "vrf20"` (not `t20`), `oifname
  "t20"` and `meta sdifname "t20"`; prerouting runs twice (with `t20` and
  with `vrf20`). `numgen inc` after the address match dropped exactly
  packets 3, 6, 13, 16. A mark set in the forward hook is seen by a tc
  `fw` filter on egress (80 ms added).
- Offloads: `hv_netvsc` has GRO, GSO, TSO and LRO on (LRO is the
  vSwitch's receive coalescing); all four switch off with
  `ethtool -K eth0 gro off gso off tso off lro off` and back on; VLAN
  devices accept `gro off` too. The kernel logs "htb: netem qdisc 10: is
  non-work-conserving?" when netem sits under HTB (harmless; none with
  prio); HTB at 10gbit warns about a big quantum (harmless, set `quantum`).
- Syntax: netem has no `jitter` keyword (`delay 50ms 10ms`); `tc qdisc
  replace` resets every parameter not given (`limit` back to 1000).
- Libraries: vishvananda/netlink v1.3.1 `Netem` has no seed field (no
  `TCA_NETEM_PRNG_SEED`) and no delay distribution; `Flower`, `Fw`, HTB and
  prio are there. google/nftables v0.3.0 has `expr.Numgen`.

Consequence: per-fault netem children selected by flower filters (or by a
mark set in `hlab_fault`) give repeatable loss for the same packet
sequence; the agent sets the seed through `tc` (iproute2 is in the
appliance image) or adds the raw seed attribute itself. Rules in
`hlab_fault` for private traffic match `oifname`/`meta sdifname t<vlan>`
or `iifname vrf<vlan>` together with the address, because private ranges
of different projects may overlap. A flow reaches only one netem child, so
a flow hit by a loss and a latency fault needs one netem with both
settings. GRO, GSO, TSO and LRO go off on the appliance's physical
adapters (public and trunk), not only on VLAN subinterfaces. Forward-hook
rules do not touch traffic between a server and the appliance's own
services (DNS, metadata, API proxy, console); a cut that should stop those
too needs input and output chains.

Repeat: a throwaway project with a Debian 13 cx23 server and a 10 GB ext4
volume in the dev service (`hcloud` with
`HCLOUD_ENDPOINT=http://api.hetzner.internal/v1` and a project token), SSH
as root; the namespace topology above built with `ip netns` and
`ip link add ... type veth|bridge|vrf`; `apt-get install nftables` inside
the VM only for the nft CLI.

## E30 Download, checksum and qcow2 conversion of the EL, Fedora and openSUSE cloud images through hlab's pipeline

- Result: confirmed for conversion; refuted for the checksum parser (BSD format) and partly for downloads (a Fedora mirror blocks Go's User-Agent)
- Checked on: 2026-11-24, Windows 11 Pro 26300, Hyper-V, Go 1.27.4, go-qcow2reader v0.8.0, hlab `internal/images` and `hyperv.ConvertToDynamic` at commit b3441e9
- By: experiment
- Status: valid

How it was checked: a small `package main` inside the module
(`.project/research/experiments/images/conv`, gitignored) builds
`images.New(images.Options{Catalog: {name: {URL, ChecksumURL, Format:
"qcow2"}}, Convert: hyperv.New(...).ConvertToDynamic})` and calls `Ensure`;
a second pass served local GNU-format copies of the BSD checksum files
through a `file` transport. The qcow2 headers were read from the first 112
bytes (HTTP range request).

```
ensure rocky-10: err=images: rocky-10: checksum file .../Rocky-10-GenericCloud-Base.latest.x86_64.qcow2.CHECKSUM: no entry for Rocky-10-GenericCloud-Base.latest.x86_64.qcow2
ensure fedora-44: err=... GET https://download.fedoraproject.org/.../Fedora-Cloud-44-1.7-x86_64-CHECKSUM: 403 Forbidden
ensure alma-10: base=...\alma-10.vhdx err=<nil> (1m32s)
curl -A Go-http-client/1.1 https://mirror.dogado.de/fedora/.../Fedora-Cloud-44-1.7-x86_64-CHECKSUM -> 403; -A hlab/0.1 -> 200
```

Observed:
- Checksum files: GNU format (`hash  name`, works today) for Alma (one
  `CHECKSUM` per folder, listing the `-latest` names) and openSUSE
  (`.sha256`); BSD format (`SHA256 (name) = hash`, fails in
  `images.findSum`) for Rocky `.CHECKSUM`, CentOS Stream `.SHA256SUM` and
  Fedora `-CHECKSUM` (PGP clear-signed, with `#` lines). With GNU copies
  all 11 images downloaded, verified and converted.
- qcow2: all 11 are version 3, 64 KiB clusters, incompatible features 0
  (no extended L2, no external data file, no zstd, no backing file);
  go-qcow2reader v0.8.0 needs no change. Virtual sizes 10 GiB (Rocky,
  Alma, CentOS Stream), 5 GiB (Fedora), 1.43 GiB (openSUSE); conversion
  1.5 to 5 min per image.
- Downloads: `download.fedoraproject.org` redirects to a random mirror;
  `mirror.dogado.de` answers 403 to Go's default User-Agent and 200 to any
  other; one of 11 pipeline runs failed this way.
- Sources (2026-11-24): Rocky
  `https://dl.rockylinux.org/pub/rocky/<8|9|10>/images/x86_64/Rocky-<v>-GenericCloud-Base.latest.x86_64.qcow2`
  with `<same>.CHECKSUM`; Alma
  `https://repo.almalinux.org/almalinux/<8|9|10>/cloud/x86_64/images/AlmaLinux-<v>-GenericCloud-latest.x86_64.qcow2`
  with `CHECKSUM` in the folder; CentOS Stream
  `https://cloud.centos.org/centos/<9|10>-stream/x86_64/images/CentOS-Stream-GenericCloud-<v>-latest.x86_64.qcow2`
  with `<same>.SHA256SUM`; Fedora
  `https://download.fedoraproject.org/pub/fedora/linux/releases/<43|44>/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-<43-1.6|44-1.7>.x86_64.qcow2`
  with `Fedora-Cloud-<43-1.6|44-1.7>-x86_64-CHECKSUM`; openSUSE
  `https://download.opensuse.org/distribution/leap/16.0/appliances/Leap-16.0-Minimal-VM.x86_64-Cloud.qcow2`
  with `<same>.sha256`. Rocky, Alma, CentOS Stream and openSUSE prune old
  builds, so their `latest` file and the current checksum file are used;
  Fedora's release tree is frozen.
- Real API values (`hcloud image list --type system -a x86`, read-only):
  rocky-8 45780948, centos-stream-9 59752342 (os_version "Stream 9"),
  rocky-9 76766499, alma-8 104788983, alma-9 104788996, centos-stream-10
  210163277 ("Stream 10"), alma-10 245249013, rocky-10 245249370,
  fedora-43 342035601 (deprecation announced 2026-11-12, unavailable_after
  2027-02-09T00:00:00Z), opensuse-16 342262088, fedora-44 387893188; all
  disk_size 5, rapid_deploy true; created dates and descriptions from the
  same call (kept in `experiments/images/real-images.json`).

Method of E31-E34: each server was created through the dev API from
debian-12 with `start_after_create: false` (cx23, fsn1, private network
attached at create, user_data with `write_files` and `runcmd` markers,
with or without an SSH key); its system disk was then replaced by a copy
of the converted base (`Resize-VHD` to 40 GB, `Set-VMHardDiskDrive` at
SCSI 0/0), so the VM is otherwise hlab's own (Gen2, Secure Boot template
MicrosoftUEFICertificateAuthority, COM1, hlab's cidata). After poweron:
SSH and a check script, `reset_password` and a password login, a 10 GB
ext4 volume with automount attached while running, `attach_to_network` of
a second network while running, `reboot` through the API and the checks
again.

Consequence: `findSum` also parses BSD lines and skips PGP and `#` lines;
the image HTTP client sends an `hlab/<version>` User-Agent and retries
once on a non-200 answer.

Repeat: scripts in `.project/research/experiments/images/tools/`
(`run.py`, `guestcheck.sh`); set `MSYS_NO_PATHCONV=1` in Git Bash; the
swapped disk copy has to be deleted by hand.

## E31 rocky-9/10, alma-9/10, centos-stream-9/10 on Hyper-V Gen2 with hlab's seed and hooks

- Result: confirmed, no change needed
- Checked on: 2026-11-24, Rocky 9.9 / 10.3, AlmaLinux 9.9 / 10.3, CentOS Stream 9 (5.14.0-765) / 10 (6.12.0-284), cloud-init 24.4; dev cloud at b3441e9
- By: experiment (method in E30)
- Status: valid

Observed:
- Boot with Secure Boot on; `hv_vmbus`, `hv_storvsc`, `hv_netvsc` in the
  initramfs; `console=ttyS0,115200n8`; SSH 13 to 38 s after poweron. EL10
  is built for x86-64-v3 (AVX2) and boots on this host (processor
  compatibility off).
- NoCloud: hostname, user_data, root SSH key, create-time root password,
  root disk grown to 40 GB.
- Network: EL9 renders sysconfig, EL10 NetworkManager keyfiles; both get
  the /32, `172.31.1.1 scope link` and the default route; outbound, DNS
  and SSH from the host work; the private network at create gets its /32
  and range route.
- Hooks with SELinux enforcing, 0 AVC denials: password reset, volume
  symlink and automount with fstab line, hot-added adapter through the
  `ip` path (networkd inactive), sshd drop-in (`permitrootlogin yes`),
  `hlab-sync`; after the API reboot the seed re-renders the hot-added
  adapter and fstab mounts the volume.
- `cloud-init status` ends "degraded done" with exit code 2: the
  network-config v2 schema of cloud-init 24.4 to 25.3 rejects `on-link`
  in routes; without it the file validates, and the NetworkManager and
  sysconfig renderers ignore the key anyway.
- cloud-init creates the distro's default user (`rocky`, `almalinux`,
  `cloud-user`) with the SSH key and passwordless sudo.

Consequence: these six images work with the existing seed and hooks.

## E32 rocky-8 and alma-8: hlab's hooks fail on Python 3.6, fixed in the vendor script

- Result: refuted as is; confirmed with a hook change
- Checked on: 2026-11-24, Rocky 8.10, AlmaLinux 8.10, cloud-init 23.4, platform-python 3.6.8
- By: experiment (method in E30)
- Status: valid

```
journalctl -u hlab-guest: TypeError: __init__() got an unexpected keyword argument 'text'
hlab-volume@199: TypeError: __init__() got an unexpected keyword argument 'capture_output'
rocky-8 hlab-guest.service: ExecMainStatus=203 (no /usr/bin/python3)
API reset_password: server_error "the server did not confirm the password reset within 2m0s"
```

Observed: boot, Secure Boot, drivers, the sysconfig /32 network, the
private network at create, create-time password, user_data, sshd drop-in
and `hlab-sync` work; password reset, volume automount and hot-added
adapters fail (on rocky-8 also the volume symlink). With
`stdout=subprocess.PIPE, stderr=subprocess.PIPE, universal_newlines=True`
instead of `capture_output=True, text=True` (and `universal_newlines=True`
instead of `text=True`) in `hlab-guest` and `hlab-volume`, and the
interpreter chosen by the vendor script (`/usr/bin/python3`, else
`/usr/libexec/platform-python`) in the shebangs, `ExecStart=` lines and
the udev `PROGRAM=`, every check passes, also after a reboot, with 0 AVC
denials. The changed scripts run with exit 0 under Python 3.14 (Fedora
44) with `-W error::DeprecationWarning`.

Consequence: the hooks in `vendordata.go` use only Python 3.6-compatible
arguments and the interpreter the vendor script finds.

## E33 fedora-43 and fedora-44 on Hyper-V Gen2 with hlab's seed and hooks

- Result: confirmed, no change needed
- Checked on: 2026-11-24, Fedora 43 (6.17.1, cloud-init 25.2), Fedora 44 (6.19.10, cloud-init 25.3, Python 3.14.3), Cloud Base Generic qcow2
- By: experiment (method in E30)
- Status: superseded (phase 29 29-05): with `on-link` gone, fedora-44 still ends `cloud-init status` with exit 2 in two of two e2e runs and fedora-43 in one of two: the local stage runs `hostnamectl set-hostname` for meta-data `local-hostname` before D-Bus is up ("Failed to connect to system scope bus via local transport"), a WARNING in recoverable_errors; the init stage then sets the hostname correctly

Observed: Secure Boot, drivers, serial console, SSH 21 s after poweron;
NoCloud, NetworkManager /32 network, outbound, private network at create
and hot-added, volume automount, password reset, sshd drop-in, `hlab-sync`
and the reboot all pass with SELinux enforcing (one AVC on fedora-43 from
`reboot`, unrelated to hlab). `cloud-init status` exit code 2 as in E31.

Consequence: both work as is once the checksum parser and User-Agent of
E30 are in.

## E34 opensuse-16 (Leap 16.0 Minimal-VM Cloud) on Hyper-V Gen2 with hlab's seed and hooks

- Result: confirmed, no change needed
- Checked on: 2026-11-24, openSUSE Leap 16.0, kernel 6.12.0-160000.41-default, cloud-init 25.1.3
- By: experiment (method in E30)
- Status: valid

Observed: Secure Boot (SUSE key), hv drivers in the initramfs, SSH 61 s
after poweron (the slowest image); cloud-init renders NetworkManager
keyfiles (wicked inactive); all network, volume, password reset, hot-add,
`hlab-sync` and reboot checks pass with SELinux enforcing and 0 AVCs;
there is no `/etc/ssh/sshd_config` (vendor config in `/usr/etc`), but
`00-hlab-root.conf` in `/etc/ssh/sshd_config.d/` is honoured.
`cloud-init status` exit code 2 as in E31.

Consequence: opensuse-16 works with the existing seed and hooks.

## E35 Disk, NIC, DVD and checkpoint operations on a Paused VM

- Result: confirmed, no change needed
- Checked on: 2026-11-24, client Hyper-V, persistent runspace, not elevated
- By: experiment (throwaway Gen2 VM without OS, user-owned VHDX/ISO files)
- Status: valid

Observed: after `Suspend-VM`, `Add-`/`Remove-VMHardDiskDrive`,
`Set-VMHardDiskDrive -MaximumIOPS`, hlab's AttachNIC sequence,
`Remove-VMNetworkAdapter`, DVD eject/insert/change (eject poll 5.3 s),
`Add-VMDvdDrive` and the checkpoint-based snapshot (checkpoint, copy,
`Remove-VMSnapshot`, merge 4.5 s) all succeed in under a second each (waits
aside), none hangs, and the VM stays Paused; `Resume-VM` then runs normally.
`Add-VMNetworkAdapterAcl -RemoteMacAddress` needs the dashed MAC form in
every state.

Consequence: no action has to end a freeze or refuse on a Paused VM other
than the power actions and rebuild; `Snapshot` needs no change; the cloud
start cleanup may resume, reattach and clear limits in any order. Attaching
on hlab's real data folder still needs hlabd (LocalSystem, E28).

## E36 MaximumIOPS belongs to the drive, not to the file

- Result: confirmed, consequence for the design
- Checked on: 2026-11-24, client Hyper-V, not elevated
- By: experiment (method in E35)
- Status: valid

Observed: `Set-VMHardDiskDrive -MaximumIOPS 300` works on an Off VM and reads
back 300 after Start-VM, a hard and a graceful stop, and after the VHDX at
the drive's path is deleted and recreated as a full copy (rebuild) or as a
differencing child (rescue); the VM starts normally on the new file.

Consequence: a limit is never cleared by rebuild, power cycle or crash; only
an explicit `SetDiskIOPS(...,0)` (fault end, cloud start cleanup) clears it;
deleting the server removes it with the VM.

## E37 Cost of reading and clearing disk limits at cloud start

- Result: confirmed, no change needed
- Checked on: 2026-11-24, persistent runspace, warm Hyper-V module
- By: experiment (median of 20 runs)
- Status: valid

Observed: `Get-VMHardDiskDrive -VMName` about 20 ms per VM (16 ms Off);
`Get-VM | Get-VMHardDiskDrive` for two VMs 53 ms; a Set to 0 on a drive
already at 0 about 35 ms; Get then filtered Set with nothing set 20 ms.

Consequence: the cleanup reads all drives of a VM in one call and sets only
those with `MaximumIOPS -gt 0`, about 20 ms per VM with nothing to fix.

## E38 fio installs in debian-13 and ubuntu-24.04 servers through hlab's NAT

- Result: confirmed, with a correction
- Checked on: 2026-11-24, dev cloud, cx23 in fsn1, debian-13 (fio 3.39) and ubuntu-24.04 (fio 3.36)
- By: experiment
- Status: valid

Observed: `apt-get install -y fio` alone fails on both ("Unable to locate
package"); after `cloud-init status --wait` and `apt-get update`,
`apt-get install -y --no-install-recommends fio` works: about 36 s in all on
Debian, 15 s on Ubuntu.

Consequence: the e2e test waits for cloud-init, runs `apt-get update` first
and gives update plus install about 2 minutes.

## E39 Measuring IOPS with fio at a Hyper-V limit

- Result: confirmed
- Checked on: 2026-11-24, same servers as E38, limit set with `Set-VMHardDiskDrive -MaximumIOPS`
- By: experiment
- Status: valid

Observed: command (read-only, raw device):
`fio --name=iops --filename=<dev> --readonly --rw=randread --bs=8k --direct=1 --ioengine=libaio --iodepth=16 --ramp_time=2 --runtime=5 --time_based --output-format=json`;
IOPS is `.jobs[0].read.iops`. Volume device:
`/dev/disk/by-id/scsi-0HC_Volume_<id>`; system disk:
`/dev/$(lsblk -n -o PKNAME "$(findmnt -n -o SOURCE /)")` (sda/sdb order
differs between distributions). Unlimited 130k to 170k IOPS; at 200 with
ramp 197 to 200, without ramp 213 to 239 (first-second burst as in E27);
`--bs=64k` gives 27.5 (8 KiB normalisation). Laying out a file under the
limit is slow.

Consequence: an IOPS check uses `--ramp_time=2`, `--bs=8k`, the raw device
with `--readonly`, accepts the limit within about 10 % and checks
"unlimited" as far above it (more than 5 times).

## E40 nftables input/output hooks for private (VRF) traffic to and from the appliance

- Result: confirmed with a correction: the output hook supports neither `meta sdifname` nor `iifname`
- Checked on: 2026-11-24, Debian 13 cx23 server (`debian-13`, the appliance image), kernel 6.12.117, iproute2 6.15.0, nftables 1.1.3 (CLI only in the throwaway VM)
- By: experiment
- Status: valid

Observed: namespace model of `vrf_linux.go` (router with `p0` in main and
trunk VLAN `t20` enslaved to `vrf20`, table 1020; a private server
10.0.0.2 on VLAN 20; HTTP listener bound to `vrf20` on 169.254.169.254;
kernel default `ip rule`, `tcp/udp_l3mdev_accept` 0). Traffic from the
server to the appliance's own addresses (gateway ping, metadata HTTP) and
the appliance's own `ping -I vrf20` show in input `iifname "vrf20"` with
`meta sdifname "t20"` (`iifname "t20"` never matches); output and
postrouting run twice, first with `oifname "vrf20"`, then `"t20"`. Rules
that work: input `iifname "vrf<vlan>" meta sdifname "t<vlan>" ip saddr <ip> drop`,
output `oifname "t<vlan>" ip daddr <ip> drop`; each alone stops all
three. `meta sdifname` or `iifname` in an output chain fails with
"Operation not supported" and aborts the whole transaction. Private
servers also reach the appliance's public addresses (185.12.64.1,
198.19.0.1) through the local table, so an input cut must match every
packet from the server, not only gateway and metadata addresses. A
`numgen` in output would advance twice per VRF packet.

## E41 Egress tc on p0 and t<vlan> also delays packets the appliance sends itself

- Result: confirmed
- Checked on: same VM and model as E40
- By: experiment
- Status: valid

Observed: `tc qdisc add dev <dev> root handle 1: htb default 1`, classes
1:1 and 1:10 (`htb rate 10gbit quantum 200000`), `netem delay 50ms limit
100000` as child 10: of 1:10, `flower dst_ip <server>` to 1:10. Ping to
gateway, DNS over UDP, HTTP to the API address and metadata rose from
0.1 to 0.5 ms to 50 ms (HTTP 100 ms: SYN-ACK and response each pass) on
`p0` (public) and on `t20` (private, also for the appliance's own
`ping -I vrf20`); deleting the root qdisc restored 0.05 ms. Egress
shaping delays only the direction toward the server: a service round trip
gets the delay once, server-to-server traffic through two shaped egresses
twice. `vrf<vlan>` must keep its default `noqueue`; a qdisc on the VRF
device sends local packets another way.

## E42 netem seed sequence across filter and class changes and `tc qdisc change`

- Result: confirmed for filters and sibling classes; `tc qdisc change` or `replace` with `seed` restarts the sequence, without `seed` it continues
- Checked on: same VM and model as E40
- By: experiment
- Status: valid

Observed: tree of E41 with `netem loss random 10% seed 42 limit 100000`,
`ping -c 100 -i 0.005` runs, lost `icmp_seq` compared. Identical loss
lists to one continuous run of 200 after: adding and deleting a sibling
class with its own netem and flower filters, `tc class change` of 1:1,
deleting and re-adding the flow's own filter. `tc qdisc change` or
`replace` with `seed 42` (also with `delay 1ms` added) restarts at the
first loss of a fresh fault; `change` without `seed` continues the
sequence and `tc qdisc show` still reports `seed 42`; changing to 20 %
with `seed 42` equals a fresh 20 % fault. Consequence: pass `seed` when a
fault's netem parameters change, and skip `tc qdisc change` when nothing
changed. A seed-less `add` gets a random seed. Loss draws come only from
packets entering that netem.

## E43 ethtool in the appliance image, and offloads through SIOCETHTOOL

- Result: confirmed: ethtool 1:6.14.2-1 is preinstalled in `debian-13`; the SIOCETHTOOL ioctl from Go works too
- Checked on: 2026-11-24, fresh `debian-13` server (Debian 13.7, kernel 6.12.117, `hv_netvsc`)
- By: experiment
- Status: valid

Observed: `dpkg-query -W ethtool iproute2 nftables` shows ethtool and
iproute2 installed, nftables not installed. `/usr/sbin/ethtool -K <dev>
gro off gso off tso off lro off` is the simplest way. Alternative with
golang.org/x/sys v0.50.0: `ioctl(fd, unix.SIOCETHTOOL, &ifreq)` on an
AF_INET datagram socket with an own ifreq `{Name [16]byte; Data
unsafe.Pointer}` padded to 40 bytes (not `unix.Ifreq`), commands
`ETHTOOL_GGRO/SGRO`, `GGSO/SGSO`, `GTSO/STSO`, and `GFLAGS/SFLAGS` with
`ETH_FLAG_LRO = 1<<15` (no constant in x/sys). Off and on round-tripped
on eth0; a VLAN subinterface has LRO `[fixed]` off; unknown interface
gives `no such device`. `STSO off` also clears the TSO sub-features.

## E44 Windows SMB client while a storage box IP is dropped, and its recovery

- Result: confirmed: while dropped, `net use` fails after 21 to 84 s and a TCP 445 dial after 21 s; after the drop ends the box is reachable at once, but the first `net use` to the same name can fail for up to about 50 s
- Checked on: 2026-11-24, Windows 11 Pro 10.0.26300 (German UI), dev service `hlab-dev`, hcloud 1.70.2, PowerShell 5.1 unelevated
- By: experiment
- Status: valid

Observed: drop made by `storage-box update-access-settings
--reachable-externally=false|true` (plain nftables `drop` in the box IP's
chain before `ct state established`, no reject; in place when the action
ends, 2 to 3 s). Host: MaxSynRetransmissions 4, SMB SessionTimeout 60,
KeepConn 600. While dropped: TCP dial to `<ip>:445` fails after 21.0 s
(with a 3 s timeout: no answer); a fresh `net use` fails after 42 s (IP)
or 59 s (FQDN, also tries 139) with error 64 or 67; with an old or
half-dead SMB connection to the server still open, `net use` either
succeeds in 0.04 s without traffic or fails after 84 s; a write over an
earlier mapping blocks 82 s, then "network path not found". After the
drop ends: dial connects at once; the first `net use` to the same name
fails 0 to 2 times after 21 s each with error 67 (the WebDAV redirector
tries port 80) and then succeeds; `net use /delete` before does not help;
a failure under the IP does not block the FQDN. An old mapping recovers
only after about 82 s (then "access denied" for about 53 s). After
`net use /delete` the TCP connection stays ESTABLISHED 10 to 20 s.
Consequence for tests: no SMB connection to the box before the fault
(wait with a deadline until `netstat -n -p tcp` shows none to
`<ip>:445`); prove the drop with a short-timeout TCP dial, or a `net use`
failing within 2 min without checking the error code; prove recovery by
retrying a new `net use` for at least 90 s. `Get-SmbConnection` needs
elevation; match `net.exe` by exit code, its messages are localized.

## E45 `cloud-init status` on ubuntu-22.04/24.04/26.04 and debian-12/13 with hlab's seed, vendor-data and `users: []`

- Result: confirmed, no change needed for Ubuntu and Debian
- Checked on: 2026-11-24, dev cloud at 9c1dea1, Hyper-V Gen2, cx23; cloud-init 26.1 (Ubuntu 22.04.5, 24.04.5), 26.2 (Ubuntu 26.04.1), 22.4.2 (Debian 12), 25.1.4 (Debian 13)
- By: experiment
- Status: valid

Method: one server per image via hcloud 1.70.2 with SSH key, private
network at create and an ext4 volume with automount, user_data
`#cloud-config` with `users: []` and a runcmd marker (the default merge
keeps `users` wherever it sits); then `cloud-init status --wait --long`,
`--format json`, `cloud-init schema --system --annotate`, the log grepped
for WARNING/DEPRECAT, `getent passwd` for UID 1000-59999; API reboot and
status again.

Observed:
- Exit 0, status done, `errors: []`, `recoverable_errors: {}` on all five,
  on first boot and after reboot; volume mounted, marker written, no user
  with UID >= 1000.
- Ubuntu and Debian 13 validate network-config v2 with netplan's Python
  API, which accepts `on-link`; cloud-init's own JSON v2 schema still
  rejects `on-link` in 26.1 and 26.2 too (E31's range 24.4-25.3 is too
  narrow), so images without netplan (EL, Fedora, openSUSE) end
  "degraded" (exit 2) for exactly this key.
- Debian 12 (22.4) does not validate network-config v2; its cloud-config
  schema rejects `users: []` ("[] is too short") with a log WARNING only,
  status stays done with exit 0, and no default user is created.
- No deprecated key in the vendor-data on any image.
- Routes rendered by netplan: `default via 172.31.1.1 onlink` and
  `10.0.0.0/16 via 10.0.0.1 onlink`. Not proven: that networkd sets
  onlink by itself if `on-link` is dropped from the seed.

Pitfalls: scripts written on Windows carry CRLF (dash fails on
`2>&1\r`); `cloud-init schema -t network-config` does not exist in 22.4.

## E46 Hostname from vendor-data instead of meta-data `local-hostname` (Q25)

- Result: refuted with `hostname` alone (EL and Fedora get the reverse-DNS name); confirmed with `hostname` and `fqdn` both set to the server name. Also refuted: an empty seed user-data `#cloud-config` keeps `cloud-init status` at 0
- Checked on: 2026-11-24, dev cloud at c566f4b, Hyper-V Gen2, cx23; ubuntu-24.04 (cloud-init 26.1), debian-12 (22.4.2), debian-13 (25.1.4), rocky-8 (23.4-7.el8_10), rocky-9 (24.4-8.el9_8.1), fedora-43 (25.2), fedora-44 (25.3), opensuse-16 (25.1.3)
- By: experiment
- Status: valid

Method: per image a server created without user_data; the seed copied
from `/dev/sr0` to `/var/lib/cloud/seed/nocloud/` with `local-hostname`
removed from meta-data and `hostname` (A) or `hostname` + `fqdn` (B) added
to vendor-data's cloud-config part; `datasource: {NoCloud: {fs_label:
null}}` keeps cloud-init off the DVD (else the DVD's files win);
`/etc/hostname` and `/etc/hosts` restored to the image's content; a probe
unit (`DefaultDependencies=no`, between cloud-init-local and cloud-init)
logs the hostname; `cloud-init clean --logs`, reboot, then status, log and
journal. Fedora ran A and B twice.

Observed:
- Local stage: no hostname set and no `hostnamectl` call on any image; the
  Fedora D-Bus warning is gone.
- Between local and init stage the guest carries the image's own name
  (`ubuntu` on Ubuntu, `localhost` elsewhere, from an empty
  `/etc/hostname`); on NetworkManager images (Fedora, EL, openSUSE)
  NetworkManager sets transient `localhost.localdomain` and then the
  reverse-DNS name `static.<ip>.clients.your-server.de`, as it already did
  with today's seed on Fedora.
- A: `cc_set_hostname` takes the fqdn from the current system name; with
  `prefer_fqdn` in `rhel.py` rocky-8, rocky-9, fedora-43 and fedora-44 end
  with the reverse-DNS name; Ubuntu, Debian and openSUSE end with the
  server name. Status exit 0 everywhere.
- B: final static hostname and `/etc/hostname` are the server name on all
  eight; status exit 0 on all, Fedora twice each. No `/etc/hosts` entry
  (no image sets `manage_etc_hosts`).
- Seed user-data `#cloud-config\n` alone (server without user_data): exit
  2 "empty cloud config" on ubuntu-24.04, debian-13, opensuse-16, fedora;
  rocky-9 crashes in init-local (`TypeError` in
  `_should_wait_via_user_data`, exit 1). `#cloud-config\n{}\n` gives exit 0
  on all tested images.
- rocky-8 always lists `skipping .../scripts/vendor as its not executable`
  in recoverable_errors with exit 0; debian-12 keeps E45's `users: []`
  warning with exit 0.

Pitfalls: with the cidata DVD attached a seed directory alone is not
enough (`fs_label: null`); after `cloud-init clean` `/etc/hostname` hides
the pre-init name; `cloud-init clean` makes new host keys.

## E47 Private network drops after resume from saved state (phase B4)

- Result: confirmed and explained; the cause is in Hyper-V's restore and the guest's `hv_netvsc` driver, no hlab step removes it. Refuted: "up to about 5 minutes" (the drops end 11 to 25 s after the first loss)
- Checked on: 2026-11-24, dev cloud at a9c685a, `stop_behaviour = "save"`, ubuntu-24.04 (kernel 6.8.0-147, systemd 255), cx23, two servers in fsn1 and a third in hel1, one network, no faults active
- By: experiment
- Status: valid

Method: each guest ran `ping -D -O -i 0.01 -W 1 <peer private IP>` (started
before the stop, it resumes with the VM) and logged eth1 carrier, address
and route every 50 ms; full cycle `hlab cloud stop` / `hlab cloud start`,
and guest-only cycle `Save-VM` / `Start-VM` (no elevation) with the cloud
running; `tcpdump 'icmp or arp'` on eth1 of both guests in one run. Loss
counted by `icmp_seq` without reply, not by guest time (the clock steps by
about 3 s after resume).

Observed:
- Full cycle: one or two blocks of about 90 to 540 lost pings in a row,
  sometimes a few percent in the following 10 s, then no loss in 6 minutes.
  The same pattern with only one guest saved and resumed, so the appliance
  boot, agent document push, deny lists, VLANs and start order are not the
  cause; VLAN and ACL settings are unchanged, the appliance answers ARP at once.
- On restore Hyper-V sends each NIC several disconnect/connect events within
  about 100 ms, twice (port connect and vmbus resume; VmSwitch-Operational
  event 220, localized text). `hv_netvsc` handles link changes at most every
  2 s, so eth0 and eth1 lose carrier two or three times for 2 to 3 s each
  over 10 to 20 s; public traffic drops too.
- While the carrier is off the guest drops all outgoing packets (the peer's
  echo requests arrive, no reply leaves); after carrier on the gateway's ARP
  entry is gone (`arp_evict_nocarrier=1`).
- Lost pings in guest-only runs: baseline 371 and 600; networkd
  `ConfigureWithoutCarrier=yes` + `IgnoreCarrierLoss=yes` 603;
  `arp_evict_nocarrier=0` 370; adapters disconnected while saved and
  `Connect-VMNetworkAdapter` after `Start-VM` 323 (one carrier-off window
  only); VLAN and 4 ACL entries survive the reconnect. A gratuitous ARP
  cannot help, flushing appliance tables does not touch the cause.
- Side effect: while the carrier is off networkd removes the static private
  address; the guest hook (`has_ip` in `internal/resources/servers/vendordata.go`)
  then treats the link as hot-added and writes `05-hlab-<mac>.network`, which
  sorts before the seed's `10-netplan-eth1.network`, so the user's netplan
  settings for that link are not applied until the next reboot.
- Waiting condition that is stable: `/sys/class/net/eth{0,1}/carrier_changes`
  unchanged for 8 s (deadline 2 min); 100 good pings can fall between two
  drop windows.

Pitfalls: `ping -O` reports "no answer yet" after 1 s although late replies
arrive; Ubuntu `sh` is dash; `hlab logs` returns only the last 1000 lines.

## E48 cloud-init seed timing and the slot-0 swap on an early network attach (phase B4)

- Result: confirmed: a seed swap inside the window leaves the guest with the image's default hostname and no public IP on all five images; a swap after it does no harm; later stages use the cache. Refuted: that an hlabd restart or a cloud start rewrites stale seeds
- Checked on: 2026-11-24, dev cloud at a9c685a, Hyper-V Gen2, cx23, fsn1, idle host; ubuntu-24.04 (cloud-init 26.1), debian-13 (25.1.4), rocky-10 (24.4-7.el10), fedora-44 (25.3), opensuse-16 (25.1.3)
- By: experiment and code reading
- Status: valid

Method: servers created stopped, then `hcloud server poweron`; a PowerShell
watcher swapped slot 0 like `SetDVD` (`Set-VMDvdDrive -Path $null`, poll
until empty, insert the same ISO) at a given `(Get-VM).Uptime`; firmware
offset = VM uptime minus guest `/proc/uptime`; evidence from
`/var/log/cloud-init.log`, `journalctl -b <n>`; real path: `hcloud server
create` then `attach-to-network` at once, as OpenTofu does.

Observed (VM time from start):

| image | seed unmounted | local stage done |
|---|---|---|
| ubuntu-24.04 | 7.2-7.5 s | 7.6-8.1 s |
| debian-13 | 9.7-9.9 s | 10.4-10.7 s |
| rocky-10 | 16.4-16.7 s | 16.5-16.9 s |
| fedora-44 | 12.2-12.5 s | 12.3-12.6 s |
| opensuse-16 | 36.4-36.9 s (first boot only; later boots about 6.5 s guest time) | 36.6-37.1 s |

- The window opens at about VM start + 4 s: ds-identify (systemd generator)
  looks for `cidata` right after switch-root; an empty drive then disables
  cloud-init for that boot.
- `Set-VMDvdDrive -Path $null` takes 5.1 to 5.4 s until the drive is empty,
  insert 0.2 s: every `rewriteSeed` on a running VM empties the drive for
  at least about 5.3 s.
- Swap inside the window: 5 of 5 failed ("No local datasource found", DHCP
  fallback, wait-online timeout 60-120 s, `DataSourceNone`, default
  hostname, no public IP, unreachable). Real path: attach finished at VM
  uptime 11-14 s; ubuntu 2/2 and debian 1/1 failed, rocky-10 1/1 passed.
  `hcloud server reset` repairs a failed server.
- Swap after the window: 5 of 5 fine. Network, config and final stages log
  `restored from cache` and never mount `/dev/sr0`.
- Every later boot (power-on, reboot, reset) reads the seed again in the
  local stage, so the window returns at every boot. A later boot with an
  empty drive keeps hostname and IPs from the earlier boot (ubuntu-24.04).
- Code: `servers.reconcile` builds the seed only when the file is missing and
  runs at create and rebuild only; cloud start (`recoverModules`, `restore`)
  rewrites seeds only in `primaryips.Recover` for rebuilt primary IPs. A stale
  seed stays until the server's next `SyncAdapters`; if hlabd ends between
  eject and insert in `rewriteSeed`, slot 0 stays empty and nothing puts it back.
- Measured worst case 37 s on an idle host; a 90 s hold covers it. A reboot
  inside the guest does not reset Hyper-V uptime and stays invisible to hlab.

Pitfalls: Get-VM Uptime includes firmware (add 2 to 4.3 s to guest `Up`);
PowerShell starts in 1 to 5 s; scripts need LF endings; a failed guest's
`cloud-init.log` may be gone after reset (use the persistent journal).

## Linux host (milestone 2): machine and shared setup for E49 to E59

Machine: CachyOS, kernel 7.3.8-1-cachyos, KDE Plasma 6.8 on Wayland, QEMU
11.1.4 (`qemu-system-x86_64`), edk2-ovmf under `/usr/share/edk2/x64/`,
systemd-resolved behind NetworkManager, ufw active, `br_netfilter` not
loaded, btrfs under `/home`, 32 threads, 62 GiB RAM, `/dev/kvm` usable by
the user, nested KVM on. Without root unless stated; nothing was installed
and the host's network, firewall, resolver and services were not changed.
Guests: Debian 13 `generic`, Ubuntu 24.04 and the Arch cloud image, each as
a qcow2 overlay, checksums verified.

Shared setup of the experiments:

- **qcow2 without `qemu-img`**: a throwaway `qemu-system-x86_64 -machine none -nodefaults -display none
  -qmp unix:<sock>,server=on,wait=off`, then over QMP `blockdev-create {job-id, options:{driver:"file",
  filename, size:0}}`, wait for the job `concluded`, `job-dismiss`, `blockdev-add {driver:"file",
  node-name:"f", filename}`, `blockdev-create {options:{driver:"qcow2", file:"f", size,
  backing-file, backing-fmt}}`, wait, `job-dismiss`, `blockdev-del f`. Works for overlays on a qcow2 base.
- **cidata ISO without genisoimage/xorriso**: `bsdtar -cf seed.iso --format iso9660 --options
  volume-id=cidata,rockridge,joliet -C <dir> user-data meta-data [network-config]` (bsdtar comes with
  libarchive, a pacman dependency).
- **VM command line** (all experiments): `-machine pc-q35-11.1,accel=kvm,smm=off -cpu host -nodefaults
  -display none -S`, pflash through `-blockdev` (code read-only raw node, per-VM copy of
  `OVMF_VARS.4m.fd`) and `-machine pflash0=code,pflash1=vars`, QMP on `-chardev socket,...,server=on,wait=off
  -mon chardev=qmp,mode=control`, `-device virtio-scsi-pci,id=scsi0`, four `pcie-root-port`s
  (`id=rpN,chassis=N+1,slot=N+1,bus=pcie.0`), disks `-blockdev driver=file,...,discard=unmap -blockdev
  driver=qcow2,...,discard=unmap -device scsi-hd,bus=scsi0.0,scsi-id=0,lun=N`, cidata `scsi-cd` at LUN 100,
  NICs `virtio-net-pci` on `rpN`, serial to a file, `cont` over QMP.
- Pitfall: QEMU 11.1.4 prints `'-mon' is deprecated, use '-object' with 'monitor-hmp' or 'monitor-qmp'`.
  Working replacement (checked): `-chardev socket,id=qmp,path=<sock>,server=on,wait=off -object
  monitor-qmp,id=mon0,chardev=qmp`. `-qmp unix:...` printed no warning.

## E49 Appliance uplink through QEMU user-mode networking, ufw active

- Result: confirmed
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: valid

Setup: appliance = Debian 13 with NIC 1 `-netdev user,id=up,hostfwd=tcp:127.0.0.1:22201-:22`
(DHCP 10.0.2.15, gateway 10.0.2.2, DNS 10.0.2.3) and NIC 2 on an L2 link to the guest
(`-netdev stream,id=lan,server=on,addr.type=unix,addr.path=lan.sock`; the guest uses `server=off` on the
same path; this stands in for the bridge, which is irrelevant for the uplink). Appliance: `198.19.0.1/30`
and `172.31.1.1/32` on `lan`, `ip route add 198.19.0.4/32 dev lan`, `net.ipv4.ip_forward=1`, nftables
`table ip nat { chain post { type nat hook postrouting priority 100; oifname "up" masquerade } }`.
Guest = Ubuntu 24.04, `198.19.0.4/32`, default via `172.31.1.1` on-link, DNS 10.0.2.3. Host listeners:
`python3 -m http.server 18780 --bind 127.0.0.1` and a TCP sink on `127.0.0.1:18781`. All QEMU processes ran
as the normal user in the host network namespace; nothing on the host was changed.

Results (ufw active):

| check | result |
|---|---|
| appliance `curl http://10.0.2.2:18780/hello.txt` | reaches the host's `127.0.0.1:18780` listener |
| guest TCP to the internet (`curl https://deb.debian.org/debian/`) | 200 |
| guest DNS via 10.0.2.3 (`getent hosts deb.debian.org`) | answered |
| guest UDP DNS directly to 1.1.1.1 (raw UDP query) | answered |
| guest ICMP `ping 1.1.1.1` | 3/3, 5.9 ms |
| appliance ICMP `ping 1.1.1.1` | 3/3, 5.5 ms |
| guest download 1 GiB from host `10.0.2.2:18780` (through appliance NAT) | 65-67 MB/s |
| appliance download 1 GiB from host `10.0.2.2:18780` | 248-261 MB/s |
| guest upload 1 GiB to host `10.0.2.2:18781` | 22.4-22.6 s = about 48 MB/s |
| guest internet download (600 MB Ubuntu image) | 44.5 MB/s, the same as the host itself (43.9 MB/s, line limit) |

Pitfalls an implementer has to know:

- **The appliance must masquerade** guest traffic out of the user-mode NIC (slirp only knows its own
  10.0.2.0/24); the guests' public addresses never leave the appliance.
- **Guests reach the host's loopback through the appliance.** The guest's
  `curl http://10.0.2.2:18780/hello.txt` returned the host file: every service on the host's
  `127.0.0.1` (hlabd's API on 8780/8781 included, and any other local service of the user) is reachable
  from every guest unless the appliance drops forwarded traffic to `10.0.2.0/24` (for example
  `ip daddr 10.0.2.0/24 drop` in its forward chain, before the masquerade) and only its own agent proxy
  uses 10.0.2.2. The agent's firewall/forward rules must contain this; a test should prove it.
- `10.0.2.2` maps to `127.0.0.1` only. A host resolver on `127.0.0.53` (systemd-resolved stub) or
  `127.0.0.54` is **not** reachable as `10.0.2.2:53`; mapping "a loopback upstream to 10.0.2.2" (ARCHITECTURE
  hostnet/linux, `DNSServers`) works only for a resolver on `127.0.0.1`. The simplest upstream for the
  agent is slirp's own DNS proxy `10.0.2.3`, which uses the host's resolver (it answered here, where
  `/etc/resolv.conf` is the resolved stub).
- ICMP through slirp uses unprivileged ICMP sockets when QEMU is not root; it worked because
  `net.ipv4.ping_group_range` is `0 2147483647` here. hlabd runs QEMU as root, so it does not depend on it.
- An appliance NIC without configuration makes `systemd-networkd-wait-online` wait 120 s at first boot
  (first run: ready after 175 s). With `optional: true` on that NIC in network-config the appliance was
  ready in 55 s (first boot of the generic image, cloud-init included).
- Throughput of the guest path (65 MB/s down, 48 MB/s up) was measured over the `stream` L2 link plus NAT;
  the appliance alone reaches 250 MB/s through slirp. Internet speed was the line's.

## E50 Bridge port isolation, VLAN filtering and the nftables bridge table

- Result: confirmed; `br_netfilter` loaded together with ufw not checked
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: valid

Setup, run as `unshare -Urnm --propagation private bash <script>` (user + network +
mount namespace; `mount -t tmpfs none /run; mkdir /run/netns` so `ip netns add` works). Guests and
appliance are network namespaces with veth ports (the bridge treats veth and TAP ports alike; a TAP was
also created and configured: `ip tuntap add dev tap-g9 mode tap vnet_hdr`, enslaved, `isolated on`, ok).

```
ip link add br0 type bridge vlan_filtering 1 vlan_default_pvid 1
ip link add hlab-host type veth peer name hp; ip link set hp master br0; ip link set hp up type bridge_slave isolated on
ip addr add 198.19.0.2/30 dev hlab-host; ip route add 198.19.0.0/16 via 198.19.0.1 proto 98
# appliance public port ap0: not isolated, pvid 1; trunk ap1: not isolated
bridge vlan del dev ap1 vid 1; bridge vlan add dev ap1 vid 2-4092
# public guest ports gp1/gp2: isolated on (pvid 1)
# private guest ports pp1/pp2 (VLAN 10), pp3 (VLAN 20): isolated on
bridge vlan del dev pp1 vid 1; bridge vlan add dev pp1 vid 10 pvid untagged
# appliance: a1.10 = 10.10.0.1/24, a1.20 = 10.20.0.1/24 (VLAN subinterfaces on the trunk)
```

All 19 checks passed:

- host to appliance `198.19.0.1`, host to guest via the appliance route, guest to gateway `172.31.1.1`,
  guest to guest routed through the appliance, private guests to the appliance in VLAN 10 and 20: reachable.
- With the appliance's forwarding off and **static routes plus permanent ARP entries** in the guests:
  g1 to g2 directly, g1 to the host `198.19.0.2`, host to g1 directly, p1 to p2 **in the same VLAN 10**,
  p1 to p3 (other VLAN), and p1 sending **VLAN-20-tagged frames from its access port** (VLAN hopping):
  all blocked.
- nftables bridge family works in the namespace (no `br_netfilter`, no ufw involvement):

  ```
  table bridge hlab { chain pre {
    type filter hook prerouting priority filter; policy accept;
    iifname "gp1" ether saddr != <gp1 mac> counter drop
    iifname { "gp1", ... } udp sport 67 counter drop
    iifname { "gp1", ... } icmpv6 type nd-router-advert counter drop } }
  ```
  g1 with its own MAC reaches the appliance; with a changed MAC it is blocked (counter 4 packets);
  after a spoof of the appliance's MAC the bridge FDB still has the appliance's MAC on the appliance
  port and the host still reaches the appliance.

Pitfalls:

- Use the **prerouting** hook of the bridge family, not forward: prerouting runs before the bridge
  learns the source address, so a spoofed frame cannot move an FDB entry (the test without the rule did
  not show a poisoned FDB either, because the appliance answers and is relearnt at once; the prerouting
  choice rests on the hook order, not on a failure observed here).
- `bridge vlan show` prints one line per VID for a range; use `bridge -c vlan show`.
- In a user namespace `/sys/class/net/<if>` shows the host's devices (sysfs is not remounted); read MACs
  with `ip -o link show` there. Not relevant to hlabd (runs as root in the host namespace).
- `ip route add default via <gw> onlink` needs `dev <if>`.
- `br_netfilter` is not loaded on this machine, so whether bridged frames would reach ufw's FORWARD chain
  when it is loaded (Docker) was not testable without root (loading a module). Not checked.

## E51 Volume identity `scsi-0HC_Volume_<id>`, hot-plug and cidata on `scsi-cd`

- Result: confirmed
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: valid

, Ubuntu 24.04 and Debian 13, each a qcow2 overlay at `scsi-id=0,lun=0` with
`device_id=hlab-sys-1`, the cidata ISO as `scsi-cd` at LUN 100. Hot-add over QMP:

```
blockdev-add {driver:"qcow2", node-name:"vol-101234567", discard:"unmap",
              file:{driver:"file", filename:".../vol.qcow2", discard:"unmap"}}
device_add {driver:"scsi-hd", id:"dev-vol-101234567", drive:"vol-101234567", bus:"scsi0.0",
            scsi-id:0, lun:1, vendor:"HC", product:"Volume", device_id:"101234567"}
```

| | Ubuntu 24.04 | Debian 13 |
|---|---|---|
| cloud-init finds the seed (`ds-identify`: `ISO9660_DEVS=/dev/sr0=cidata`), runcmd ran | yes, 22 s after start | yes |
| system disk | `sda` (HCTL 0:0:0:0), cidata `sr0` (0:0:0:100) | same |
| `/dev/disk/by-id/scsi-0HC_Volume_101234567` after hot-add, no rescan | -> `/dev/sdb` within 0.2 s | same |
| `vpd_pg83` | `00 83 00 0d 02 00 00 09 31 30 31 32 33 34 35 36 37` (one ASCII vendor-specific designator) | same |
| udev | `ID_VENDOR=HC ID_MODEL=Volume ID_SERIAL=0HC_Volume_101234567 ID_SERIAL_SHORT=101234567` | same |
| `device_del` -> `DEVICE_DELETED` | 0.0 s (idle disk), then `blockdev-del`; link and `sdb` gone | same |
| system disk by-id | `scsi-0QEMU_QEMU_HARDDISK_hlab-sys-1` | same |

So the Hetzner name appears without a guest rule; the shared volume hook must match this identity
(ASCII designator, vendor `HC`, model `Volume`) next to the Hyper-V one.

## E52 Rescue disk boot order and the name of the server disk

- Result: refuted for a SCSI LUN above 7; confirmed for virtio-blk
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: superseded (OVMF; under SeaBIOS the rescue disk boots by its boot index and SCSI LUNs above 7 boot too, see E80, E82)

Ubuntu system disk at LUN 0 (`bootindex=2`), Debian 13 rescue
overlay with `bootindex=1` at various addresses. Firmware boot entry read from the serial log
(`BdsDxe: starting ...`), names from `lsblk -o NAME,HCTL` in the booted system.

| rescue disk at | OVMF boots | booted system | names |
|---|---|---|---|
| scsi-id 0, **LUN 63** | Scsi(0x0,0x0) = system disk | Ubuntu (wrong) | - |
| scsi-id 0, **LUN 8** | Scsi(0x0,0x0) = system disk | Ubuntu (wrong) | - |
| scsi-id 0, LUN 7 (run 1) | Scsi(0x0,0x7) | Debian | **sda = LUN 7**, sdb = LUN 0 |
| scsi-id 0, LUN 7 (run 2) | Scsi(0x0,0x7) | Debian | sda = LUN 0, sdb = LUN 7 |
| scsi-id 0, LUN 7, defined before the system disk | Scsi(0x0,0x7) | Debian | sda = LUN 0 |
| **scsi-id 1**, LUN 0 | Scsi(0x1,0x0) | Debian | **sda = 1:0**, sdb = 0:0 |
| **virtio-blk-pci** hot-added on a spare root port, `bootindex=0`, then `system_reset` | PciRoot/Pci(0x11,0x0)/Pci(0,0) | Debian, root `/dev/vda1` | **sda = LUN 0** (only SCSI disk), rescue `vda` |

Findings:

- OVMF's virtio-scsi driver only scans LUNs 0-7 (LUN 8 and 63 are invisible to the firmware), so a
  rescue disk at LUN 63 is never booted; the firmware silently falls back to the system disk.
- With two SCSI disks the Debian 13 kernel names them in probe order, which varied between identical
  runs (sda was LUN 7 once and LUN 0 once). "The server disk stays `/dev/sda`" (SRV-11) cannot be
  guaranteed with a second SCSI disk.
- **What works:** the rescue disk as a **virtio-blk** device (`/dev/vda`), so the server disk is the only
  SCSI disk and stays `sda`. Hot-add to a running VM worked: `blockdev-add` the overlay, `device_add
  {driver:"virtio-blk-pci", id:"dev-r", drive:"r", bus:"rp1", bootindex:0}`, `system_reset` -> OVMF
  booted the rescue disk (the boot order is re-read at reset). Leaving rescue: `device_del` (event
  `DEVICE_DELETED` arrived; the running Debian logged `EXT4-fs (vda1): shut down requested`),
  `blockdev-del`, `system_reset` -> OVMF booted Ubuntu from the system disk again.
- Artifact, not a platform issue: the Ubuntu system was hard-reset 1 s after its first boot finished; its
  SSH host keys were not yet on disk and `ssh.service` failed after rescue. A real server is older.
- Proposal: ARCHITECTURE "Guest integration / Rescue" and platform/qemu: rescue disk = `virtio-blk-pci`
  on a reserved root port with `bootindex=0` (cold on the command line when the VM starts, hot-add plus
  `system_reset` when running); keep the SCSI LUNs for volumes and cidata. The Debian rescue image has
  `virtio_blk` and finds its root by UUID after `rescue-prepare`.

## E53 Console over QEMU's VNC Unix socket with a password

- Result: confirmed
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: valid

(own RFB 3.8 client; DES for VNC auth through `openssl enc -des-ecb -K <bit-reversed
key> -nopad -provider legacy -provider default`). VM with `-device VGA,bus=pcie.0,addr=0x2 -vnc
unix:<vm>/vnc.sock,password=on`.

| step | result |
|---|---|
| connect before any `set_password` | server `RFB 003.008`, security types `[2]` (VNC auth), auth result 1 "Authentication failed" |
| `set_password {protocol:"vnc", password:"s3cr3tpw", connected:"keep"}`, right password | ok, ServerInit 1280x800, name `QEMU (ubuntu)`; first FramebufferUpdate at once; first rectangle is the QEMU Extended Key Event pseudo-encoding (-258), so QEMU supports it |
| wrong password | auth result 1 |
| `s3cr3tpwXYZ` (9+ chars) | accepted: only 8 characters count |
| `expire_password {protocol:"vnc", time:"now"}` then right password | refused |

Pitfalls: password entropy is 8 characters; the socket is created with the process umask (0755 here),
so access control is the VM folder's mode plus the socket owner; `expire_password` gives a way to close
the password after the relay connected (`connected:"keep"` leaves existing clients).

## E54 Saved state as migration to a file (multifd + mapped-ram) and its failure modes

- Result: confirmed; a truncated state file crashes QEMU
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: valid (rechecked under SeaBIOS with a hot-added NIC and disk in E83)

Ubuntu 24.04, UEFI pflash, KVM `-cpu host`, 2 vCPU; while running a
NIC (`netdev_add {type:"user", id:"n1"}` + `device_add virtio-net-pci ... bus:"rp1"`) and a disk
(`blockdev-add` + `device_add scsi-hd ... lun:1, vendor HC`) were hot-added; 60 % of RAM filled with random
data in `/dev/shm` and its md5 recorded; a tick file written every second. Data folder on btrfs.

Save (both ends set the same capabilities):

```
migrate-set-capabilities {capabilities:[{capability:"multifd",state:true},{capability:"mapped-ram",state:true}]}
migrate-set-parameters {multifd-channels:4}          # optional: direct-io:true
stop
migrate {uri:"file:<vm>/state"}
poll query-migrate until status completed|failed (deadline)
quit
```

Resume: same command line plus the hot-added NIC and disk as cold devices with the same ids and
`bus`, plus `-incoming defer`; then the same two capability commands, `migrate-incoming
{uri:"file:<vm>/state", exit-on-error:false}`, poll `query-migrate` until `completed`
(`query-status` = `paused`), `cont`.

| guest RAM | data in RAM | `migrate` until completed | state file apparent / allocated | load (`migrate-incoming` to completed) | `cont` to SSH answering | after resume |
|---|---|---|---|---|---|---|
| 2 GiB | 1.2 GiB random | 12.3 s | 2060 / 1818 MiB | 0.31 s | 0.27 s | md5 of RAM data OK, hot-added disk and NIC present |
| 4 GiB | 2.4 GiB random | 21.2 s | 4108 / 3119 MiB | 0.42 s | 0.33 s | same |
| 4 GiB, `direct-io:true` | 2.4 GiB random | 21.0 s | 4108 / 3104 MiB | 3.69 s | 0.22 s | same |

Save runs at about 150 MB/s on this btrfs SSD with 4 channels; the file is sparse (zero pages are not
written), its apparent size is the RAM size. Loads without `direct-io` came from the page cache (file
just written); `direct-io` (works on btrfs) shows the real read cost, about 0.9 GB/s. Guest uptime
continued from the save point (36 s before, 42 s after), so the guest clock lags by the time the VM was
saved until time sync corrects it. At about 150 MB/s, `TimeoutStopSec=180` covers roughly 25 GiB of
non-zero guest RAM saved one VM after another; `EXTEND_TIMEOUT_USEC` lifts that limit. Parallel saves
of several VMs were not measured.

Failure modes (each with `exit-on-error:false` unless noted), what hlabd sees:

| case | QMP result | process |
|---|---|---|
| device set differs (hot-added NIC/disk missing on the command line) | `status:"failed"`, `error-desc:"load of migration failed: Invalid argument: error while loading state for instance 0x0 of device 'ram': ..."`; the log says `Unknown ramblock "0000:00:11.0:00.0/virtio-net-pci.rom"` | stays, `query-status` = `inmigrate` |
| file of random bytes | `failed`, `Not a migration stream, magic: bf078a3e != 5145564d` | stays |
| file missing | `migrate-incoming` returns an error at once: `GenericError Could not open '...': No such file or directory` | stays |
| machine type `pc-q35-11.0` instead of 11.1 | `failed`, `Machine type received is 'pc-q35-11.1' and local is 'pc-q35-11.0'` | stays |
| TCG `-cpu max` instead of KVM `-cpu host` | `failed`, `Unknown section or instance 'kvmclock' 0. Make sure that your current VM setup matches ...` | stays |
| **file truncated to 64 MiB** (as after a full disk or a crash during save) | QMP connection reset, no reply | **QEMU dies with SIGSEGV (exit -11)**, also with `exit-on-error` default |
| good file loaded a second time | `completed` | the file is not consumed; single use is up to hlabd |

So the "discard and boot from disk" fallback must treat **(a)** `query-migrate` status `failed`,
**(b)** an error reply to `migrate-incoming`, **(c)** the QEMU process exiting or the QMP socket closing
during the load, and **(d)** no `completed` within a deadline, all as "load failed": kill the process,
delete the state file, start fresh without `-incoming`. `MIGRATION` events only arrive with the `events`
capability; polling `query-migrate` needs nothing. The crash with a truncated file is a QEMU bug worth
reporting upstream; hlabd can avoid most of it by writing the state to `state.tmp` and renaming it only
after `completed`, and by checking the file size against the recorded size before loading.

## E55 UEFI firmware, Secure Boot and TCG without KVM

- Result: confirmed for boot under KVM and TCG; Secure Boot is not active with Arch's firmware files
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: superseded (Linux VMs boot with legacy BIOS since 2026-12-16, see E77)

Firmware from `/usr/share/qemu/firmware/60-edk2-ovmf-x86_64-4m.json`
(`OVMF_CODE.4m.fd` + `OVMF_VARS.4m.fd`) and `50-edk2-ovmf-x86_64-secure-4m.json`
(`OVMF_CODE.secboot.4m.fd`, features `requires-smm`, `secure-boot`; needs `-machine ...,smm=on` and
`-global driver=cfi.pflash01,property=secure,value=on`).

| run | boot to cloud-init runcmd | `systemd-analyze` | Secure Boot in guest |
|---|---|---|---|
| KVM, secboot code, Ubuntu 24.04 | 24.6 s | 4.8 s kernel + 12.4 s user | **off** (`SecureBoot` efivar = 0) |
| KVM, secboot code, Debian 13 | 22.1 s | 4.7 + 8.9 s | **off** |
| KVM, plain code (E51) | 22 s | | |
| TCG `-cpu max`, Ubuntu 24.04 | 149.8 s | 17.2 + 124.6 s | (no efivar) |
| TCG `-cpu max`, Debian 13 | 83.2 s | 15.9 + 53.6 s | |

(The four ran in parallel, 2 vCPU each, while another 4 GiB VM was being saved.)

Gap: the Secure Boot firmware boots both images, but **Secure Boot is not active**, because Arch's
`edk2-ovmf` ships only `OVMF_VARS.4m.fd` without enrolled keys (no Microsoft/distribution keys, no
`OVMF_VARS.secboot` template). On Hyper-V the VMs run with Secure Boot (Microsoft UEFI CA). Proposal:
on Linux use the non-secure descriptor (simpler, no SMM) and state in SPEC that guests on the Linux host
run without Secure Boot; enforcing it would need a VARS template with enrolled keys, generated at build
or install time (for example with `virt-fw-vars` from `python-virt-firmware`, not in Arch's main repos),
which is a decision for the user.

## E56 systemd-resolved sends only hlab's names to hlab's DNS on hlab's link

- Result: confirmed; the link settings survive a restart of systemd-resolved
- Checked on: 2026-12-15, systemd-resolved on CachyOS (kernel 7.3.8) behind NetworkManager
- By: check run by the user (elevated rights)
- Status: valid

How it was checked: a network namespace with `198.19.0.1/30` stood in for the
appliance and ran a DNS responder that answers every A query with
`198.19.0.99`; the host end of the veth pair (`hlabt-host`, `198.19.0.2/30`)
stood in for `hlab-host`. As root over D-Bus, the calls hlabd makes:

```
busctl call org.freedesktop.resolve1 /org/freedesktop/resolve1 org.freedesktop.resolve1.Manager \
  SetLinkDNS 'ia(iay)' <ifindex> 1 2 4 198 19 0 1
... SetLinkDomains 'ia(sb)' <ifindex> 2 hetzner.internal true 19.198.in-addr.arpa true
... SetLinkDefaultRoute 'ib' <ifindex> false
resolvectl query api.hetzner.internal; resolvectl query example.com
getent hosts api.hetzner.internal
systemctl restart systemd-resolved; resolvectl status <link>
resolvectl revert <link>
```

Observed: the same `SetLinkDNS` as the normal user is refused (interactive
authentication required). As root all three calls succeed; `resolvectl
status` shows `DNS Domain: ~hetzner.internal ~19.198.in-addr.arpa`, `Default
Route: no`. `api.hetzner.internal` resolves to `198.19.0.99` over the test
link, through `resolvectl`, through nss (`getent`) and for the normal user
through the stub `127.0.0.53`; `example.com` resolves to its real addresses
over the machine's uplink, and the responder's log holds no query for it. A
reverse query for `198.19.0.4` reaches the responder
(`4.0.19.198.in-addr.arpa`). NetworkManager lists the link as `unmanaged` and
does not touch it. After `systemctl restart systemd-resolved` the link still
has its DNS server and both domains.

Consequence: LDNS-01 works as designed with routing-only domains on
`hlab-host`. The settings survived a restart here, so re-applying them when
`org.freedesktop.resolve1` changes its owner is a safeguard, not a need on
this systemd version; keep it, since it is cheap and older versions drop the
settings. `resolvectl revert` removes everything, and so does deleting the
link.

## E57 polkit rule for the group, clean stop of a notify service, CA trust anchor

- Result: confirmed
- Checked on: 2026-12-15, systemd and polkit on CachyOS (kernel 7.3.8)
- By: check run by the user (elevated rights)
- Status: valid

How it was checked: group `hlabtest`; `hlabtest.service` (`Type=notify`,
`KillMode=mixed`, `TimeoutStopSec=10`) running a stand-in that sends
`READY=1`, on SIGTERM `STOPPING=1` and then `EXTEND_TIMEOUT_USEC=10000000`
every 3 s during a 25 s "save", with a child process that logs every signal
it gets; a second unit `hlabtest2.service`; and this rule:

```
// /etc/polkit-1/rules.d/49-hlabtest.rules
polkit.addRule(function(action, subject) {
    if (action.id == "org.freedesktop.systemd1.manage-units" &&
        action.lookup("unit") == "hlabtest.service" &&
        (action.lookup("verb") == "start" || action.lookup("verb") == "stop" ||
         action.lookup("verb") == "restart") &&
        subject.isInGroup("hlabtest")) {
        return polkit.Result.YES;
    }
});
```

Then as the normal user `systemctl --no-ask-password start|stop|kill ...` and
`busctl call org.freedesktop.systemd1 ... StartUnit ss hlabtest.service
replace`. Trust anchor: a throwaway CA installed to
`/etc/ca-certificates/trust-source/anchors/<name>.crt`, `update-ca-trust`,
`curl https://localhost:18443/` against `openssl s_server` with a leaf of
that CA, then the file removed and `update-ca-trust` again.

Observed:

- Not in the group: start denied. Added to the group with `gpasswd -a`,
  **without logging in again**: start allowed (polkit looks the group up
  itself). Another unit and the verb `kill` on the same unit: denied.
  `StartUnit` over D-Bus (what the tray and the CLI do): allowed. Removed
  from the group: denied again.
- Stop by the group member: allowed and took 32 s with `TimeoutStopSec=10`,
  so `EXTEND_TIMEOUT_USEC` extends the stop. With `KillMode=mixed` the child
  got no signal from systemd while the main process "saved": its first
  SIGTERM came from the main process after "save done". The unit ended with
  `exit-code` only because the stand-in's child ignored SIGTERM and the
  stand-in gave up after 5 s; systemd then killed the child with SIGKILL.
- CA: `curl` fails with exit 60 before, returns 200 after `update-ca-trust`
  for the normal user, and fails again after removal; `trust list` shows the
  anchor only in between.

Consequence: the rule text, the unit settings and the trust-store path in
ARCHITECTURE stand. A new member of `hlab` can start and stop the cloud at
once; logging in again is needed only for the socket `/run/hlab/hlab.sock`
(mode 0660), which the session's group list decides. hlabd must end every
QEMU process itself and wait for it before it exits: whatever is left in the
unit's control group when the main process exits is killed with SIGKILL.
A rule file takes effect without restarting polkit.

## E58 Package test VM: Arch cloud image, nested KVM, `pacman -U`, install scriptlets

- Result: confirmed
- Checked on: 2026-12-14, QEMU 11.1.4 on CachyOS (kernel 7.3.8)
- By: experiment
- Status: valid

Arch cloud image as overlay, UEFI (plain OVMF), KVM `-cpu host`, 4 vCPU, 4 GiB, cidata
seed with user `t` (sudo NOPASSWD), SSH through `hostfwd`. Two test packages built on the host with
`makepkg -f --nodeps` (no root): files `/usr/lib/sysusers.d/<name>.conf` (`g <group> -`),
`/usr/lib/tmpfiles.d/<name>.conf` (`d /var/lib/<name> 0750 root <group> -`), a unit without `[Install]`,
and an `.install` with `post_install`, `pre_remove`, `post_remove` (one package's `pre_remove` returns 1).

- Boots (to cloud-init runcmd 105 s on first boot), guest kernel 7.3.6-arch1-2, pacman 7.1.0, systemd
  262.2; `/dev/kvm` present in the guest (nested KVM works).
- `scp` + `sudo pacman -U --noconfirm` works; the sysusers hook created the groups, the tmpfiles hook the
  folders (`750 root:<group>`); the unit is `static` and inactive (not enabled).
- **`post_install` runs before the hooks**: its output appeared before "Creating system user accounts";
  so `post_install` must not use the group (no chgrp there); tmpfiles and sysusers do it.
- `pacman -R`: `pre_remove` and `post_remove` ran; the group and `/var/lib/<name>` stay.
- **A failing `pre_remove` does not stop the removal**: "error: command failed to execute correctly",
  then `post_remove` ran and the package was gone. `hlabd uninstall-cleanup` failing leaves the cloud's
  leftovers behind; if removal must wait for a clean cleanup, an alpm `PreTransaction` hook with
  `AbortOnFail` is needed instead.

## E59 Tray with Wails v3.1.0 on GTK4/WebKitGTK 6.0 under Plasma 6 Wayland; Playwright's Chromium on Arch

- Result: confirmed; a real pointer click on the tray icon cannot be automated under Wayland and is not verified; `cmd/hlab-tray` does not build for Linux yet (only `main` is missing)
- Checked on: 2026-12-15, Wails v3.1.0, Go 1.27.5, WebKitGTK 2.54.4, Playwright 1.66.0
- By: experiment
- Status: valid

Run 2026-12-15, same machine, in the user's running Plasma 6.8 Wayland session (`WAYLAND_DISPLAY=wayland-1`,
`DISPLAY=:0`). Tools now installed: go 1.27.5, nodejs 26.15.0, npm 12.2.3, gtk4 4.24.2, webkitgtk-6.0
2.54.4, libx11 1.8.14, libsoup3 3.8.1.

Test program (own go.mod, `github.com/wailsapp/wails/v3 v3.1.0`): `application.New` with
`Assets: application.AssetOptions{Handler: mux}`, `app.SystemTray.New()`, `SetIcon(icons.SystrayLight)` (PNG),
`SetLabel("e59")`, a menu "Show window"/"Quit", `OnClick` printing `TRAY CLICK`, one window (`URL: "/"`) whose
page `fetch`es `/report?origin=<location.origin>` so the Go handler logs what the webview ran.

- **Build: plain `go build`, no build tags, cgo on** (38 s cold). In v3.1.0 GTK4/WebKitGTK 6.0 is the
  default on Linux (`linux_cgo.go`: `//go:build linux && cgo && !gtk3 && !android && !server && !purego`,
  `#cgo linux pkg-config: gtk4 webkitgtk-6.0`); tag `gtk3` switches to GTK3/webkit2gtk-4.1, `purego` to
  the cgo-free loader, `production` drops devtools. Pitfall: six harmless `-Wdeprecated-declarations`
  warnings from `gdk_x11_*` in `linux_cgo.c` on every cold build.
- **Packages**: build needs `gtk4`, `webkitgtk-6.0`, `libx11` (an extra `#cgo pkg-config: x11` for the
  X11 always-on-top path, linked even on Wayland), plus `go`, `gcc`, `pkgconf`; run time needs `gtk4`,
  `webkitgtk-6.0`, `libx11` (direct `NEEDED`; `libsoup3` and the rest come with webkitgtk-6.0). Nothing
  was missing on this machine.
- Log line: `Platform Info: ID=cachyos ... GTK=4.24.2 WebKitGTK=2.54.4`; stderr shows
  `Overriding existing handler for signal 10. Set JSC_SIGNAL_FOR_GC ...` (harmless, from JSC).
- **Native Wayland, not XWayland**: with `WAYLAND_DEBUG=client` the trace shows
  `xdg_toplevel#58.set_title("E59 window")` and `configure` events. Wails sets `GDK_BACKEND=x11` only in
  the GTK3 build; on NVIDIA it sets `WEBKIT_DISABLE_DMABUF_RENDERER=1`.
- **Webview origin on Linux is `wails://localhost`** (`REPORT origin=wails://localhost href=wails://localhost/`,
  UA `Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 ... Safari/605.1.15`). Windows has
  `wails.localhost` (E22); `internal/bridge` `consoleOrigin` must differ per OS (the host part is
  `localhost`, so an `OriginPatterns` entry `localhost` would also admit a browser page on `http://localhost`).
- **SNI registered**: `busctl --user get-property org.kde.StatusNotifierWatcher /StatusNotifierWatcher
  org.kde.StatusNotifierWatcher RegisteredStatusNotifierItems` went from `as 4 ...` to `as 5 ...
  ":1.152/StatusNotifierItem"`; `GetConnectionUnixProcessID s :1.152` = our pid. Item properties: `Id` and
  `Title` = the `SetLabel` text (`"e59"`), `Status "Active"`, `ItemIsMenu b false`, `IconName ""`,
  `IconPixmap a(iiay) 1 64 64 ...`, `Menu o "/StatusNotifierMenu"` (com.canonical.dbusmenu; `GetLayout iias
  0 -- -1 0` lists `"Show window"` id 1, `"Quit"` id 2). Pitfall: busctl needs `--` before `-1`.
- **Window renders**: `spectacle -b -n -o <file>.png` works without interaction (exit 0); the screenshot
  showed the window "E59 window" with the HTML and the JS-written origin, and the "W" icon in the tray.
- Clicks: `busctl --user call :1.152 /StatusNotifierItem org.kde.StatusNotifierItem Activate ii 0 0` ran
  the `OnClick` handler (`TRAY CLICK`), and `busctl --user call :1.152 /StatusNotifierMenu
  com.canonical.dbusmenu Event isvu 2 clicked s "" 0` ran "Quit". That is what Plasma sends on a click,
  but a real pointer click on the icon cannot be automated on Wayland: not verified.
- Exit via the menu Quit and via SIGTERM both removed the item from `RegisteredStatusNotifierItems`.
- **Tray icons must be PNG**: `systemtray_linux.go` `iconToPX` calls `pngToImage`; the existing
  `cmd/hlab-tray/icons/*.ico` (`//go:embed icons/*.ico`) would fail with "failed to convert icon to PX".

`cmd/hlab-tray` as it is, `go build ./cmd/hlab-tray` (and `-tags e2e`) on Linux: **fails only with
`function main is undeclared in the main package`**. All other files and `internal/bridge`,
`mgmtclient`, `profile`, `sysint` compile on Linux. What stands in the way (not fixed):
- `main.go` is `//go:build windows` and uses `internal/sysint/windows` (`Paths`, `DialManagement`,
  `NewServiceControl`), all `//go:build windows`.
- `tray.go`: embeds and loads `icons/*.ico` (Windows icon format, see above).
- `options.go`, `e2e.go`: set `application.WindowsOptions` / `o.Windows.AdditionalBrowserArgs`
  (`--remote-debugging-port`, WebView2 CDP) and `WebviewUserDataPath`; they compile on Linux but have
  no effect, and WebKitGTK has no CDP port, so the e2e build needs another route on Linux.
- `internal/bridge/console.go`: `consoleOrigin = "wails.localhost"` (see origin above).
- `rsrc_windows_amd64.syso` is ignored on Linux by its name.

Playwright (local `npm install playwright` = 1.66.0, `PLAYWRIGHT_BROWSERS_PATH=<dir>
npx playwright install chromium`, no sudo, no `--with-deps`): **confirmed**. Prints `BEWARE: your OS is
not officially supported by Playwright; downloading fallback build for ubuntu24.04-x64.`; downloads
Chromium 160.0.8195.19 (chromium-1259), Chrome Headless Shell, FFmpeg: 719 MB. `ldd` shows no missing
library for either binary. `chromium.launch({headless:true})` and `{headless:false}` both loaded a page
from a `127.0.0.1` Node server and read JS output (`js-2`). The same `PLAYWRIGHT_BROWSERS_PATH` must be
set at install and at run time.

## E60 ufw drops traffic between bridge ports once `br_netfilter` is loaded; one ufw rule allows it

- Result: confirmed
- Checked on: 2026-12-15, ufw active (`-P FORWARD DROP`), kernel 7.3.8 on CachyOS
- By: check run by the user (elevated rights)
- Status: valid

How it was checked: a bridge `hlabt-br` with two network namespaces on veth
ports (`198.19.200.1/24`, `.2/24`), an HTTP server in one, a TCP connect and
a ping from the other, before and after each step:

```
modprobe br_netfilter            # what Docker does; bridge-nf-call-iptables becomes 1
echo 0 > /sys/class/net/hlabt-br/bridge/nf_call_iptables
ufw route allow in on hlabt-br out on hlabt-br
ufw route delete allow in on hlabt-br out on hlabt-br
rmmod br_netfilter
```

Observed: without the module TCP and ping pass. With it TCP is blocked and
ufw logs `UFW BLOCK` for the bridge, while **ping still passes** (ufw's
default rules accept forwarded ICMP echo requests). The per-bridge
`nf_call_iptables=0` changes nothing while the global switch is 1. After
`ufw route allow in on <bridge> out on <bridge>` TCP passes; after deleting
the rule it is blocked again.

Consequence: on a machine with Docker and ufw, servers cannot reach the
appliance until the user adds that one rule; hlab names it
(`firewall_blocks`, LHOST-09) and does not add it. A reachability probe must
use TCP: a ping reports a blocked bridge as fine. On a machine without
Docker (`br_netfilter` not loaded) nothing is needed.

## E61 Fast tests run on Linux apart from the Windows-only packages

- Result: confirmed as far as the missing OpenAPI cache allows
- Checked on: 2026-12-15, CachyOS, Go 1.27.5
- By: experiment
- Status: valid

Only `internal/platform/hyperv` and `test/docs` fail to build on Linux. All
248 other failing tests fail only with "OpenAPI description not cached"
(internal/api, cli, faults, mgmt, resources and 21 resources/* packages);
their test code has no hard-coded Windows paths.
`servers/snapshot_test.go` compares paths case-insensitively and
`cli_test.go` fakes a named-pipe error text; both are harmless on Linux. Code
after the cache load stays untested on Linux until the cache exists.
Repeat: `go test -json ./... > t.json`, collect failing leaf tests and check
each output for "not cached".

## E62 golangci-lint on Linux

- Result: refuted (golangci-lint 2.16.0)
- Checked on: 2026-12-15, CachyOS
- By: experiment
- Status: valid

`golangci-lint run ./...` on Linux shows only 3 typecheck errors in
`internal/platform/hyperv`, which hide the rest. Linting every other package
gives 23 `unused` findings in `cmd/hlab-tray` (`tray.go`, `windows.go`),
because its `main.go` is `//go:build windows`. `GOOS=windows golangci-lint
run ./...` reports 0 issues. Fix: the same build constraint for the tray
files (or a Linux `main`), and a windows tag on `internal/platform/hyperv`.
Repeat: `go list ./... | grep -vE 'platform/hyperv$|test/docs$' | sed
's|github.com/webcodingcat/hlab|.|' | xargs golangci-lint run`.

## E63 Task runs different commands per platform

- Result: confirmed for `cmd:` entries (Task 3.54.0 and 3.55.0)
- Checked on: 2026-12-15, CachyOS
- By: experiment
- Status: valid

`platforms: [windows]` / `[linux]` on single `- cmd:` entries works; a
command for another platform is skipped silently with exit 0 (`--verbose`
prints "not for current platform - ignored"). `platforms:` on a `- task:`
call is ignored, so the called task runs anyway: put it on the called task.
An invalid platform name is a parse error of the whole Taskfile (exit 102).
Repeat: a Taskfile with `- cmd: echo win` / `platforms: [windows]`,
`- cmd: echo linux` / `platforms: [linux]` and `- task: sub` / `platforms:
[windows]`; `task build` on Linux prints `linux` and sub's output.

## E64 QEMU uses a TAP created beforehand through netlink, cold and hot

- Result: confirmed
- Checked on: 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), netlink v1.3.1, go-diskfs v1.9.4, Debian 13 and Ubuntu 24.04 cloud images
- By: experiment (unshare -Urnm, no elevated rights)
- Status: valid

TAP creation (Go, the experiment's `mktap`):

```go
t := &netlink.Tuntap{LinkAttrs: netlink.LinkAttrs{Name: name}, Mode: netlink.TUNTAP_MODE_TAP,
    Flags: netlink.TUNTAP_VNET_HDR}            // Queues 0 => one queue, persistent (NonPersist false)
netlink.LinkAdd(t); l, _ := netlink.LinkByName(name)
netlink.LinkSetMaster(l, br); netlink.LinkSetUp(l); netlink.LinkSetIsolated(l, true)
netlink.BridgeVlanDel(l, 1, true, true, false, true); netlink.BridgeVlanAdd(l, 10, true, true, false, true) // private port
```

`ip -d link show` then: `tun type tap pi on vnet_hdr on persist on user root group root`, `master br0`,
`isolated on`.

Cold: `-netdev tap,id=pub,ifname=hlab-t1,script=no,downscript=no,vhost=on -device
virtio-net-pci,netdev=pub,mac=52:54:00:00:00:01,bus=rp1` (rp1 a `pcie-root-port`). Guest
`198.19.0.1/30` pinged from the namespace's `198.19.0.2` and back, 3/3, Debian 13 and Ubuntu 24.04.

Hot (QMP, free `pcie-root-port` `rp4`, TAP `hlab-t2` isolated, pvid 10):

```
netdev_add {type:"tap", id:"hot0", ifname:"hlab-t2", script:"no", downscript:"no", vhost:true}
device_add {driver:"virtio-net-pci", id:"dev-hot0", netdev:"hot0", mac:"52:54:00:00:00:02", bus:"rp4"}
```

Both returned `{}`; the guest showed `enp4s0` within 0.2 s; with `10.10.0.1/24` set by hand it
pinged the VLAN-10 peer both ways. `device_del` -> `DEVICE_DELETED` within 0.1 s, then `netdev_del`
ok. After `netdev_del` and after QEMU exited, both TAPs were still there: `master br0`, `persist on`,
isolation and `pvid 10` kept (QEMU never removes or re-enslaves a TAP it did not create).

Flag matrix (persistent TAP created with the flags on the left, QEMU started with
`-netdev tap,ifname=...,script=no,downscript=no<opt>`, -S, 3 s):

| TAP created with | `` | `vnet_hdr=on` | `vnet_hdr=off` | `vhost=on` | `queues=2` |
|---|---|---|---|---|---|
| `VNET_HDR` (pi on) | runs | runs | runs | runs | EINVAL |
| `VNET_HDR\|NO_PI` | runs | runs | runs | runs | EINVAL |
| `Flags: 0` (library default `TUN_EXCL\|ONE_QUEUE`, pi on, no vnet_hdr) | runs | runs | runs | runs | EINVAL |
| `MULTI_QUEUE\|NO_PI\|VNET_HDR`, `Queues: 1` | EINVAL | EINVAL | EINVAL | EINVAL | runs |

Error text: `could not configure /dev/net/tun (t-mq): Invalid argument`.

So **only `multi_queue` has to match** (TAP created multi-queue <=> QEMU `queues>1`). `pi`, `vnet_hdr`,
`one_queue` do not matter: QEMU's TUNSETIFF overwrites them (after a run the TAP shows `pi off`
and the `vnet_hdr` QEMU chose; after `vnet_hdr=off` it stays `vnet_hdr off` until the next attach).
Recommendation: create with `Flags: TUNTAP_VNET_HDR | TUNTAP_NO_PI`, `Queues: 0`, and do not set
`queues=` in QEMU.

Pitfalls:

- netlink's `Tuntap` with `Flags: 0` and `Queues: 0` uses `TUN_EXCL|ONE_QUEUE` (no vnet_hdr); works
  with QEMU, but set the flags explicitly. With `Queues > 0` the library returns open fds in
  `t.Fds`; close them.
- `Owner`/`Group` default to 0 (TUNSETOWNER 0 = root): fine because hlabd runs QEMU as root; a
  QEMU under another uid would need `Owner` set.
- `vhost=on` worked (`/dev/vhost-net` is 0666 here); with `vhost=on` QEMU fails hard if vhost is
  unavailable, so leave it off or probe `/dev/vhost-net` first.
- `DEVICE_DELETED` arrives **twice** for a NIC: first `{"path": ".../dev-hot0/virtio-backend"}`
  (no `device` key), then `{"device": "dev-hot0", "path": "/machine/peripheral/dev-hot0"}`. Wait for
  the one whose `data.device` equals the id before `netdev_del`.
- A hot-added NIC is not renamed by cloud-init (guest name `enp4s0`); it gets no configuration
  unless the agent/guest config matches it by MAC.
- Inside a user namespace `nsenter` resets the cwd to `/` unless `-w` is given.

Setup for repeating (E64, shared with E64-E67): Checked on 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), Go 1.27.5 with
`vishvananda/netlink v1.3.1` and `diskfs/go-diskfs v1.9.4` (the repository's versions),
OVMF `/usr/share/edk2/x64/OVMF_CODE.4m.fd` / `OVMF_VARS.4m.fd`, cloud images
`debian-13-generic-amd64.qcow2` (trixie/latest) and `noble-server-cloudimg-amd64.img` (current).
No elevated rights, no installs. Everything ran in a user + network + mount namespace held
by `unshare -Urnm --propagation private sleep infinity`, entered with
`nsenter -t <pid> -U -n -m --preserve-credentials -w` (E50 style). QEMU, ssh, ping and a
`python3 -m http.server 18780 --bind 127.0.0.1` ran inside it. Namespace, QEMU and HTTP server
were ended afterwards; the scratch folder is `.project/research/experiments/qemu-tap/` (git-ignored).

Namespace network: `br0` (`vlan_filtering 1 vlan_default_pvid 1`), veth `hlab-host`
(198.19.0.2/30) / `hp` (port, `isolated on`), and a veth `pv` (10.10.0.2/24) / `pvp` (port, not
isolated, `pvid 10 untagged`) as a VLAN-10 peer.

1. `unshare -Urnm --propagation private sleep infinity &`; run all steps through
   `nsenter -t <pid> -U -n -m --preserve-credentials -w`.
2. Bridge and veths as above; TAPs with the Go snippet in A1.
3. Seed with `cidata.BuildFile` (plus `DHCP4`), overlay `qemu-img create -f qcow2 -b <image> -F qcow2`,
   VARS copy; QEMU line: `-machine pc-q35-11.1,accel=kvm -cpu host -m 1536 -smp 2 -display none -S
   -nodefaults`, two pflash drives, four `pcie-root-port`s on `pcie.0` (chassis 1-4, addr 0x10.0-3,
   multifunction on the first), virtio-scsi on rp3, `scsi-hd` LUN 0 `bootindex=1`, `scsi-cd` LUN 100,
   NICs as in A1/A2, QMP as in A4, `-serial file:serial.log`.
4. Over QMP: `qmp_capabilities`, `cont`; SSH via `127.0.0.1:2201` with the key from meta-data;
   checks `cloud-init status --long`, `/run/cloud-init/ds-identify.log`, `ip -br addr`, `ip -4 route`;
   then hot-add/remove as in A1 and `system_powerdown`.

## E65 A user-mode NIC with DHCP coexists with the static public NIC and carries the default route

- Result: confirmed
- Checked on: 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), netlink v1.3.1, go-diskfs v1.9.4, Debian 13 and Ubuntu 24.04 cloud images
- By: experiment (unshare -Urnm, no elevated rights)
- Status: valid

Same VM: NIC 1 public TAP (bridge port, appliance-style not isolated), NIC 2
`-netdev user,id=up,hostfwd=tcp:127.0.0.1:2201-:22 -device virtio-net-pci,netdev=up,mac=52:54:00:00:00:03,bus=rp2`,
plus the hot-plugged NIC of A1. network-config as written by hlab's cidata code:

```json
{"network":{"version":2,"ethernets":{
 "eth0":{"match":{"macaddress":"52:54:00:00:00:01"},"set-name":"eth0","addresses":["198.19.0.1/30"]},
 "eth1":{"match":{"macaddress":"52:54:00:00:00:03"},"set-name":"eth1","dhcp4":true,"optional":true}}}}
```

Result, identical on Debian 13 and Ubuntu 24.04:

```
eth0  UP  198.19.0.1/30
eth1  UP  10.0.2.15/24 metric 100
default via 10.0.2.2 dev eth1 proto dhcp src 10.0.2.15 metric 100
198.19.0.0/30 dev eth0 proto kernel scope link src 198.19.0.1
ip route get 1.1.1.1 -> via 10.0.2.2 dev eth1
curl http://10.0.2.2:18780/hello.txt -> served by the namespace's 127.0.0.1:18780
```

`systemd-networkd-wait-online` active; SSH ready 17 s (Debian) / 29 s (Ubuntu) after `cont`.
Internet through slirp could not be shown here (the namespace has no uplink); E49 covers that.

**Gap in hlab's code:** `internal/cidata` has no way to write `dhcp4: true` (`Interface` has no such
field; an interface without addresses becomes only `optional: true`, which leaves it unconfigured).
The experiment used a copy of `cidata.go` with `DHCP4 bool` on `Interface` and
`dhcp4,omitempty` on the `ethernet` struct. Proposal: add `DHCP4 bool` to `cidata.Interface`
(extending, not breaking) and set it for the appliance's user-network NIC.

Setup for repeating (E65, shared with E64-E67): Checked on 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), Go 1.27.5 with
`vishvananda/netlink v1.3.1` and `diskfs/go-diskfs v1.9.4` (the repository's versions),
OVMF `/usr/share/edk2/x64/OVMF_CODE.4m.fd` / `OVMF_VARS.4m.fd`, cloud images
`debian-13-generic-amd64.qcow2` (trixie/latest) and `noble-server-cloudimg-amd64.img` (current).
No elevated rights, no installs. Everything ran in a user + network + mount namespace held
by `unshare -Urnm --propagation private sleep infinity`, entered with
`nsenter -t <pid> -U -n -m --preserve-credentials -w` (E50 style). QEMU, ssh, ping and a
`python3 -m http.server 18780 --bind 127.0.0.1` ran inside it. Namespace, QEMU and HTTP server
were ended afterwards; the scratch folder is `.project/research/experiments/qemu-tap/` (git-ignored).

Namespace network: `br0` (`vlan_filtering 1 vlan_default_pvid 1`), veth `hlab-host`
(198.19.0.2/30) / `hp` (port, `isolated on`), and a veth `pv` (10.10.0.2/24) / `pvp` (port, not
isolated, `pvid 10 untagged`) as a VLAN-10 peer.

1. `unshare -Urnm --propagation private sleep infinity &`; run all steps through
   `nsenter -t <pid> -U -n -m --preserve-credentials -w`.
2. Bridge and veths as above; TAPs with the Go snippet in A1.
3. Seed with `cidata.BuildFile` (plus `DHCP4`), overlay `qemu-img create -f qcow2 -b <image> -F qcow2`,
   VARS copy; QEMU line: `-machine pc-q35-11.1,accel=kvm -cpu host -m 1536 -smp 2 -display none -S
   -nodefaults`, two pflash drives, four `pcie-root-port`s on `pcie.0` (chassis 1-4, addr 0x10.0-3,
   multifunction on the first), virtio-scsi on rp3, `scsi-hd` LUN 0 `bootindex=1`, `scsi-cd` LUN 100,
   NICs as in A1/A2, QMP as in A4, `-serial file:serial.log`.
4. Over QMP: `qmp_capabilities`, `cont`; SSH via `127.0.0.1:2201` with the key from meta-data;
   checks `cloud-init status --long`, `/run/cloud-init/ds-identify.log`, `ip -br addr`, `ip -4 route`;
   then hot-add/remove as in A1 and `system_powerdown`.

## E66 The cidata ISO from go-diskfs on scsi-cd LUN 100 is found by cloud-init

- Result: confirmed
- Checked on: 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), netlink v1.3.1, go-diskfs v1.9.4, Debian 13 and Ubuntu 24.04 cloud images
- By: experiment (unshare -Urnm, no elevated rights)
- Status: valid

ISO built by hlab's `cidata.BuildFile` (copied verbatim except the DHCP4 field): 1 056 768 bytes,
`file`: `ISO 9660 CD-ROM filesystem data 'cidata'`. Attached as

```
-device virtio-scsi-pci,id=scsi0,bus=rp3
-blockdev driver=raw,node-name=cidata,read-only=on,file.driver=file,file.filename=seed.iso
-device scsi-cd,drive=cidata,bus=scsi0.0,scsi-id=0,lun=100
```

Both guests: `ds-identify`: `ISO9660_DEVS=/dev/sr0=cidata`; `cloud-init status --wait --long`:
`status: done`, `detail: DataSourceNoCloud [seed=/dev/sr0]`, `errors: []`; `lsblk`: `sr0 0:0:0:100
cidata iso9660`, system disk `sda 0:0:0:0`; SSH key from meta-data and network-config applied.

Setup for repeating (E66, shared with E64-E67): Checked on 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), Go 1.27.5 with
`vishvananda/netlink v1.3.1` and `diskfs/go-diskfs v1.9.4` (the repository's versions),
OVMF `/usr/share/edk2/x64/OVMF_CODE.4m.fd` / `OVMF_VARS.4m.fd`, cloud images
`debian-13-generic-amd64.qcow2` (trixie/latest) and `noble-server-cloudimg-amd64.img` (current).
No elevated rights, no installs. Everything ran in a user + network + mount namespace held
by `unshare -Urnm --propagation private sleep infinity`, entered with
`nsenter -t <pid> -U -n -m --preserve-credentials -w` (E50 style). QEMU, ssh, ping and a
`python3 -m http.server 18780 --bind 127.0.0.1` ran inside it. Namespace, QEMU and HTTP server
were ended afterwards; the scratch folder is `.project/research/experiments/qemu-tap/` (git-ignored).

Namespace network: `br0` (`vlan_filtering 1 vlan_default_pvid 1`), veth `hlab-host`
(198.19.0.2/30) / `hp` (port, `isolated on`), and a veth `pv` (10.10.0.2/24) / `pvp` (port, not
isolated, `pvid 10 untagged`) as a VLAN-10 peer.

1. `unshare -Urnm --propagation private sleep infinity &`; run all steps through
   `nsenter -t <pid> -U -n -m --preserve-credentials -w`.
2. Bridge and veths as above; TAPs with the Go snippet in A1.
3. Seed with `cidata.BuildFile` (plus `DHCP4`), overlay `qemu-img create -f qcow2 -b <image> -F qcow2`,
   VARS copy; QEMU line: `-machine pc-q35-11.1,accel=kvm -cpu host -m 1536 -smp 2 -display none -S
   -nodefaults`, two pflash drives, four `pcie-root-port`s on `pcie.0` (chassis 1-4, addr 0x10.0-3,
   multifunction on the first), virtio-scsi on rp3, `scsi-hd` LUN 0 `bootindex=1`, `scsi-cd` LUN 100,
   NICs as in A1/A2, QMP as in A4, `-serial file:serial.log`.
4. Over QMP: `qmp_capabilities`, `cont`; SSH via `127.0.0.1:2201` with the key from meta-data;
   checks `cloud-init status --long`, `/run/cloud-init/ds-identify.log`, `ip -br addr`, `ip -4 route`;
   then hot-add/remove as in A1 and `system_powerdown`.

## E67 QEMU 11.1 machine type names and QMP lifecycle events

- Result: confirmed
- Checked on: 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), netlink v1.3.1, go-diskfs v1.9.4, Debian 13 and Ubuntu 24.04 cloud images
- By: experiment (unshare -Urnm, no elevated rights)
- Status: valid

`qemu-system-x86_64 -machine help` (11.1.4): `q35 (alias of pc-q35-11.1)`, `pc-q35-11.1`,
`pc-q35-11.0`, `pc-q35-10.2`, `10.1`, `10.0`, `9.2`, `9.1`, `9.0`, `8.2`; `8.1` down to `5.2` are marked
`(deprecated)`. Pin `pc-q35-11.1` (used successfully with `accel=kvm`); `query-machines` lists the
same with a `deprecated` flag, usable to check a pinned type still exists after a QEMU upgrade.

QMP: `-chardev socket,id=qmp0,path=<vm>/qmp.sock,server=on,wait=off -object monitor-qmp,id=mon0,chardev=qmp0`
works (`-object monitor-qmp,help`: `chardev`, `close-action`, `pretty`). Greeting
`{"QMP":{"version":{"qemu":{"micro":4,"minor":1,"major":11}},"capabilities":["oob"]}}`.
Observed sequence:

```
query-status (after -S)  -> {"status":"prelaunch","running":false}
cont                     -> EVENT RESUME {}   (arrives BEFORE the {"return":{}} of cont)
query-status             -> {"status":"running","running":true}
stop                     -> EVENT STOP, then return
system_powerdown         -> EVENT POWERDOWN, return; guest shuts down ->
                            EVENT SHUTDOWN {"guest":true,"reason":"guest-shutdown"}; socket EOF; exit 0
quit                     -> EVENT SHUTDOWN {"guest":false,"reason":"host-qmp-quit"}, return, then
                            the connection is reset (ECONNRESET, not a clean EOF)
```

Pitfalls for the QMP client:

- There is no `RUNNING` event: "running" is `RESUME` (or `query-status` `running: true`).
- Events can arrive before the command's own return (RESUME before cont's return, SHUTDOWN before
  quit's return); the reader must not treat an event as the reply, and must have seen events that
  arrived during the command.
- After `quit` (and after a guest shutdown) the socket closes; a read error ECONNRESET is normal
  end of the process, not a failure.
- Without `-no-shutdown` QEMU exits by itself after `SHUTDOWN` (exit code 0).

Setup for repeating (E67, shared with E64-E67): Checked on 2026-12-15, QEMU 11.1.4 on CachyOS (kernel 7.3.8), Go 1.27.5 with
`vishvananda/netlink v1.3.1` and `diskfs/go-diskfs v1.9.4` (the repository's versions),
OVMF `/usr/share/edk2/x64/OVMF_CODE.4m.fd` / `OVMF_VARS.4m.fd`, cloud images
`debian-13-generic-amd64.qcow2` (trixie/latest) and `noble-server-cloudimg-amd64.img` (current).
No elevated rights, no installs. Everything ran in a user + network + mount namespace held
by `unshare -Urnm --propagation private sleep infinity`, entered with
`nsenter -t <pid> -U -n -m --preserve-credentials -w` (E50 style). QEMU, ssh, ping and a
`python3 -m http.server 18780 --bind 127.0.0.1` ran inside it. Namespace, QEMU and HTTP server
were ended afterwards; the scratch folder is `.project/research/experiments/qemu-tap/` (git-ignored).

Namespace network: `br0` (`vlan_filtering 1 vlan_default_pvid 1`), veth `hlab-host`
(198.19.0.2/30) / `hp` (port, `isolated on`), and a veth `pv` (10.10.0.2/24) / `pvp` (port, not
isolated, `pvid 10 untagged`) as a VLAN-10 peer.

1. `unshare -Urnm --propagation private sleep infinity &`; run all steps through
   `nsenter -t <pid> -U -n -m --preserve-credentials -w`.
2. Bridge and veths as above; TAPs with the Go snippet in A1.
3. Seed with `cidata.BuildFile` (plus `DHCP4`), overlay `qemu-img create -f qcow2 -b <image> -F qcow2`,
   VARS copy; QEMU line: `-machine pc-q35-11.1,accel=kvm -cpu host -m 1536 -smp 2 -display none -S
   -nodefaults`, two pflash drives, four `pcie-root-port`s on `pcie.0` (chassis 1-4, addr 0x10.0-3,
   multifunction on the first), virtio-scsi on rp3, `scsi-hd` LUN 0 `bootindex=1`, `scsi-cd` LUN 100,
   NICs as in A1/A2, QMP as in A4, `-serial file:serial.log`.
4. Over QMP: `qmp_capabilities`, `cont`; SSH via `127.0.0.1:2201` with the key from meta-data;
   checks `cloud-init status --long`, `/run/cloud-init/ds-identify.log`, `ip -br addr`, `ip -4 route`;
   then hot-add/remove as in A1 and `system_powerdown`.

## E68 Snapshot of a running VM with `blockdev-backup sync=full`

- Result: confirmed; the target is a standalone qcow2 with the state at job start (crash-consistent)
- Checked on: 2026-12-15, QEMU / qemu-img 11.1.4 on CachyOS (kernel 7.3.8), KVM, no root
- By: experiment
- Status: valid

Target: `qemu-img create -f qcow2 <t> <exact virtual size of the source>` plus `blockdev-add`
(qcow2 over file); a different size is refused at once ("Source and target image have different
sizes"). A pair of `blockdev-create` jobs also works, each needs `job-dismiss`. Run
`blockdev-backup {job-id, device:<node>, target, sync:"full", auto-dismiss:false}` and poll
`query-jobs` until `concluded`: success has no `error` field; a failure (EIO/ENOSPC injected with
`blkdebug` on the target) gives `BLOCK_JOB_ERROR`, `aborting`, `BLOCK_JOB_COMPLETED` with `error`,
then `concluded` with the same `error`; cancel reads "Operation canceled". A brief `paused` at the
start is normal. Clean up with `job-dismiss`, then `blockdev-del`. With the default auto-dismiss the
job vanishes on its end and the error is only in the event. A VM quit during the job leaves a
partial target: delete the target unless the job concluded without error. 20 GiB virtual with
4.77 GiB written took 5-10 s (source mostly in page cache). The target has no backing file, passes
`qemu-img check`, and boots with the data intact (ext4 replays its journal once). Its size on disk is
about the used space (the base image's compressed clusters are written uncompressed).
Repeat: Ubuntu 24.04 / Debian 13 cloud images as a qcow2 child, layout of E51/E52/E55, the QMP
sequence above, verify with `qemu-img info/check/compare` and by booting the target (`md5sum -c`).

## E69 `block_resize` of a running `scsi-hd` behind virtio-scsi reaches the guest at once

- Result: confirmed on Ubuntu 24.04 and Debian 13
- Checked on: 2026-12-15, QEMU 11.1.4 on CachyOS, KVM
- By: experiment
- Status: valid

`block_resize {node-name, size}` returns in 0.02 s; without a rescan `blockdev --getsize64` on
`/dev/disk/by-id/scsi-0HC_Volume_<id>` shows the new size at the first poll (~0.2 s; kernel logs
"Capacity data has changed"). Works mounted; online `resize2fs` then grows the filesystem. The system
disk grows the same way. Repeat: attach a qcow2 volume as `scsi-hd` with the HC serial, resize by node
name, poll the size over SSH.

## E70 `qemu-img resize` and `qemu-img convert -O qcow2` of a stopped child with a backing file

- Result: confirmed; resize keeps the backing file, convert gives a standalone image; both boot
- Checked on: 2026-12-15, qemu-img 11.1.4 on CachyOS
- By: experiment
- Status: valid

Resize takes 0.03 s; convert 2-4 s, `qemu-img compare` reports identical, right size, no backing
file. While a QEMU process holds the image both fail with `Failed to get "write" lock`, so "stopped"
means the QEMU process has exited. Growing the root partition is the guest's: Ubuntu grows it only
when cloud-init runs with its seed attached, Debian also without (hlab keeps cidata attached).
Repeat: stop the VM of E68, run both commands, boot the results and check `md5sum -c`.

## E71 OVMF boots a second DVD drive at `scsi-id=1,lun=0`, LUN 7 or AHCI, never at LUN 101

- Result: confirmed for `scsi-cd` at `scsi-id=1,lun=0` (`Scsi(0x1,0x0)`), `scsi-cd` at LUN 7 and
  `ide-cd` on q35's AHCI; at `scsi-id=0,lun=101` the firmware never boots it and falls back to the disk
- Checked on: 2026-12-15, QEMU 11.1.4, non-secure `OVMF_CODE.4m.fd`, machine of
  `internal/platform/qemu/cmdline.go`, Ubuntu 24.04 cloud image, cidata from `cidata.BuildFile`,
  `ubuntu-22.04.5-live-server-amd64.iso` (sha256 verified)
- By: experiment
- Status: superseded (OVMF; under SeaBIOS slot 1 at `scsi-id=1,lun=0` boots, see E81)

In every layout the server disk stays `sda` (root `sda1`) and cloud-init finds cidata at LUN 100 by its
label. The guest names the ISO drive `sr1`, HCTL `0:0:1:0` at `scsi-id=1`; `sr0` at LUN 7; `sr1` (sata)
as `ide-cd`. Which CD is `sr0` differs by layout, so cidata is not always `sr0`. LUN 1-7 collides with
the volume LUNs; `ide.0` refuses hot-plug. The firmware's choice is read from the serial log
(`BdsDxe: loading BootNNNN "<desc>" from <path>` / `starting`). After its first boot the guest
registers an "Ubuntu" boot entry in the VM's VARS, so later disk boots show that entry instead of
"QEMU HARDDISK". Repeat: start the machine with the candidate drive (e.g.
`-device scsi-cd,id=dev-uiso,bus=scsi0.0,scsi-id=1,lun=0,bootindex=0`), insert the ISO (E73),
`system_reset`, wait at most 60 s for `BdsDxe: starting` and check its device path.

## E72 A boot order changed on a running VM applies at the next `system_reset`

- Result: confirmed for `qom-set ... bootindex` on `scsi-hd`, `scsi-cd` and `ide-cd`, and for
  `device_del` plus `device_add` of a `scsi-cd`
- Checked on: 2026-12-15, as E71
- By: experiment
- Status: superseded (OVMF; rechecked under SeaBIOS in E82)

Two devices cannot share a bootindex value (QEMU refuses). Repeat: start with the ISO drive at
`bootindex=2`, change it by each way, one `system_reset` each, deadline 20-60 s per firmware line.

## E73 A medium inserted into an empty drive boots after reset; eject plus reset returns to the disk

- Result: confirmed; an empty drive with `bootindex=0` is skipped by the firmware
- Checked on: 2026-12-15, as E71
- By: experiment
- Status: superseded (OVMF; under SeaBIOS no stall in 25 resets, see E81)

Insert: `blockdev-add` file node (read-only) and raw node, `blockdev-open-tray {id, force:true}`,
`blockdev-insert-medium {id, node-name}`, `blockdev-close-tray {id}`, `system_reset`. Eject:
open tray (force), `blockdev-remove-medium`, close tray, `blockdev-del` both nodes, `system_reset`
(QMP `eject {id, force:true}` gives the same result). Unexplained: 3 of about 25 resets, while 4-6
VMs ran, left OVMF stuck at its logo with no `BdsDxe` line for 60 s, 1-2 s after the guest's boot
loader started; once another reset recovered, once it stayed stuck through 5 more (only a new QEMU
process would help); a repeat of 20 resets with 2 VMs had none. Wait for the boot after every reset
with a deadline. Repeat: the sequences above on the machine of E71.

## E74 Ubuntu 22.04.5 live server boots under OVMF without Secure Boot

- Result: confirmed; GRUB 2.06 "Try or Install Ubuntu Server" shows (also on the serial console),
  about 75 s later the live console ("ubuntu-server tty1") is on the screen
- Checked on: 2026-12-15, as E71
- By: experiment
- Status: superseded (Linux VMs boot with legacy BIOS since 2026-12-16, see E77)

Kernel output goes to the screen only, so on the serial console the evidence ends at the GRUB menu.
Not checked: whether the live ISO's cloud-init applies hlab's seed from the cidata drive. Repeat: E71
with a VGA device added and QMP `screendump` after a few seconds and after ~75 s.

## E75 rocky-8 and alma-8 do not boot under Arch's edk2-ovmf 202611

- Result: refuted that every catalog image boots on the Linux host: rocky-8 (shim 15.8, grub2 2.02-156.el8) and alma-8 (shim 16.1, grub2 2.02-170.el8_10.3) page-fault on an instruction fetch (I:1, P:1) right after `BdsDxe: starting Boot0002`
- Checked on: 2026-12-16, QEMU 11.1.4, edk2-ovmf 202611 (`OVMF_CODE.4m.fd`, non-secure) on CachyOS, KVM
- By: experiment
- Status: superseded (Linux VMs boot with legacy BIOS since 2026-12-16, see E77)

In both images grubx64.efi has the NX_COMPAT flag but only 0x200 section alignment; on Rocky 8 the fault
address is grub's entry point (load address + 0x400), so shim's use of the EFI memory attribute protocol
leaves grub's code non-executable. `-fw_cfg name=opt/org.tianocore/UninstallMemAttrProtocol,string=y`
changes nothing: edk2 202611 no longer reads it (left: EFIShellSupport, EnableLegacyLoader,
FirmwareSetupSupport, IPv4/IPv6(PXE)Support, ISCSISupport, PagingLevel, SDCardSupport,
UsbStorageSupport, VirtioNetSupport, X-Cpuhp-Bugcheck-Override, opt/ovmf/PcdSetNxForStack,
opt/ovmf/X-PciMmio64Mb). `-cpu host,-nx` gets past shim to the grub menu, but the el8 4.18 kernel's EFI
stub then faults writing to a read-only page. Repeat: boot the Rocky-8 GenericCloud image as a qcow2
child with the machine of `internal/platform/qemu/cmdline.go` plus `-serial file:<log>`, wait at most
60 s for the fault dump on the serial log.

## E76 Debian 12 needs a serial port to boot under QEMU

- Result: confirmed; without a serial port Debian 12 spins at 100% CPU and never mounts its root, with `-serial null` or a serial file it reaches login in about 25 s (also with TAP and vhost)
- Checked on: 2026-12-16, QEMU 11.1.4 on CachyOS, KVM, debian-12 genericcloud image
- By: experiment
- Status: valid

Same cause as on Hyper-V (DECISIONS 2026-11-18). Repeat: boot the image with and without `-serial null`,
wait at most 2 min for SSH.

## E77 Hetzner's x86 cloud servers boot with legacy BIOS

- Result: confirmed; a Hetzner cloud server has no `/sys/firmware/efi`, Debian 13 included
- Checked on: 2026-12-16, real Hetzner Cloud
- By: the user
- Status: valid

Repeat on a server: `[ -d /sys/firmware/efi ] && echo UEFI || echo BIOS`. The user reported BIOS; the
server types tried were not noted.

## E78 Every catalog system image boots under SeaBIOS, rocky-8 and alma-8 included

- Result: confirmed; all 16 images reach cloud-init `done` from the seed at LUN 100 and have no `/sys/firmware/efi` (DMI BIOS vendor `SeaBIOS`)
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

Times to cloud-init done 17-38 s for most; rocky-8 24.3 s, alma-8 22.1 s (the E75 crash is UEFI only);
debian-12 133 s, a 2-minute `systemd-networkd-wait-online` timeout that a control run under OVMF showed
too; ubuntu-26.04 ends `degraded done` (interface rename fails, not firmware). Ubuntu 24.04 and Debian 13
disks first booted under UEFI boot under SeaBIOS as well. Repeat: qcow2 child of the image
(`qemu-img create -f qcow2 -b <image> -F qcow2 disk.qcow2 20G`), the machine above plus
`-serial file:<log>` and `-fw_cfg name=etc/sercon-port,file=<2 bytes f8 03>` (mirrors SeaBIOS's
`Booting from ...` to COM1), `cont`, SSH within 3 min, `cloud-init status --wait`,
`[ -d /sys/firmware/efi ] && echo UEFI || echo BIOS`.

## E79 The appliance boots under SeaBIOS

- Result: confirmed; agent up at 14 s, cloud-init done at 31 s (TCG: 89 s and 180 s)
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

Built as appliance.go does: a 10 GiB child of the catalog debian-13 image plus the service's cidata.iso.
Repeat: as E78 with that disk and seed.

## E80 The rescue disk as virtio-blk on rp8 boots by its boot index under SeaBIOS

- Result: confirmed cold (bootindex 1) and hot (`device_add` plus `system_reset`); removing it plus a reset boots the server disk; the server disk stays `/dev/sda`, the rescue system runs from `/dev/vda1`; the same under TCG
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

Repeat: E78's machine plus the rescue disk as `virtio-blk-pci` on `rp8`, wait at most 60 s (KVM) or
240 s (TCG) for `Booting from Hard Disk` on COM1, then SSH and `lsblk`.

## E81 SeaBIOS boots the ISO in DVD slot 1 at `scsi-id=1,lun=0`

- Result: confirmed cold with a medium (GRUB after 0.5 s, installer on screen at 100 s), after insert into the empty drive plus `system_reset` (5 of 5), eject plus reset returns to the disk (5 of 5, QMP `eject` too); an empty drive with a boot index is skipped at no measurable cost; the same under TCG (2 of 2); no reset stall in 17 resets under KVM (up to 6 VMs running) and 8 under TCG
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

When nothing in the boot order boots, SeaBIOS falls through to the virtio-net iPXE ROM and gives up after
about 10 s (`-boot strict=on` would stop after about 1 s; no requirement needs it). Repeat: the insert and
eject sequences of E73 on E78's machine with `ubuntu-22.04.5-live-server-amd64.iso`, deadline 60 s per
`Booting from DVD/CD` line.

## E82 SeaBIOS follows bootindex, applies a live `qom-set` at the next reset, and sees every LUN

- Result: confirmed; bootindex on `scsi-hd`, `scsi-cd` and `virtio-blk` is followed from cold; `qom-set` of bootindex on a running VM takes effect at the next `system_reset` (3 of 3); volumes at LUN 1, 5, 7, 8 and 63 appear as `scsi-0HC_Volume_*` and cloud-init finds cidata at LUN 100; unlike OVMF, SeaBIOS also boots SCSI disks at LUN 8, 63 and 100
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

Repeat: E72's steps on E78's machine.

## E83 Saved state with a hot-added NIC and disk under SeaBIOS

- Result: confirmed; save 8.8 s (state file 2056 MiB apparent, 1311 MiB allocated), load 0.33 s, SSH 1.65 s after `cont`; RAM checksum, uptime and a tick file continue; both hot-added devices are present
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

Repeat: E54's sequence on E78's machine after `device_add` of a virtio-net NIC and a scsi-hd disk.

## E84 Without KVM the BIOS boot works the same

- Result: confirmed with accel=tcg and `-cpu max`: Debian 13 reaches cloud-init done in 89.7 s, Ubuntu 24.04 in 178.1 s, rescue and ISO behave as under KVM
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2 (Arch package `seabios`), CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` without the pflash drives (q35 loads `bios-256k.bin` itself, no `-bios` needed), seeds from `cidata.BuildFile`, images and ISO checked against their checksum files
- By: experiment
- Status: valid

Repeat: E78, E80 and E81 with `accel=tcg` and `-cpu max`, boot deadline 8 min.

## E85 Std VGA at `pcie.0 addr=0x1` shows SeaBIOS, kernel boot and the login prompt over VNC

- Result: confirmed for `VGA` with ubuntu-24.04 and debian-13; `bochs-display` fails with ubuntu-24.04 (picture stays on "Booting from Hard Disk..." because Ubuntu's cloud kernel has neither a DRM driver for it nor VGA text mode); `virtio-vga` not checked, Arch ships it as a separate module package that is not installed
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2, CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` (no pflash) plus `-vnc unix:<vm>/vnc.sock,password=on`, a display device and a tablet; images noble-server-cloudimg-amd64 and debian-13-generic-amd64, checked against their checksum files
- By: experiment
- Status: valid

The picture changes size several times per boot: Ubuntu 640x480 -> 720x400 (stays in VGA text mode),
Debian 640x480 -> 720x400 -> 800x600 (GRUB) -> 720x400 -> 1280x800 once `bochs-drm` loads; the relay
must handle every DesktopSize change. Address 0x1 does not clash with the root ports at 0x10.x. Pitfall:
a Unix socket path must be shorter than 108 bytes, otherwise QEMU refuses to start (`UNIX socket path
'...' is too long`); long VM names under a long data root can hit this. Repeat: E78's machine plus
`-vnc unix:<vm>/vnc.sock,password=on -device VGA,id=video0,bus=pcie.0,addr=0x1 -device
qemu-xhci,id=xhci,bus=pcie.0,addr=0x2 -device usb-tablet,id=tablet0,bus=xhci.0`; QMP `set_password
{protocol:"vnc",password:"s3cr3tpw"}`, an RFB 3.8 client (SetPixelFormat 32 bpp, SetEncodings `[0,
-223]`; VNC auth = DES-ECB of the 16-byte challenge with the bit-reversed 8-byte password, e.g. `openssl
enc -des-ecb -K <hex> -nopad -provider legacy -provider default`), `cont`, save the framebuffer as PNG
every second and look at it at about 1 s, 5 s and after SSH answers. A NoCloud seed over HTTP
(`-smbios type=1,serial=ds=nocloud;s=http://10.0.2.2:<port>/` plus `python3 -m http.server`) is enough.

## E86 The tablet delivers absolute pointer, buttons and one wheel step; the keyboard is "AT Translated Set 2 keyboard"

- Result: confirmed for `usb-tablet` on `qemu-xhci` ("QEMU QEMU USB Tablet") and `virtio-tablet-pci` ("QEMU Virtio Tablet") with both images; RFB moves arrive as EV_ABS scaled to 0..32767, mask 1 as BTN_LEFT, masks 8/16 as exactly one REL_WHEEL step (+-1; usb-tablet also REL_WHEEL_HI_RES +-120); a KeyEvent `a` arrives as key 30 on "AT Translated Set 2 keyboard"
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2, CachyOS kernel 7.3.8, KVM; E85's machine with `usb-tablet` or `virtio-tablet-pci,bus=pcie.0,addr=0x3`
- By: experiment
- Status: valid

q35 also shows two "VirtualPS/2 VMware VMMouse" devices that never receive VNC input; a test must look
for the tablet name (the Hyper-V name "Microsoft Vmbus HID-compliant Mouse" does not exist on QEMU).
Repeat: E85's setup; in the guest, as root, read every `/dev/input/eventN` whose name in
`/proc/bus/input/devices` matches tablet, keyboard or mouse with `select` for 6 s (24-byte
`struct input_event`); from the host send PointerEvents `struct.pack(">BBHH", 5, mask, x, y)` and a
KeyEvent.

## E87 QEMU's VNC server has no handshake timeout

- Result: confirmed; a connection that read the greeting and sent nothing was still open after 135 s and then got the security types `[2]`; one waiting 65 s at the auth challenge still got a proper auth result
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E85's machine held at `-S`
- By: experiment
- Status: valid

If hlab wants a limit on idle connections before authentication, the relay has to enforce it. Repeat:
connect to `vnc.sock`, read 12 bytes, sleep 70 s, send `RFB 003.008\n`, read the type list.

## E88 `expire_password` limits a console password; authenticated clients stay; `set_password` does not reset an expiry

- Result: confirmed; after `expire_password {protocol:"vnc",time:"+60"}` auth works at +50 s and fails at +65 s; clients authenticated before keep receiving updates, also after `time:"now"`; a pending answer is checked against the password current when it arrives (old fails, new succeeds) and `set_password` does not close the connection
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E85's machine held at `-S`
- By: experiment
- Status: valid

Pitfall: an expiry outlives a later `set_password` (after `expire +10` and `set_password` at +5 s the new
password fails at +12 s; after `expire now` a fresh `set_password` alone still fails). Issue every
password as `set_password` immediately followed by `expire_password` (`"+60"` or `"never"`).
`connected:"disconnect"` or `"fail"` are rejected for VNC (must be `keep`). Repeat: the sequences
above on a VM held at `-S` (no guest needed), reading the RFB SecurityResult.

## E89 QEMU sends only the encodings the client asked for

- Result: confirmed; a client with SetEncodings `[0, -223]` received only Raw and DesktopSize rectangles in every run (up to 67 000 rectangles and 4 resizes per boot); adding -258 gave exactly one -258 rectangle (the Extended Key Event ack) right after SetEncodings
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2, CachyOS kernel 7.3.8, KVM; E85's machine
- By: experiment
- Status: valid

Repeat: E85's flow with a client that sends SetEncodings `struct.pack(">BxH", 2, n)` plus `">i"`
values, counts the encoding of every rectangle and aborts on any other encoding or message type.

## E90 Display and tablet keep NIC names, hot-plug and saved state working

- Result: confirmed; guest NIC names (`enp2s0`, `enp7s0`) and root-port bus numbers are the same with and without VGA and tablet; a hot-added NIC on rp4 (`enp4s0`) and LUN 1 (`scsi-0HC_Volume_101234567`) survive save and load, the tablet and the VNC picture work after `cont`
- Checked on: 2026-12-16, QEMU 11.1.4, SeaBIOS 1.17.0-2, CachyOS kernel 7.3.8, KVM; E85's machine, each of no display/tablet, VGA + usb-tablet and VGA + virtio-tablet, both images
- By: experiment
- Status: valid

Pitfalls: the VNC password is not part of the saved state; a resumed process refuses auth until
`set_password` runs again. A state saved without VGA/tablet loads into a command line with them without
error, but the guest has no display or tablet until its next reboot (VNC shows "Guest has not initialized
the display (yet)." at 640x480). Repeat: E54's save/load sequence on E85's machine after `device_add` of
a NIC and a disk; compare `ip -br link`, `/dev/disk/by-id`, `/proc/bus/input/devices` and an RFB
snapshot before and after.

## E91 `block_set_io_throttle` by the qdev id limits a `-blockdev` `scsi-hd` to `iops`, normalised by `iops_size`

- Result: confirmed; limit 200 with `iops_size` 8192: 8k random reads 197 IOPS (unlimited 29 029), 64k reads count 8 each (125 I/Os in 5 s), 4k reads count as one
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; the machine of `internal/platform/qemu/cmdline.go` (SeaBIOS), Debian 13 genericcloud guest with fio 3.39
- By: experiment
- Status: valid

Pitfalls: all six of `bps`, `bps_rd`, `bps_wr`, `iops`, `iops_rd`, `iops_wr` are required (`Parameter
'bps' is missing`); with `-blockdev` there is no BlockBackend name, so `"device":"<node>"` gives
`DeviceNotFound` and only `"id":"dev-<id>"` (the qdev id) works; the throttle group is named after the
qdev id. Repeat: a data disk `qemu-img create -f qcow2 d1.qcow2 2G` as `-blockdev
driver=file,node-name=f-d1,filename=d1.qcow2,discard=unmap -blockdev
driver=qcow2,node-name=d1,file=f-d1,discard=unmap -device
scsi-hd,id=dev-d1,drive=d1,bus=scsi0.0,scsi-id=0,lun=1,vendor=HC,product=Volume,device_id=4242`; QMP
`{"execute":"block_set_io_throttle","arguments":{"id":"dev-d1","bps":0,"bps_rd":0,"bps_wr":0,"iops":200,"iops_rd":0,"iops_wr":0,"iops_size":8192}}`;
in the guest E39's `fio --name=iops --filename=/dev/disk/by-id/scsi-0HC_Volume_4242 --readonly
--rw=randread --bs=8k --direct=1 --ioengine=libaio --iodepth=16 --ramp_time=2 --runtime=5 --time_based
--output-format=json`, read `.jobs[0].read.iops` and `total_ios`, also with `--bs=64k` and `--bs=4k`.

## E92 `block_set_io_throttle` with all values 0 removes the limit

- Result: confirmed; `query-block` then shows `iops` 0 and no `group`/`iops_size`; fio 8k measures 28 564 IOPS again
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E91's machine and guest
- By: experiment
- Status: valid

Repeat: E91 with all six values 0 and no `iops_size`, then `query-block` and fio.

## E93 QEMU's default burst is a one-off of about 36 I/Os at the start

- Result: confirmed; with only `iops` 200 set, 1 s fio runs without ramp read 236 I/Os, a 5 s run 1036 I/Os; per 100 ms: 340 IOPS in the first 144 ms, then 200; E39's rule (ramp 2 s, accept within about 10 %) holds on QEMU
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E91's machine and guest
- By: experiment
- Status: valid

The extra is QEMU's default bucket (`iops`/10) plus the queue depth; `query-block` omits `iops_max`
and `iops_max_length` while they are 0. Repeat: E91's fio without `--ramp_time`, `--runtime=1` and 5,
plus `--write_iops_log=<f> --log_avg_msec=100`.

## E94 The disk limit survives `system_reset`

- Result: confirmed; after `system_reset` `query-block` still shows `iops` 200 / `iops_size` 8192 and fio measures 197 IOPS
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E91's machine and guest
- By: experiment
- Status: valid

Pitfall: after the reset the guest named the disks the other way round (data `sda`, system `sdb`);
always address a disk by `/dev/disk/by-id/scsi-0HC_Volume_<id>` and the system disk by `findmnt /`.
Repeat: E91, then QMP `system_reset`, wait for SSH (about 20 s), `query-block` and fio.

## E95 `device_del` plus re-adding a disk drops its limit

- Result: confirmed; `device_del {"id":"dev-d1"}` gives one `DEVICE_DELETED` and leaves the `-blockdev` nodes; after `device_add` with the same id the guest sees the disk again, `query-block` shows `iops` 0 and fio measures 31 552 IOPS
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E91's machine and guest
- By: experiment
- Status: valid

The limit lives on the device's BlockBackend, not on the node: whoever re-adds a disk (detach/attach,
QEMU restart from vm.json) must apply the limit again. Repeat: E91, then `device_del`, wait for
`DEVICE_DELETED`, `device_add
{"driver":"scsi-hd","id":"dev-d1","drive":"d1","bus":"scsi0.0","scsi-id":0,"lun":1,"vendor":"HC","product":"Volume","device_id":"4242"}`,
`query-block` and fio.

## E96 `query-block` reports the current limits, and a limit can be set before `cont`

- Result: confirmed; the entry with `"qdev":"dev-d1"` has `iops`, `iops_rd`, `iops_wr`, `bps`, `bps_rd`, `bps_wr` under `inserted` always, `iops_size` and `group` only while a limit is set, `*_max` only when non-zero; `block_set_io_throttle` returns `{}` in `prelaunch` (started with `-S`)
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM; E91's machine and guest
- By: experiment
- Status: valid

Only acceptance before `cont` was checked, not a measurement after it. Repeat: E91 and E92 with
`query-block` after each step; the throttle command once more right after start, before `cont`.

## E97 `fstrim` in the guest frees blocks of the qcow2 on the host; the file length stays

- Result: confirmed on btrfs: after writing 1 GiB, `rm` and `fstrim` the data disk drops from 2 102 792 to 5 512 allocated 512-byte blocks (`qemu-img info` "disk size" 1 GiB -> 2.69 MiB) within about 1 s, the apparent size stays 1 076 690 944; on ext4 the same hole punching was shown with qemu-io (512 MiB written -> 264 KiB allocated after discard)
- Checked on: 2026-12-16, QEMU 11.1.4, CachyOS kernel 7.3.8, KVM, host btrfs `/home` (`compress=zstd:3,discard=async`); E91's machine with both qcow2 and file node `discard=unmap`; ext4 inside the guest with qemu-io 10.0.13
- By: experiment
- Status: valid

Measure compaction by allocated blocks (`stat -c '%b'` * 512 or `qemu-img info -U` "disk size"), not by
file length. Pitfalls: `mkfs.ext4` discards the whole device and `mount -o discard` trims on delete, so
use `-E nodiscard` and `-o nodiscard` when `fstrim` should make the difference; `qemu-img info` on a
running VM's image needs `-U`; on compressed btrfs use incompressible data (`/dev/urandom`). Repeat: in
the guest `mkfs.ext4 -E nodiscard <by-id>`, `mount -o nodiscard`, write 1 GiB from `/dev/urandom`,
`sync`, `rm`, `fstrim -v`; on the host `stat -c '%s %b'` and `qemu-img info -U` after each step. For
ext4: `qemu-io --image-opts
driver=qcow2,discard=unmap,file.driver=file,file.filename=t.qcow2,file.discard=unmap -c 'write -P 0x5a 0
512M' -c 'discard 0 512M'` on an ext4 file system, `stat` before and after.

## E98 The dev sudoers rule lets the user run `mount -t cifs` and `umount` below /run/hlab-dev/mnt

- Result: confirmed; `sudo -n /usr/bin/mount -t cifs <options> //host/share /run/hlab-dev/mnt/<dir>` and `sudo -n umount /run/hlab-dev/mnt/<dir>` run without a password; `*` in the rule matches across spaces, so any option list passes
- Checked on: 2026-12-16, CachyOS kernel 7.3.8, sudo 1.9.17p2, cifs-utils 7.9, rule `(root) NOPASSWD: /usr/bin/mount -t cifs * /run/hlab-dev/mnt/*, /usr/bin/umount /run/hlab-dev/mnt/*` written by `scripts/dev-setup.sh`, user in group `hlab-dev`
- By: experiment
- Status: valid

Pitfalls: the order matters, `-t cifs` must come before `-o` (`mount -o ... -t cifs` falls back to the
password rule); always use `sudo -n` so a missing rule fails at once; `sudo -n -l <cmd>` proves nothing
when the user is also in wheel with `(ALL) ALL`; pass the credentials file by absolute path. The rule is
loose (`..` and extra arguments pass sudo), acceptable for a dev-only rule. Repeat: `sudo -n` with
harmless targets, e.g. `sudo -n /usr/bin/mount -t cifs -o guest //127.0.0.1/none /run/hlab-dev/mnt/x`
(runs, mount.cifs complains) against the same with target `/hlab-nonexistent` or with `-o guest` before
`-t cifs` (both answer `a password is required`); likewise `sudo -n /usr/bin/umount
/run/hlab-dev/mnt/x`.

## E99 The user can create mount directories in /run/hlab-dev/mnt

- Result: confirmed; `/run/hlab-dev/mnt` is `0770 root:hlab-dev` (tmpfiles entry), `mkdir` and `rmdir` of a directory there work as the user
- Checked on: 2026-12-16, CachyOS kernel 7.3.8, dev setup from `scripts/dev-setup.sh`, user in group `hlab-dev` in the login session
- By: experiment
- Status: valid

The login session must have the `hlab-dev` group (log in again after dev-setup). Repeat: `stat -c '%a
%U:%G' /run/hlab-dev/mnt`, `mkdir /run/hlab-dev/mnt/probe && rmdir /run/hlab-dev/mnt/probe`.

## E100 mount.cifs resolves the storage box name through the host resolver

- Result: confirmed; `u100000.storagebox.hetzner.internal` and the subaccount name resolve to 198.19.1.20 via `getent ahostsv4`, port 445 is open, and mount.cifs passes `ip=198.19.1.20` to the kernel
- Checked on: 2026-12-16, CachyOS kernel 7.3.8, cifs-utils 7.9, dev service `hlabd-dev` with its resolver link (`~hetzner.internal` on 198.19.0.1), a storage box with `samba_enabled` and a subaccount created through the API
- By: experiment
- Status: valid

Kernel-side re-resolution on reconnect (dns_resolver upcall via /etc/resolv.conf, which points at the
stub) was not exercised. Repeat: create a box with Samba access, then `resolvectl status`, `getent
ahostsv4 u<n>.storagebox.hetzner.internal`, and `sudo -n /usr/bin/mount -t cifs -v -o
credentials=<abs path>,uid=$(id -u),gid=$(id -g) //u<n>.storagebox.hetzner.internal/backup
/run/hlab-dev/mnt/x`; the printed options show `ip=`.

## E101 A kernel CIFS mount of a storage box negotiates SMB 3.1.1 and is read/writable by the user

- Result: not verified; both mounts failed with `mount error(19): No such device` because the running kernel 7.3.8 had no installed modules after a kernel package update (only 7.3.9 and the LTS kernel), so `cifs` could not load before a reboot; instead smbclient negotiated `SMB3_11` (server minimum SMB2_10, so the kernel default `vers=default` fits) and a 1 MiB file round-tripped with identical SHA-256 on the main share and the subaccount share; uid/gid ownership on a kernel mount is unchecked
- Checked on: 2026-12-16, CachyOS kernel 7.3.8 (modules of 7.3.9 installed, not rebooted), cifs-utils 7.9, smbclient 4.25.3, dev service `hlabd-dev`, storage box `bx11` in `fsn1` with a subaccount
- By: experiment
- Status: unverified

A test should check `/proc/filesystems` for `cifs` (or that `/usr/lib/modules/$(uname -r)` exists) and
fail with "reboot after a kernel update" instead of a bare ENODEV. The credentials file format
`username=...` / `password=...` works for smbclient (`-A`) and mount.cifs (`credentials=`). smbclient's
warnings about a missing smb.conf are harmless. Repeat after a reboot, with only the dev sudoers rule:
create a project and a storage box with Samba access and a subaccount through the dev service, write a
credentials file per account, `mkdir` two directories under /run/hlab-dev/mnt, mount
`//u<n>.storagebox.hetzner.internal/backup` and `//u<n>-sub1.storagebox.hetzner.internal/u<n>-sub1`
with `sudo -n /usr/bin/mount -t cifs -o credentials=<abs path>,uid=$(id -u),gid=$(id -g) <share>
<dir>`, write a 1 MiB random file into each, read it back and compare SHA-256, check `grep cifs
/proc/mounts` for `vers=3.1.1` and your uid/gid and `ls -ln` for your uid as owner, `sudo -n umount`
both, then delete the box and the project. Any mount error other than ENODEV, or another owner,
refutes the claim.

## E102 Wails v3.1.0 server mode serves the tray's frontend and bound services on a loopback port

- Result: confirmed with limits; `go build -tags e2e,server ./cmd/hlab-tray` builds unchanged and serves `ui.Dist`, `/wails/runtime.js`, `/wails/custom.js` and `/health`; host and port come from `Options.Server` or `WAILS_SERVER_HOST`/`WAILS_SERVER_PORT` (the variables win); port 0 becomes 8080 and the bound port cannot be read, so the harness picks a free port; the default host is `localhost`, so set `127.0.0.1`; a port in use makes `Run` fail; `TrayTest.Click("Quit")` ends the process in about 0.4 s
- Checked on: 2026-12-16, Arch/CachyOS, Wails v3.1.0, Linux only (the Windows server build compiles, never started)
- By: experiment
- Status: valid

Repeat: build with `-tags e2e,server`, start with `WAILS_SERVER_HOST=127.0.0.1 WAILS_SERVER_PORT=<free>`,
`curl` the paths above for 200. The host guard answers 403 for a Host header that is not localhost, an
IP literal, the bind host or a `WebSocketOriginPatterns` entry (`wails.localhost`, `127.0.0.1.` refused);
`/wails/runtime` takes POST only (GET 405) and refuses a foreign Origin or `Sec-Fetch-Site: cross-site`.

## E103 In Wails server mode calls and events reach Playwright's Chromium, and ApplicationStarted never fires

- Result: confirmed with pitfalls; `Call.ByName` reaches `bridge.Cloud`, `bridge.Service`, `bridge.Logs` and `main.TrayTest`; `app.Event.Emit` arrives over the `/wails/events` WebSocket that `custom.js` opens; every import of `/wails/runtime.js` opens another events WebSocket, so a test helper importing it makes the app receive each event twice (posting `{object:0, method:0, args:{"call-id":id, methodName:fqn, args}}` as JSON to `/wails/runtime` avoids that); `events.Common.ApplicationStarted` never fires in server mode, so a start hooked on it never runs (`ServiceStartup` does run); window, tray, menu and `Dialog.Error` calls are no-ops, `Dialog.OpenFile` returns "file dialogs not available in server mode", single instance does nothing; page and WebSocket Origin are `http://127.0.0.1:<port>`, which coder/websocket v1.8.15 matches only with the pattern `127.0.0.1:<port>` (or `127.0.0.1:*`), not bare `127.0.0.1`
- Checked on: 2026-12-16, Arch/CachyOS, Wails v3.1.0, @playwright/test 1.65.1 Chromium, coder/websocket v1.8.15
- By: experiment
- Status: valid

Repeat: in the server build open the page in Playwright, count deliveries of one `Emit` with and without
an extra `import('/wails/runtime.js')`; check the tray's cloud status leaves "Checking" only when the
cloud poller is started outside `ApplicationStarted`; open a WebSocket to the console proxy from the page
and expect 101 with the pattern `127.0.0.1:<port>` and 403 without it.

## E104 A test reads the tray's StatusNotifierItem and dbusmenu from Go on the session bus

- Result: confirmed; `org.kde.StatusNotifierWatcher.RegisteredStatusNotifierItems` lists the item under the tray's unique bus name (match by `GetConnectionUnixProcessID`); `ToolTip` is `(sa(iiay)ss)` with the tooltip text in the 4th field and the label as title; `IconPixmap` is `a(iiay)` ARGB; `Id` and `Title` are the label, which defaults to "Wails" and `Id` is fixed at creation, so `SetLabel` comes before `app.Run`; dbusmenu `GetLayout(0, -1, [])` gives the labels; after `SetTooltip`/`SetIcon` return, the properties already hold the new value
- Checked on: 2026-12-16, KDE Plasma/KWin 6.8.4 Wayland, GTK 4.24.2, godbus v5.2.4, Wails v3.1.0
- By: experiment
- Status: valid

Repeat: run a Wails program with a system tray, read the properties above with godbus, change tooltip
and icon and read again.

## E105 Wails v3.1.0 tray on Linux: frozen menu after Update, PNG only, tooltip not refreshed by Plasma

- Result: confirmed; after `menu.Update()` the items move to a GTK menu and later `SetLabel`/`SetEnabled`/`SetHidden` no longer reach dbusmenu, while `systray.SetMenu(menu)` keeps it current; `SetIcon` accepts PNG only (ICO fails "not a PNG file"), and if the first icon before `Run` is not PNG a later `SetIcon` crashes with a nil pointer in godbus `prop.set`; Wails never emits `NewToolTip` and plasmashell re-reads properties only after `NewIcon`, so a tooltip-only change stays stale on screen unless `SetIcon` follows; `SetDarkModeIcon` equals `SetIcon` on Linux; the PNG is sent at its own size, unscaled
- Checked on: 2026-12-16, KDE Plasma 6.8.4 Wayland, Wails v3.1.0
- By: experiment and source reading
- Status: valid

Repeat: change a menu item's label after `menu.Update()` and read `GetLayout`; call `SetIcon` with an
ICO; change only the tooltip and watch plasmashell's `GetAll` calls with `busctl monitor`.

## E106 A non-root test finds a window by title under KWin 6.8 Wayland through a KWin script

- Result: confirmed; `org.kde.kwin.Scripting.loadScript(<absolute path>, <unique name>)`, then `/Scripting/Script<id>` `org.kde.kwin.Script.run`; the script reads `workspace.windowList()` (caption, pid, minimized, active, demandsAttention) and `workspace.activeWindow` and returns them with `callDBus` to an object the test exports; a relative path fails "Could not open"; unload the script and delete its file after each call; a hidden window is not listed, a minimized one is listed with `minimized: true`; `qdbus6`/`org.kde.KWin` methods cannot (they need a click or a window ID)
- Checked on: 2026-12-16, KWin 6.8.4 Wayland
- By: experiment
- Status: valid

Repeat: load such a script while a known window is shown, hidden and minimized, and compare the lists.

## E107 Activate and "Open HLab" raise the tray window under KWin only after a Hide

- Result: confirmed with a workaround; from hidden, SNI `Activate` and dbusmenu `Event(id, "clicked", ...)` show the window and make it active; a window already shown behind another only gets `demandsAttention` (focus-stealing prevention, Wails sends no xdg-activation token), and a minimized one stays minimized; calling `Hide()` before `Show(); Restore(); Focus()` when the window is visible but not focused makes it active in every case, with no delay
- Checked on: 2026-12-16, KWin 6.8.4 Wayland, Wails v3.1.0
- By: experiment
- Status: valid

Repeat: with the KWin script of E106 read `active` of the window after Activate from hidden, from behind
another window and from minimized, with and without the Hide first.

## E108 The tray window's Wayland app_id and icon under GTK4

- Result: from source reading, not run on Plasma; the `app_id` is `g_get_prgname()`, set only by `Options.Linux.ProgramName` or `Options.Linux.ApplicationID`, otherwise the executable name `hlab-tray`; `Options.Name` and the UniqueID do not set it; under the default GTK4 build `Options.Icon` and the window icon are no-ops, so Plasma shows the HLab icon only through a `.desktop` file named after the `app_id` with `Icon=`
- Checked on: 2026-12-16, Wails v3.1.0 source
- By: source reading
- Status: superseded (E119: under GTK4 the app_id is the GtkApplication id from `ApplicationID`, otherwise `org.wails.<name>`)

Repeat: start the tray without a `.desktop` file and look at the task manager entry, then install a
`.desktop` file named `<app_id>.desktop` and look again.

Machine for E109 to E113: CachyOS, kernel 7.3.9, QEMU 11.1.4 with nested
KVM, no sudo on the host. Guest: official Arch cloud image
(`images/latest/Arch-Linux-x86_64-cloudimg.qcow2`, kernel 7.3.8, pacman 7.1.0,
systemd 262.2) on a qcow2 overlay, seeded by cloud-init from a FAT image
labelled CIDATA (`mkfs.fat -C -n CIDATA seed.img 2048; mcopy -i seed.img
user-data meta-data ::/`; no ISO tool needed), users `t` (sudo, not in hlab),
`u` (in hlab), `o` (neither). Boot: `qemu-system-x86_64 -machine q35,accel=kvm
-cpu host -smp 8 -m 8192 -display none -drive file=overlay.qcow2,if=virtio
-drive file=seed.img,if=virtio,format=raw,readonly=on -netdev
user,id=n0,hostfwd=tcp:127.0.0.1:2222-:22 -device virtio-net-pci,netdev=n0
-serial file:serial.log`; wait for a runcmd marker on ttyS0, then SSH. hlab
binaries built with `-X internal/profile.Name=release` (the `bin/` of
`task build` is the dev profile) and packed with `makepkg -f --nodeps`.

## E109 The Arch cloud image boots under SeaBIOS

- Result: confirmed; GRUB, no `/sys/firmware/efi`, cloud-init done after about 68 s; OVMF is not needed
- Checked on: 2026-12-16, QEMU 11.1.4
- By: experiment
- Status: valid

Repeat: boot the image with the line above and no `-bios`/pflash drive, watch `serial.log`.

## E110 `pacman -U` of a local package needs `pacman -Syu` first on a fresh image

- Result: confirmed with a precondition; a plain `pacman -U` fails with a 404 on a package signature because the image's sync DB is older than the mirror; after `pacman -Syu --noconfirm` (2 s) it installs 150 dependencies (qemu-system-x86, qemu-img, gtk4, webkitgtk-6.0, libx11, polkit; 223 MiB download, 979 MiB installed) in about 35 s
- Checked on: 2026-12-16, Arch cloud image of 2026-12-15
- By: experiment
- Status: valid

Repeat: build a dummy package `arch=(any)` with those `depends`, copy it into the fresh VM, `sudo pacman -U --noconfirm` it, then again after `sudo pacman -Syu --noconfirm`.

## E111 The release-profile cloud starts inside the Arch test VM with nested KVM

- Result: confirmed; first start 5 min 23 s (appliance download 67 s, boot to agent 4 min 15 s, about 1.7 times the host), later starts about 2.5 min, stops 11 to 13 s; peak guest memory 1.4 GiB, `/` 3.4 GiB used; the image's systemd-resolved gives DNS mode `resolved` with no setup; `hlab cloud start` and `systemctl start` block until ready and hlabd extends the start timeout; suggested VM 4 GiB RAM (6 to 8 with servers), 20 GiB overlay, deadlines boot 3 min, install 3 min, first start 10 min, later start 5 min, stop 1 min
- Checked on: 2026-12-16, hlab at 72c83a7
- By: experiment
- Status: valid

Repeat: install the package, `usermod -aG hlab u`, as `u` run `hlab cloud start`, time it from the log, then `resolvectl query api.hetzner.internal` and a `curl` to the API with a token.

## E112 Over SSH the polkit rule admits group members and refuses others at once

- Result: confirmed; a member starts and stops `hlabd.service` with `hlab cloud start`, `systemctl --no-ask-password` and busctl `StartUnit`/`StopUnit` (other verbs and units denied); a non-member gets `org.freedesktop.DBus.Error.InteractiveAuthorizationRequired` within 30 to 130 ms in every variant, never `AccessDenied` and no hang; `sudo hlab cloud start` and `stop` work for a sudo user outside the group
- Checked on: 2026-12-16, polkit 128, systemd 262.2
- By: experiment
- Status: valid

Repeat: with the E57 rule installed, call the variants above over SSH as `u`, `o` and `t`; test a denied verb while the unit runs (`systemctl kill` on an inactive unit fails before polkit).

## E113 What stays after `pacman -R` and removing the three folders

- Result: with only `systemctl stop` in `pre_remove`, these remain: the trust anchor `/etc/ca-certificates/trust-source/anchors/hlab-ca.crt` and its generated copies (removing the anchor and `update-ca-trust` clears all), an empty `/run/hlab`, and the tray's `~/.cache/hlab-tray` and `~/.local/share/hlab-tray` written by WebKitGTK; nothing in the pacman cache, no resolv.conf backup, no unit state, no polkit state, no link, route, nftables table or QEMU process; the name appears only in the pacman log, the journal and the kept group in `/etc/group`
- Checked on: 2026-12-16, hlab at 72c83a7
- By: experiment
- Status: valid

Repeat: with the cloud running, CA trusted and the tray run once, `pacman -R hlab`, `rm -rf /etc/hlab /var/lib/hlab /var/log/hlab`, then `find / \( -path /proc -o -path /sys \) -prune -o -iname '*hlab*' -print`.

## E114 How long a daily backup holds a running server on Linux

- Result: `create_image` type backup of a running server takes 5 to 6 s for cpx02 (20 GB) and 14 to 16 s for cpx42 (320 GB) on an idle machine; with busy servers and host disk writes up to 13.5 s and 34 s; four backups started together (as the daily job does) took 17.5 s and 32 s; a powered-off server takes 1 to 2 s. The time is the QEMU `blockdev-backup` full copy (`internal/platform/qemu/blockjob.go`) and grows with disk size (about 1 s per 30 GB) and written data (about 1 to 1.5 s per GB); the server disk capacity check limits a 512 GB host to one cpx42 plus three cpx02
- Checked on: 2026-12-16, hlab at e9b1ef1, Linux dev cloud `hlabd-dev`
- By: experiment
- Status: valid

Repeat: project and token via `bin/hlab`; create a server of the type, `enable_backup`, wait until its qcow2 under `/var/lib/hlab-dev/data/disks/` stops growing, then time `POST /v1/servers/{id}/actions/create_image` `{"type":"backup"}` until the action leaves `running`; load with guests looping `dd ... oflag=direct` and host `dd` loops; delete servers, project and token afterwards.

## E115 Restart-VM hangs when it meets a guest's own reboot

- Result: `Restart-VM -Force` sent about 45 to 110 ms after a guest-initiated reset began (event 18514) resets the VM (18512, then 18601) but never returns and fails after 300 s with VirtualizationException `OperationFailed`; sent at 0 to 30 ms it fails at once with `InvalidState`, at 120 ms it succeeds in 0.23 s; `Get-VM` State stays `Running` throughout, only `Msvm_ComputerSystem.EnabledState` shows 4 for 70 to 140 ms; reproduced 4 of 4. Killing the PowerShell process that hangs is clean: the VM is Running and reset, the next `Restart-VM` returns in 0.24 s. `Restart-VM -AsJob` does not hang but ends with a spurious ObjectDisposedException
- Checked on: 2026-12-17, Hyper-V on 10.0.26300, Windows PowerShell 5.1.26100, Debian 13 Gen 2 guest with Secure Boot
- By: experiment
- Status: valid

Repeat: test VM in the dev cloud; trigger the guest reboot with `Msvm_ShutdownComponent.InitiateReboot` (what `hcloud server reboot` does), watch `Msvm_ComputerSystem.TimeOfLastStateChange` and send `Restart-VM -VM $vm -Force` 0 to 120 ms after it changes; read events 18512/18514/18601 of Hyper-V-Worker for the VM ID.

## E116 A CIM reset with retry and a boot-time check survives the guest-reboot race

- Result: `Msvm_ComputerSystem.RequestStateChange(RequestedState=11)` never hangs in the race: 32775 (invalid state) after 0.03 s at 0 to 30 ms, a retry 300 ms later returns 4096; at 45 to 90 ms it returns 4096 and the job ends JobState 7, ErrorCode 0 after about 0.2 s. On Off it returns 32775, but on Saved and Paused it returns 4096 and resets the VM (saved state lost), so the caller checks `State -eq Running` first; `Restart-VM -Force` on Off, Saved and Paused fails with `InvalidState` within 0.07 s. `now - (Get-VM).Uptime` read after the job matches the 18512 time within 3 ms and proves a reset after a given moment (`OnTimeInMilliseconds` gives the same). Script "require Running, RequestStateChange(11), retry 32775 every 200 ms up to about 10 s, poll a 4096 job up to about 30 s, success if JobState 7 or the boot time is after the start" succeeded 4 of 4 in the race in 0.16 to 0.46 s
- Checked on: 2026-12-17, Hyper-V on 10.0.26300, member of Hyper-V Administrators, not elevated
- By: experiment
- Status: valid

Repeat: as E115, with the script above instead of `Restart-VM`; for the states, `Stop-VM`, `Save-VM`, `Suspend-VM` the test VM and call both.

## E117 sshd closes its listening sockets on every reload

- Result: on the storage VM (OpenSSH 10.0p2 Debian-7+deb13u4) every `systemctl reload-or-restart ssh.service` logs "Received SIGHUP; restarting.", closes the listeners and re-executes: new connections on ports 22 and 23 are refused for 5 to 15 ms (median about 9 ms), 20 of 20 reloads; creating a box or switching its SSH on or off (which rewrites `sshd_config`) gave 2 to 3 refused per change at about 300 connects per second, a password reset (same apply, no config change) gave none, so box addresses and the port 23 filter are not the cause. No OpenSSH option or signal reloads without closing listeners. Debian 13's `ssh.socket` (Accept=no) breaks on reload ("Cannot bind any address"); `Accept=yes` (per-connection `sshd -i`) works with all features used (Match LocalPort, AllowUsers, ChrootDirectory, internal-sftp, AuthorizedKeysCommand, PAM) but needs `TriggerLimitIntervalSec=0`, `PollLimitIntervalSec=0`, a higher `MaxConnections`, costs about 40 ms per login and loses MaxStartups and the per-source penalties; dropping SYNs in nftables during the reload avoids refusals but adds 1 s
- Checked on: 2026-12-17, hlab dev service on Windows, storage VM and a debian-13 dev server
- By: experiment
- Status: valid

Repeat: two boxes; from WSL2 loop TCP connects to box A on 22 and 23 while creating box B and toggling its `ssh_enabled`; count ECONNREFUSED; `journalctl -u ssh` on the storage VM.

## E118 Group membership changes sshd access without a reload

- Result: with a static `sshd_config` using `AllowGroups` and `Match Group` instead of user lists, adding or removing a user with `gpasswd` changes port 23 access (allow, and the read-only forced command) on the next connection without any reload; port 22 is unaffected, open sessions continue
- Checked on: 2026-12-17, debian-13 dev server with OpenSSH 10.0p2 Debian-7+deb13u4
- By: experiment
- Status: valid

Repeat: `sshd_config` with `Match LocalPort 23` and `Match Group hlab-ssh`; `gpasswd -a`/`-d` a test user and connect on port 23 after each change.

Machine for E119 to E129: CachyOS, Plasma 6.8.4 Wayland, GTK 4.24.2, WebKitGTK 6.0 2.54.5, Wails v3.1.0 probes, QEMU 11.1.4 with KVM; noVNC 1.7.0 read from `ui/frontend/node_modules/@novnc/novnc`.

## E119 Wails `LinuxOptions.ApplicationID` sets the Wayland app_id of every window

- Result: confirmed; with `ApplicationID=com.webcodingcat.hlab-tray` every WebviewWindow sends `set_app_id("com.webcodingcat.hlab-tray")`; with `ProgramName` alone it stays `org.wails.<name>`; ids need two dot-separated elements of `A-Za-z0-9_-`, not starting with a digit; an invalid id falls back to `org.wails.<name>` with a logged error
- Checked on: 2026-12-17, Wails v3.1.0, GTK 4.24.2
- By: experiment
- Status: valid

Repeat: build a probe with two windows and `ApplicationID` set, run it with `WAYLAND_DEBUG=1`, grep `set_app_id`.

## E120 `ProgramName` keeps the WebKitGTK data and cache folders

- Result: confirmed; with `ApplicationID` alone the folders move to `~/.local/share/<id>` and `~/.cache/<id>`; with `ProgramName: "hlab-tray"` set too they stay `~/.local/share/hlab-tray` and `~/.cache/hlab-tray`
- Checked on: 2026-12-17, Wails v3.1.0
- By: experiment
- Status: valid

Repeat: run the probe with and without `ProgramName`, list the new folders under `~/.local/share` and `~/.cache`.

## E121 The same app id twice causes no hand-over; only the SingleInstance UniqueID does

- Result: confirmed; Wails creates the GtkApplication `G_APPLICATION_NON_UNIQUE`, so two processes with the same id (or a `.dev` id) run side by side; only the same UniqueID makes the second exit; the tray's StatusNotifierItem does not depend on the app id
- Checked on: 2026-12-17, Wails v3.1.0
- By: experiment
- Status: valid

Repeat: start two probes with the same id and different UniqueIDs, then with the same UniqueID; check which keep running.

## E122 A KWin script reads `desktopFileName`, which equals the app_id

- Result: confirmed; the E106 script reads `desktopFileName` and `resourceClass`, both equal the app_id; KWin sets it even when no such .desktop file exists, and the shown icon is not readable; that `Icon=` of `<app_id>.desktop` gives the title bar icon was not seen (screen locked), only read in KWin's source
- Checked on: 2026-12-17, KWin 6.8.4
- By: experiment (icon: source reading)
- Status: valid

Repeat: E106's script printing `desktopFileName`; for the icon, in an unlocked session install a test `<id>.desktop` with a distinct `Icon=` and look at the title bar.

## E123 Wails `Clipboard.Text()` reads the desktop clipboard

- Result: from source; Linux wraps `gdk_clipboard_read_text_async` and under Wayland sees the clipboard only while a window has keyboard focus (not observed: the session was locked); always returns ok=true, so a failed read is ""; Windows uses the Win32 clipboard without focus or prompt; in server mode (Linux e2e build) it does nothing
- Checked on: 2026-12-17, Wails v3.1.0
- By: source reading, server mode by experiment
- Status: unverified

Repeat: in an unlocked Plasma Wayland session copy text in another app, focus a probe window and call `app.Clipboard.Text()`.

## E124 `navigator.clipboard.readText()` fails in the Wails webviews

- Result: confirmed for WebKitGTK (Wails leaves `javascript-can-access-clipboard` off; NotAllowedError, no popup); for WebView2 from source, Wails answers PermissionRequested with Default, which shows a prompt
- Checked on: 2026-12-17, WebKitGTK 6.0 2.54.5
- By: experiment (WebView2: source reading)
- Status: valid

Repeat: call `navigator.clipboard.readText()` from a probe page after a click.

## E125 Playwright Chromium feeds `navigator.clipboard` after `grantPermissions`

- Result: confirmed; with `grantPermissions(['clipboard-read','clipboard-write'], {origin})` the page reads what the test wrote; the clipboard is the browser's, it cannot reach Go in server mode
- Checked on: 2026-12-17, Playwright headless Chromium
- By: experiment
- Status: valid

Repeat: a Playwright test writes the clipboard and the page reads it, with and without the grant.

## E126 QEMU's VNC drops key events beyond a backlog of about 341

- Result: confirmed; sending as fast as possible lost text silently (about 113 of 299 characters arrived, Enter lost, a dropped Shift release leaves Shift held); `key-delay-ms` defaults to 10 ms per event and the queue of 1024 entries (3 per event) is shared by all VNC clients
- Checked on: 2026-12-17, QEMU 11.1.4, PS/2 keyboard, `-vnc unix:`
- By: experiment
- Status: valid

Repeat: send 299 printable US-ASCII characters as QEMU Extended Key Events without delay to a Debian 13 guest reading tty1 with `cat` into a file; compare over SSH.

## E127 11 ms after every key event delivers a pasted text whole

- Result: confirmed; 11 ms after each press and release (Shift included) delivered 299 characters in 10.5 s, three of three runs; 10 ms per character lost 50 characters; 12 ms per event is the proposed value
- Checked on: 2026-12-17, QEMU 11.1.4
- By: experiment
- Status: valid

Repeat: as E126 with a delay after each key event.

## E128 QEMU adds no Shift; noVNC's LED-state encoding turns off QEMU's CapsLock fix

- Result: confirmed; with plain KeyEvents and with Extended Key Events the client must send Shift itself (`!` arrives as `1` otherwise); noVNC 1.7.0 announces the LED-state encoding (-261), so with CapsLock on in the guest pasted letters arrive in the wrong case unless the client toggles CapsLock (noVNC's `_remoteCapsLock`)
- Checked on: 2026-12-17, QEMU 11.1.4, noVNC 1.7.0
- By: experiment
- Status: valid

Repeat: as E127 with keysym-only events, and with CapsLock on in the guest, with and without -261.

## E129 noVNC `sendKey` takes the scan code from `code` and does not throttle

- Result: from source; with the QEMU extended key encoding negotiated `sendKey(keysym, code)` sends the US-position scan code of `code` (`KeyZ` 0x2C, `ShiftLeft` 0x2A) whatever the host layout; otherwise a plain KeyEvent; no queue or throttle; after disconnect or in viewOnly it does nothing and does not throw
- Checked on: 2026-12-17, noVNC 1.7.0
- By: source reading
- Status: valid

Repeat: read `core/rfb.js` `sendKey` and `core/input/xtscancodes.js`.

## E130 `pacman -Syu` on the Arch cloud image can remove the running kernel's modules

- Result: confirmed; when `-Syu` upgrades `linux`, `/usr/lib/modules/$(uname -r)` is gone and the bridge module cannot load ("create bridge hlab: operation not supported") until the VM reboots; with a reboot after such an upgrade the package rows pass (about 20 min)
- Checked on: 2026-12-17, Arch cloud image of 2026-12-15
- By: experiment (TestPackage at the close of phase F2)
- Status: valid

Repeat: after `pacman -Syu` in the image, check whether `/usr/lib/modules/$(uname -r)` exists and `ip link add b0 type bridge` works.

## E131 OpenTofu does not keep an output fed by a data source that waits for the apply

- Result: confirmed; `data hcloud_load_balancer_type` named from a load balancer resource is read after the apply, and OpenTofu 1.13.11 leaves the output built from it out of the state (`Output "type_id" not found`); the value is in `tofu show -json`
- Checked on: 2026-12-17, OpenTofu 1.13.11
- By: experiment (TestE2E/CLI-02/load_balancers)
- Status: valid

Repeat: apply the CLI-02 load balancer configuration, then `tofu output -raw type_id` and `tofu show -json`.

## E132 The tray does not compile against GTK 4.8 (Debian 12)

- Result: refuted that Wails v3.1.0 builds against GTK 4.8: `cmd/hlab-tray` fails on Debian 12 (GTK 4.8.3, WebKitGTK 2.50.6) with "unknown type name 'GtkFileDialog'" and missing `gdk_monitor_get_scale` (since 4.14) and `gtk_css_provider_load_from_string` (since 4.12); the minimum is GTK 4.14 and the `.deb` is built on Debian 13
- Checked on: 2026-12-18, Debian 12 cloud image, Go 1.27.4 from go.dev, Wails v3.1.0
- By: experiment
- Status: valid

Repeat: in a Debian 12 VM install `libgtk-4-dev libwebkitgtk-6.0-dev` and Go from go.dev, then `GOTOOLCHAIN=local go build ./cmd/hlab-tray`.

## E133 Ubuntu 26.04 lets the web view's sandbox run without a profile of ours

- Result: confirmed; `kernel.apparmor_restrict_unprivileged_userns` is 1, but Ubuntu ships and enforces the profiles `bwrap` and `unpriv_bwrap`, under which the WebKitGTK 6.0 web process of a program outside the archive starts (a minimal GTK4/WebKitGTK program at `/usr/bin` and `/usr/local/bin`, and `hlab-tray` from a test `.deb`); no userns denial in `dmesg`; Debian 13 has no such restriction
- Checked on: 2026-12-18, Ubuntu 26.04.1 and Debian 13 cloud images
- By: experiment
- Status: valid

Repeat: as a normal user `dbus-run-session -- xvfb-run -a <program that loads a page in a WebKitGTK 6.0 view>`, then read `/proc/<pid>/attr/current` of `WebKitWebProcess` and `dmesg`.

## E134 KVM works one level deeper in the Debian and Ubuntu test VMs

- Result: confirmed; `/dev/kvm` exists in the Debian 13 and Ubuntu 26.04 cloud-image VMs on the development machine (`kvm_amd nested=1`), and a QEMU with `-accel kvm` started there boots a kernel ("Hypervisor detected: KVM"); the Debian cloud kernel has nf_tables, nft_meta_bridge, bridge, tun, vhost_net and kvm; `modinfo` is in `/usr/sbin` only
- Checked on: 2026-12-18, QEMU 11.1.4 on the host, Debian 13 and Ubuntu 26.04.1 cloud images
- By: experiment
- Status: valid

Repeat: in the VM `sudo qemu-system-x86_64 -accel kvm -cpu host -m 512 -kernel /boot/vmlinuz-* -initrd /boot/initrd.img-* -append console=ttyS0 -nographic`.

## E135 Dependencies of the `.deb` and a tray built on Debian 13

- Result: confirmed with changes; the names `qemu-system-x86` (epoch 1), `qemu-utils`, `libgtk-4-1`, `libwebkitgtk-6.0-4`, `polkitd` exist on Debian 13 and Ubuntu 26.04; a tray built on Debian 13 needs only GLIBC_2.34, and `dpkg-shlibdeps` gives `libc6 (>= 2.34), libglib2.0-0t64 (>= 2.74.0), libgtk-4-1 (>= 4.13.8), libjavascriptcoregtk-6.0-1, libsoup-3.0-0, libwebkitgtk-6.0-4 (>= 2.39.91), libx11-6`; a `.deb` with these installs with `apt-get install ./x.deb` on Ubuntu 26.04 and the tray starts; on Debian 12 `apt` refuses and names QEMU, GTK and glib; the cloud images have `systemd-sysusers`, `systemd-tmpfiles`, `update-ca-certificates` (with `--fresh`), polkitd with JavaScript rules and systemd-resolved, but no NetworkManager, and Debian 13 no `nftables` package (hlab uses netlink and needs none); `dpkg-shlibdeps` needs a `debian/control` with `Source:` and `Package:` in the working folder
- Checked on: 2026-12-18, Debian 12, Debian 13 and Ubuntu 26.04.1 cloud images
- By: experiment
- Status: valid

Repeat: `apt-cache policy <names>`; build the tray on Debian 13, `objdump -T hlab-tray | grep -o 'GLIBC_[0-9.]*' | sort -uV`, `dpkg-shlibdeps -O usr/bin/hlab-tray`, install the `.deb` on Ubuntu 26.04 and run `ldd`.

## E136 Order of the maintainer scripts of a `.deb`

- Result: confirmed; remove runs `prerm remove` then `postrm remove` and keeps other files (state `rc`), purge after remove runs only `postrm purge`, a direct purge runs all three, an upgrade runs old `prerm upgrade`, new `preinst upgrade`, old `postrm upgrade`, new `postinst configure <old version>`; a failing `prerm` aborts the removal (apt exits 100, `postinst abort-remove`, the package stays installed), unlike pacman
- Checked on: 2026-12-18, Debian 13, a package built with `dpkg-deb --build --root-owner-group` whose scripts log their arguments
- By: experiment
- Status: valid

Repeat: build a package whose four scripts append `$0 $*` to a log, then install, upgrade, remove, purge and purge directly.

## E137 The `.deb` builds rootless in a `debian:13` container under podman

- Result: confirmed; `podman run --rm` of `docker.io/library/debian:13` with the repository mounted read-only and the host Go module and build caches mounted builds the four release binaries (tray with cgo), `dpkg-shlibdeps -O` and `dpkg-deb --build --root-owner-group`; all output on the host belongs to the host user, entries in the `.deb` are root/root; needs `GOFLAGS=-buildvcs=false` (no git in the image), `GOTOOLCHAIN=local`, and a throwaway `debian/control` (Source and Package paragraphs) in a temp folder for `dpkg-shlibdeps`; a module cache made in the container is read-only (`chmod -R u+w` before deleting); times: 126 s first run with host caches, 83 s repeated, 146 s with empty caches; xz compression takes 14-16 s, `-Zzstd` 0.24 s (45 instead of 40 MB, install of zstd packages not checked)
- Checked on: 2026-12-18, CachyOS, podman 6.2.1 rootless, Go 1.27.4 from go.dev
- By: experiment
- Status: valid

Repeat: run the container with `-v $REPO:/src:ro -v $HOME/go/pkg/mod:/gomod -v $HOME/.cache/go-build:/gocache`, apt install `libgtk-4-dev libwebkitgtk-6.0-dev dpkg-dev gcc libc6-dev pkg-config ca-certificates`, unpack Go, build, run the two dpkg tools, check ownership with `stat` and `dpkg-deb -c`.

## E138 Dependencies `dpkg-shlibdeps` finds for the hlab binaries

- Result: `libc6 (>= 2.34), libglib2.0-0t64 (>= 2.74.0), libgtk-4-1 (>= 4.13.8), libjavascriptcoregtk-6.0-1, libsoup-3.0-0 (>= 2.4.0), libwebkitgtk-6.0-4 (>= 2.39.91), libx11-6`; the GTK and WebKitGTK minima are looser than SPEC's (>= 4.14, >= 2.40), so in a merged Depends the SPEC entries replace those two
- Checked on: 2026-12-18, Debian 13 container as in E137
- By: experiment
- Status: valid

Repeat: as E137, print the `shlibs:Depends=` line of `dpkg-shlibdeps -O`.

## E139 A prepared build image saves about a minute per `.deb` build

- Result: confirmed; a Containerfile `FROM docker.io/library/debian:13` with the apt packages and `ADD go<version>.linux-amd64.tar.gz /usr/local/` builds in 97 s (1.55 GB), rebuilds from cache in 9 s; `podman image exists localhost/hlab-debbuild:go<version>` answers in 0.04 s; a build in it takes 20-21 s against 83 s in plain `debian:13`
- Checked on: 2026-12-18, as E137
- By: experiment
- Status: valid

Repeat: `podman build -t localhost/hlab-debbuild:go1.27.4` from such a Containerfile, time a build run in it and in plain `debian:13`.

## E140 `scripts/ci-arch-package.sh` in `archlinux:base-devel` under rootless podman

- Result: confirmed with a pitfall; the plain `podman run -v $COPY:/w` builds the package in 119 s, but the script's `chown -R builder:` hands the workspace to host uid 100999 (repair: `podman unshare chown -R 0:0 <dir>`); with `--userns=keep-id --user 0 --passwd=false` every file stays with the host user (60 s); without `--passwd=false` builder gets uid 1001 and ownership breaks again; the `:uid=1000,gid=1000` form of keep-id was not tried; the script rebuilds the frontend with npm in the container
- Checked on: 2026-12-18, as E137
- By: experiment
- Status: valid

Repeat: on a `git clone --local` copy run `podman run --rm --userns=keep-id --user 0 --passwd=false -v $COPY:/w -w /w docker.io/library/archlinux:base-devel scripts/ci-arch-package.sh 1.2.0` and check ownership with `stat`.

## E141 Debian 13 and Ubuntu 26.04 cloud images boot with the test/archpkg method

- Result: confirmed; SeaBIOS, cidata seed from internal/cidata, user-mode network and SSH unchanged; 8 GB, 4 CPUs; Debian cloud-init done after 11 s, Ubuntu 26.04.1 ready marker after 23 s; user `t` gets password-less sudo only via `/etc/sudoers.d/90-cloud-init-users`, `u` none, no default user; Ubuntu reports cloud-init "degraded done" (cannot rename the NIC to eth0, network works), so `cloud-init status --wait` exits 2 and the harness waits for the serial marker instead; Ubuntu's SHA256SUMS `*name` lines are parsed by the archpkg parser; Ubuntu 26.04 uses sudo-rs, which behaved like sudo; memory 7.3-7.6 GiB free before and after the install, root fills the 20 GiB overlay, 2.2 (Debian) and 3.0 GiB (Ubuntu) used after it
- Checked on: 2026-12-18, CachyOS host, images from SPEC "Debian family"
- By: experiment
- Status: valid

Repeat: boot each image as test/archpkg boots the Arch image, wait for the serial marker, check `sudo -n true` for both users, `free`, `df`.

## E142 `apt install ./x.deb` over SSH without a terminal

- Result: confirmed; after `apt-get update`, `sudo DEBIAN_FRONTEND=noninteractive apt install -y ./x.deb` of a package with the SPEC dependency list never prompts; `-y` is required (otherwise apt aborts at "Do you want to continue?"); Debian 190 s, 350 MB, 438 packages; Ubuntu 97 s, 200 MB, 243 packages; needrestart (Ubuntu only) does not prompt without a terminal; `apt-get -y upgrade` found no kernel update on either image and the running kernel's module folder stayed, so an upgrade before the install is not needed (not reproduced: a kernel update removing the running modules)
- Checked on: 2026-12-18, as E141
- By: experiment
- Status: valid

Repeat: copy a dummy package with the SPEC Depends into the VM and time the install over `ssh` without `-t`.

## E143 needrestart on Ubuntu restarts a service whose QEMU child uses an upgraded library

- Result: confirmed; after `apt-get install --reinstall libglib2.0-0t64` needrestart restarted a test service running a QEMU child (main PID changed), which for hlab would stop a running cloud; a file in `/etc/needrestart/conf.d/` with `$nrconf{override_rc}{qr(^<unit>\.service$)} = 0;` makes needrestart only defer the restart and the service keeps running; the file does nothing where needrestart is absent
- Checked on: 2026-12-18, Ubuntu 26.04.1 as E141
- By: experiment
- Status: valid

Repeat: a systemd service starting `qemu-system-x86_64`, reinstall a library QEMU loads, compare the main PID with and without the conf file.

## E144 The calling user is known in the maintainer scripts

- Result: confirmed; on both images every script runs as root and sees `SUDO_USER`, `SUDO_UID` and `SUDO_HOME` of the caller under `sudo apt install`, `apt remove`, `apt purge` after remove, direct purge and `apt-get remove`; `/proc/self/loginuid` holds the caller's uid too; these name only the user who ran the command
- Checked on: 2026-12-18, as E141
- By: experiment
- Status: valid

Repeat: scripts that log `env` and `/proc/self/loginuid`, run each apt command via sudo over SSH.

## E145 Output of the maintainer scripts appears in apt's output

- Result: confirmed; marker lines of postinst, prerm and postrm appear in the captured output of install, remove, purge after remove and direct purge over SSH without a terminal on both images; lines the scripts write to stderr arrive on apt's stdout, apt's stderr holds only its CLI warning and on Ubuntu needrestart's report, so a test searches stdout or both streams
- Checked on: 2026-12-18, as E141
- By: experiment
- Status: valid

Repeat: a package whose scripts echo a marker to stdout and stderr, capture both streams of the apt commands separately.

## E146 `update-ca-certificates` adds and removes a CA on Debian 13 and Ubuntu 26.04

- Result: confirmed; a CA at `/usr/local/share/ca-certificates/<tag>-ca.crt` plus `update-ca-certificates` lands in `/etc/ssl/certs/ca-certificates.crt` with its `.pem` and hash links, `curl` and `openssl verify` accept a certificate signed by it; after deleting the file `update-ca-certificates --fresh` removes it from the bundle and the links and both tools reject the certificate; hlab's DetectMode picks `resolved` on both images (NetworkManager absent)
- Checked on: 2026-12-18, as E141
- By: experiment
- Status: valid

Repeat: create a test CA and server certificate with openssl, place, update, verify, delete, `--fresh`, verify again.

## E147 `scripts/dev-setup.sh` runs unchanged as root on Ubuntu 26.04

- Result: refuted at the last step only; `groupadd --system`, the unit, the profile folders, `systemd-tmpfiles --create` (`/run/hlab-dev` 0750, `mnt` 0770, root:hlab-dev) and the polkit rule under polkitd 127 work (a member may start `hlabd-dev.service`, not other units), but `visudo -cf` is sudo-rs's visudo 0.2.13 and rejects the sudoers file with "wildcards are not allowed in command arguments", so the script exits 1 half done
- Checked on: 2026-12-19, fresh Ubuntu 26.04.1 cloud image booted with `test/pkgvm.Boot` (4 GiB, 4 CPUs, user-level QEMU) on the CachyOS development VM
- By: experiment
- Status: valid

Repeat: copy the repository into the VM, run `sudo scripts/dev-setup.sh`, then as a group member `systemctl start hlabd-dev.service` and `systemctl restart` of another unit.

## E148 sudo-rs and sudoers rules for the CIFS mount of LHOST-10

- Result: refuted for argument wildcards; sudo-rs rejects `/usr/bin/mount -t cifs * /run/hlab-dev/mnt/*`, prints the syntax error on every call and skips the line, so `sudo -n /usr/bin/mount -t cifs ...` is denied; classic sudo (still installed as `sudo.ws`) accepts it; a rule without arguments works in both but lets every member mount anything as root (a tmpfs over `/etc` succeeded); a root-owned wrapper `/usr/local/libexec/hlab-dev-mount` (`mount <opts> <unc> <name>` / `umount <name>`, names with `/` or a leading dot rejected) allowed without arguments works under both sudos, rejects `../../../etc`, and plain mount stays denied; `/usr/bin/mount` and `/usr/bin/umount` are the real paths (`/bin` is a symlink); the cloud image lacks cifs-utils; denial texts differ ("I'm sorry ..." vs "a password is required")
- Checked on: 2026-12-19, as E147
- By: experiment
- Status: valid

Repeat: install each sudoers variant into `/etc/sudoers.d`, call `sudo -n` as a member of `hlab-dev` with the LHOST-10 mount line, a path-traversal name and a plain mount.

## E149 Rootless podman on Ubuntu 26.04 builds the Arch package keeping host ownership

- Result: confirmed with a changed user namespace; podman 5.7.0 with plain `--userns=keep-id --user 0 --passwd=false` builds, but for a host user with uid other than 1000 the copy ends up owned by a subordinate uid (`git status`: dubious ownership), because `builder` in the image is uid 1000; `--userns=keep-id:uid=1000,gid=1000 --user 0 --passwd=false` keeps every file owned by the host user (uid 1001: rc 0 in 155 s, `git status` clean); a broken copy is repaired with `podman unshare chown -R 0:0 <dir>`; a long build over SSH needs `loginctl enable-linger`; `git describe` in a fresh clone gives `wcc-milestone-2`, so the version is passed explicitly
- Checked on: 2026-12-19, as E147, users with uid 1000 and 1001
- By: experiment
- Status: valid

Repeat: `apt install podman`, clone the repository as each user, run `podman run --rm <userns flags> -v <copy>:/w docker.io/library/archlinux:base-devel scripts/ci-arch-package.sh <v>`, check ownership and `git status`.

## E150 A server boots inside the package test VMs

- Result: confirmed with a bigger disk; in the Debian 13 and Ubuntu 26.04 package VMs (8 GiB, nested KVM) with the installed .deb, a `cpx02` (smallest x86 type, 1 vCPU, 1 GB) from `debian-13` in `fsn1` boots and answers SSH by IP and, after a zone with an A record exists, by name; with the 20G pkgvm overlay `POST /servers` returns 412 `resource_unavailable` (default `reserve_disk_gb` 50, only ~17 GB free), after `qemu-img resize overlay.qcow2 80G` and a reboot (cloud-init grows the root) it is accepted with all defaults; MemAvailable appliance only 6728/6614 MiB, with server 6309/6192 MiB (Debian/Ubuntu), appliance QEMU ~780 MB, server ~470 MB; first `hlab cloud start` 5 min 56 s / 5 min 5 s, SSH after server create 4 min 18 s / 2 min 43 s, so a deadline of at least 8 min; the hlabd journal holds only two lines
- Checked on: 2026-12-19, both images one after the other, .deb from `go run ./tools/package -format deb` at 82ceb2f
- By: experiment
- Status: valid

Repeat: a Go program importing `test/pkgvm` that follows the TestDebPackage steps, resizes the overlay, starts the cloud as a group member and creates key, server, zone and record through the API.

## E151 A server reuses the appliance's debian-13 image

- Result: confirmed; the first cloud start writes `/var/lib/hlab/data/images/debian-13.qcow2` (1.12 GB, download ~70 s, the rest of the ~5 min is the appliance's first boot); a server gets a 197 KB overlay on it, the base file's mtime does not change, no second download
- Checked on: 2026-12-19, as E150
- By: experiment
- Status: valid

Repeat: list the images folder and mtimes before and after creating a server.

## E152 The cloud API of a package test VM is reachable from the outer host through `ssh -L`

- Result: confirmed on both images; `ssh -N -i <vm dir>/id_ed25519 -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ExitOnForwardFailure=yes -p <port> -L 127.0.0.1:<local>:api.hetzner.internal:80 u@127.0.0.1` lets Go's `net/http` on the host call `GET /server_types`, `POST /ssh_keys`, `/servers`, `/zones` and `GET /servers/<id>` with the project token; the VM resolves the name through systemd-resolved (198.19.0.1, link `hlab-host`); the Host header does not matter; `pkgvm.VM` does not export its SSH port or key path; curl is present in both fresh images (8.14.1 on Debian 13, 8.18.0 on Ubuntu 26.04.1)
- Checked on: 2026-12-19, as E150
- By: experiment
- Status: valid

Repeat: start the tunnel against a running package VM with the cloud started, send the API calls from a Go program on the host.

## E153 The Wails v3.1.0 tray keeps running when no StatusNotifierWatcher is on the session bus

- Result: confirmed; Wails logs one line `ERR systray error: failed to register: The name org.kde.StatusNotifierWatcher was not provided by any .service files`, returns no error to the app and does not panic; later `SetMenu`, `SetIcon` and `SetTooltip` are safe and keep the published state current
- Checked on: 2026-12-19, this Linux development machine (Wayland), Wails v3.1.0, a probe and a copy of `bin/hlab-tray` under `dbus-run-session`
- By: experiment
- Status: valid

## E154 The Wails v3.1.0 tray registers by itself when a watcher appears later or restarts

- Result: confirmed; about 1 ms after a (godbus fake) watcher takes the name, Wails registers the item and the watcher reads title, tooltip, icon and the full menu; after a watcher restart it registers again
- Checked on: 2026-12-19, as E153
- By: experiment
- Status: valid

## E155 The Wails v3.1.0 tray panics without any session bus

- Result: confirmed; Wails logs that it cannot connect, then the first `SetIcon` (and likewise `SetLabel`) dereferences a nil pointer and the process exits with code 1
- Checked on: 2026-12-19, as E153, with `DBUS_SESSION_BUS_ADDRESS` pointing nowhere
- By: experiment
- Status: valid

Repeat (E153 to E155):

#### How to repeat

Experiment folder (scratch, may be deleted):
`.project/research/experiments/tray-no-watcher/`. Everything below is
self-contained.

1. A Go module with `go 1.27`, requiring
   `github.com/wailsapp/wails/v3 v3.1.0` and `github.com/godbus/dbus/v5 v5.2.4`
   (copy the project's `go.sum`, then
   `GOPROXY=off go get github.com/wailsapp/wails/v3@v3.1.0 github.com/godbus/dbus/v5@v5.2.4 && GOPROXY=off go mod tidy`
   to use the module cache only).

2. Probe (`probe/main.go`): a Wails app with no window, a tray with label,
   menu (a disabled item and Quit), PNG icon and tooltip set before
   `app.Run()`; on `events.Common.ApplicationStarted` a goroutine does every
   second:

   ```go
   st.SetLabel(fmt.Sprintf("status %d", i))
   tray.SetTooltip(fmt.Sprintf("tick %d", i))
   tray.SetMenu(menu)
   tray.SetIcon(icon)
   logf("tick %d: SetTooltip/SetMenu/SetIcon returned", i)
   ```

3. Fake watcher (`watcher/main.go`, godbus): `conn.Export(w,
   "/StatusNotifierWatcher", "org.kde.StatusNotifierWatcher")`, then
   `conn.RequestName("org.kde.StatusNotifierWatcher", dbus.NameFlagDoNotQueue)`.
   Method `RegisterStatusNotifierItem(service string, sender dbus.Sender)`
   logs the call and, in a goroutine, reads
   `org.kde.StatusNotifierItem.{Title,ToolTip,Menu,IconPixmap}` from
   `sender` at path `service` and calls
   `com.canonical.dbusmenu.GetLayout(0, -1, [])` on `/StatusNotifierMenu`.
   It also adds signal matches for `org.kde.StatusNotifierItem`,
   `org.freedesktop.DBus.Properties`, `com.canonical.dbusmenu` and logs
   every signal.

4. Driver script run as `timeout 60 dbus-run-session -- ./run.sh`: start
   the probe in the background, sleep 6, `kill -0` it, `busctl --user list
   | grep StatusNotifier`, start the watcher, sleep 5, `kill -0` again, kill
   the watcher, sleep 3, start a new watcher, sleep 3, kill both by PID.
   The Wayland display stays the user's (`WAYLAND_DISPLAY` is inherited).
   For hlab-tray, the same with a copy of `bin/hlab-tray` instead of the
   probe.

5. No-bus case: `DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent-bus
   timeout -s INT 6 ./bin/probe`; expect exit 1 and the panic above.

Decisive output: see the quoted lines in sections 1 to 5.

#### Pitfalls for whoever repeats or builds on this

- `dbus-run-session` gives a bus with the normal session service files, so
  the GTK/WebKit app activates `xdg-desktop-portal`, which in turn starts
  `xdg-desktop-portal-kde` and `ksecretd`. Those two are reparented to the
  user's systemd and survive the private bus; kill them by PID afterwards
  (find them by start time: `ps -eo pid,lstart,cmd | grep -E
  'desktop-portal-kde|ksecretd'`). The user's own instances (old start
  time) must be left alone.
- On this machine the watcher lives inside `kded6` and is not
  bus-activatable (no `.service` file names
  `org.kde.StatusNotifierWatcher`), so `register()` fails immediately. On
  a system where a service file for the watcher exists but the service
  cannot start, the call would wait for the bus's activation timeout;
  it runs in its own goroutine, so the app would not block.
- Do not run `bin/hlab-tray` by its repository path while other agents
  work: another experiment's `pkill -f -x /home/saij/dev/hlab/bin/hlab-tray`
  killed the first hlab-tray run ("Quitting application..."). Run a copy
  from the experiment folder, and stop processes by PID, never with
  `pkill -f` on a pattern (a pattern like `./bin/watcher` also matches the
  shell's own command line, since `.` matches any character).
- The private bus has no accessibility registry; the resulting
  `Gtk-CRITICAL ... org.a11y.atspi.Registry` lines are noise.
- `SystemTray.SetLabel` before `Run` only stores the label; after `Run`
  it goes to `setLabel`, which is not nil-safe (see section 5).


## E156 Under X11 the GTK4 tray window has WM_CLASS "hlab-tray", and Xfce 4.20 and Cinnamon 6.8 still find its desktop file

- Result: confirmed by experiment for WM_CLASS (`"hlab-tray", "hlab-tray"`, plus `_GTK_APPLICATION_ID="com.webcodingcat.hlab-tray"`; GTK 4.24.2, Wails v3.1.0, Xwayland, xprop 1.2.8); `StartupWMClass=com.webcodingcat.hlab-tray` matches neither part. From the sources: Xfce 4.20 (libxfce4windowing 4.20.4) uses the class, finds no `hlab-tray.desktop` and falls back to GLib's desktop-file search, which here returns only `com.webcodingcat.hlab-tray.desktop`; Cinnamon 6.8 (muffin 6.8.9) matches `_GTK_APPLICATION_ID` first. No real Xfce or Cinnamon session was used
- Checked on: 2026-12-19, this Linux development machine with `GDK_BACKEND=x11`
- By: experiment and source reading
- Status: valid

## E157 GTK4 puts an icon on the window only when an icon named like the application ID is installed

- Result: confirmed; with only `hlab-tray.svg` in hicolor the window has no icon of its own; with the icon also installed as `com.webcodingcat.hlab-tray` GTK4 sets it on the window, so any X11 task bar shows it
- Checked on: 2026-12-19, as E156
- By: experiment
- Status: valid

Repeat (E156, E157):

#### A1. WM_CLASS of the tray window under X11

Tools: this machine (CachyOS, KDE Plasma Wayland session, Xwayland
`xorg-xwayland 24.1.15`), `gtk4 4.24.2`, WebKitGTK 2.54.4, Wails v3.1.0,
`xorg-xprop 1.2.8`. Binary: `bin/hlab-tray` built from commit 1506d61
(newer than the last change to `cmd/hlab-tray/options.go`, which sets
`Linux.ProgramName = "hlab-tray"` and
`Linux.ApplicationID = "com.webcodingcat.hlab-tray"`). `ldd` shows it
links `libgtk-4.so.1` and `libwebkitgtk-6.0.so.4`.

Commands:

```
GDK_BACKEND=x11 bin/hlab-tray > tray.log 2>&1 &
xprop -root _NET_CLIENT_LIST          # -> window id # 0xe00005
xprop -id 0xe00005 WM_CLASS WM_NAME _NET_WM_PID _GTK_APPLICATION_ID _NET_WM_ICON
kill <pid>
```

Decisive output:

```
WM_CLASS(STRING) = "hlab-tray", "hlab-tray"
WM_NAME(STRING) = "HLab"
_GTK_APPLICATION_ID(UTF8_STRING) = "com.webcodingcat.hlab-tray"
_NET_WM_ICON:  not found.
```

The first string is the instance (res_name), the second the class
(res_class). GTK4 does not capitalise the class (GTK3 used to give
"Hlab-tray"). The value was the same after a second start showed the
window (`OnSecondInstanceLaunch`).

Wails v3.1.0 source (`pkg/application/application_linux_appid.go`,
`programName()`) hands `ProgramName` to `g_set_prgname`; GTK4's X11
backend uses the program name for both parts.

#### A2. Comparison with StartupWMClass

`packaging/arch/com.webcodingcat.hlab-tray.desktop` has
`StartupWMClass=com.webcodingcat.hlab-tray` and `Icon=hlab-tray`; the
packages install it as
`/usr/share/applications/com.webcodingcat.hlab-tray.desktop` and the icon
as `/usr/share/icons/hicolor/scalable/apps/hlab-tray.svg`.
`com.webcodingcat.hlab-tray` != `hlab-tray`, so `StartupWMClass` matches
neither the instance nor the class. The desktop-file id
(`com.webcodingcat.hlab-tray`) equals the `_GTK_APPLICATION_ID`, not the
`WM_CLASS`.

#### A3. Xfce 4.20 (xfce4-panel 4.20.5, libxfce4windowing 4.20.4)

Sources: `git clone --depth 1 --branch libxfce4windowing-4.20.4
https://gitlab.xfce.org/xfce/libxfce4windowing.git` and `--branch
xfce4-panel-4.20.5 https://gitlab.xfce.org/xfce/xfce4-panel.git`; libwnck
from `https://gitlab.gnome.org/GNOME/libwnck.git` (master).

How it matches (X11 backend):

- `xfw-application-x11.c` `name_changed()`: the application is the wnck
  class group; its desktop file is
  `_xfw_g_desktop_app_info_get(wnck_class_group_get_id(group))`.
  libwnck `class-group.c`: `wnck_class_group_get_id()` returns `res_class`,
  the class part of `WM_CLASS`. So Xfce uses the class, here `hlab-tray`.
- `libxfce4windowing-private.c` `_xfw_g_desktop_app_info_get(app_id)`:
  1. `g_desktop_app_info_new("<app_id>.desktop")` (exact, case-sensitive
     desktop id), 2. the same with the id lower-cased, 3.
     `g_desktop_app_info_search(app_id)` and the first hit of the first
     result group. The `Icon=` of the hit becomes the application's icon
     name.
- Neither libxfce4windowing nor xfce4-panel reads `StartupWMClass` or
  `_GTK_APPLICATION_ID` (grep for `startupwmclass`, `startup_wm_class`,
  `GTK_APPLICATION_ID` finds nothing).
- Icon of a task button (`xfce4-panel/plugins/tasklist/tasklist-widget.c`
  uses `xfw_window_get_icon`/`xfw_application_get_icon`):
  `xfw_window_x11_get_gicon` tries the window's `_NET_WM_ICON`/WMHints
  icon first, then the application's icon name, then a generic fallback.
  The group button uses the application's icon name first.
- Case: the exact lookup is case-sensitive, the second step lower-cases;
  irrelevant here because the class is already lower case.

Experiment replicating the lookup with the same GLib calls (GLib 2.90.2,
python3 + PyGObject), with a scratch data dir holding a copy of the
`.desktop` file and the icon as `hicolor/scalable/apps/hlab-tray.svg`:

```
# lookup.py (run with python3 -I)
ai = Gio.DesktopAppInfo.new(app_id + ".desktop")   # TypeError if NULL -> None
print(Gio.DesktopAppInfo.search(app_id))
```
```
XDG_DATA_DIRS=<exp>/data:/usr/share XDG_DATA_HOME=<exp>/nohome \
  python3 -I lookup.py hlab-tray HLab com.webcodingcat.hlab-tray
```

Decisive output:

```
new(hlab-tray.desktop) -> None
search(hlab-tray) -> [['com.webcodingcat.hlab-tray.desktop']]
new(com.webcodingcat.hlab-tray.desktop) -> com.webcodingcat.hlab-tray.desktop
installed com.webcodingcat.hlab-tray.desktop StartupWMClass= com.webcodingcat.hlab-tray Icon= hlab-tray
```

So steps 1 and 2 fail, step 3 (search) finds the HLab desktop file as the
only hit among all desktop files of this machine, and the task bar gets
icon `hlab-tray` -> the HLab icon. Because the window has no
`_NET_WM_ICON`, the window button uses that application icon too.
Limitation: this relies on GLib's text search (it matches the `Exec`
basename and `Name`); a different machine with another desktop file
containing the words "hlab" and "tray" could rank first. Risk is low. Not
run on a real Xfce panel.

#### A4. Cinnamon 6.8 (cinnamon 6.8.7, muffin 6.8.9)

Sources: `git clone --depth 1 --branch 6.8.7
https://github.com/linuxmint/cinnamon.git`;
`https://raw.githubusercontent.com/linuxmint/muffin/6.8.9/src/x11/window-props.c`.

`src/cinnamon-window-tracker.c` `get_app_for_window()` order: known
window, sandboxed (Flatpak/Snap), AppImage, then
`get_app_from_gapplication_id()` -- reads
`meta_window_get_gtk_application_id()` and looks up
`"<id>.desktop"` via `cinnamon_app_system_lookup_app()` (exact hash
lookup, then a case-insensitive scan) -- and only then
`get_app_from_window_wmclass()`, pid and startup notification.
muffin 6.8.9 `src/x11/window-props.c` loads `_GTK_APPLICATION_ID` for X11
windows (`reload_gtk_application_id`, `LOAD_INIT`). The tray window
carries `_GTK_APPLICATION_ID = "com.webcodingcat.hlab-tray"` (A1), so
Cinnamon finds `com.webcodingcat.hlab-tray.desktop` at that step and
shows its icon.

For completeness, the WM_CLASS path (`get_app_from_window_wmclass`):
1. instance -> `StartupWMClass` (`lookup_startup_wmclass`: exact,
case-sensitive `g_hash_table_lookup`), 2. class -> `StartupWMClass`
(same), 3. instance -> desktop id (`lookup_desktop_wmclass`: lower-cased,
spaces to `-`, `.desktop` appended, also with known vendor prefixes),
4. class -> desktop id. With today's file all four fail
(`hlab-tray` vs `com.webcodingcat.hlab-tray`, and there is no
`hlab-tray.desktop`). With `StartupWMClass=hlab-tray` step 1 would match.

#### Pitfalls for an implementer

1. The tray window exists at start but is hidden; `xprop -root
   _NET_CLIENT_LIST` still lists it under KWin/Xwayland, so the
   properties can be read without showing it.
2. `pkill -f -x '/path/bin/hlab-tray'` once left the process running;
   stop it by pid (`pgrep -f '^/path/bin/hlab-tray$'`, then `kill <pid>`).
3. `g_desktop_app_info_new()` returns NULL for a desktop file whose
   `Exec` binary does not exist (here `/usr/bin/hlab-tray` is not
   installed); in the experiment the copy's `Exec` had to point at
   `bin/hlab-tray`. `g_desktop_app_info_search()` still listed it. In
   PyGObject the NULL shows up as `TypeError: constructor returned NULL`.
4. GTK4 sets `_NET_WM_ICON` on the X11 window from a theme icon named
   after the application ID, not after the program name: with only
   `hlab-tray.svg` in the theme `_NET_WM_ICON` stayed "not found"; with an
   additional `com.webcodingcat.hlab-tray.svg` it was set (48x48). Wails
   v3.1.0 sets no window icon itself.
5. Run with `GDK_BACKEND=x11`; without it GTK4 picks Wayland and `xprop`
   sees nothing.


## E158 Debian 13 installed with Xfce uses NetworkManager without systemd-resolved

- Result: confirmed; network-manager 1.52.1-1, no systemd-resolved, `/etc/resolv.conf` is a regular file starting with `# Generated by NetworkManager`; hlab picks the resolver mode `networkmanager`; `curl` is not installed (`wget` is)
- Checked on: 2026-12-19, unattended Debian 13 installer (preseed below) in QEMU/KVM on this machine
- By: experiment
- Status: valid

#### Assumption 1: a Debian 13 desktop installed with Xfce from the installer uses NetworkManager without systemd-resolved, and NetworkManager owns `/etc/resolv.conf`

Result: confirmed.

What was found on the installed system (Debian 13.8, installer from `trixie/main/installer-amd64/current`):

- `network-manager 1.52.1-1` installed and active; `systemd-resolved`, `libnss-resolve`, `resolvconf` and `openresolv` not installed; `systemd-networkd` inactive.
- `/etc/resolv.conf` is a regular file, mode 644, root, 50 bytes, written by NetworkManager:
  ```
  # Generated by NetworkManager
  nameserver 10.0.2.3
  ```
- `/etc/network/interfaces` holds only `lo` (the installer hands the wired interface to NetworkManager); NetworkManager has the profile `Wired connection 1` in `/etc/NetworkManager/system-connections/`.
- Effective NetworkManager configuration is the Debian default: `[main] plugins=ifupdown,keyfile`, `[ifupdown] managed=false`, `rc-manager` left at `auto`, no `dns=` line, nothing in `/etc/NetworkManager/conf.d`.
- `org.freedesktop.NetworkManager` has an owner on the system bus, `org.freedesktop.resolve1` has none. So hlab's `DetectMode` picks `networkmanager` (bus owner plus first line `# Generated by NetworkManager`); hlab's run confirmed this (it wrote `hostnet-restore.json` and its own `/etc/resolv.conf`, see assumption 2).
- Also installed by the Xfce task: `network-manager-applet`, `avahi-daemon`, `libnss-mdns`; `/etc/nsswitch.conf` has `hosts: files mdns4_minimal [NOTFOUND=return] dns` (only `.local` goes to mDNS, so hlab's names are not affected). `task-xfce-desktop` Recommends `network-manager-applet`, which pulls in `network-manager`.
- `wget` is installed, `curl` is not. A manual check of DUI-04 that uses `curl` needs `sudo apt install curl` first.

How to repeat (tools: QEMU with KVM, `curl`, `cpio`, `gzip`, `ssh`):

1. Download `linux`, `initrd.gz` and `SHA256SUMS` from `https://deb.debian.org/debian/dists/trixie/main/installer-amd64/current/images/` (`netboot/debian-installer/amd64/`), check the sums.
2. Write a `preseed.cfg` (full text below), append it to a copy of the initrd: `(cd dir-with-preseed && echo preseed.cfg | cpio -H newc -o | gzip) >> initrd-preseed.gz`.
3. `qemu-img create -f qcow2 disk.qcow2 30G`, then install:
   `qemu-system-x86_64 -machine q35 -accel kvm -cpu host -smp 4 -m 4096 -display none -monitor none -no-reboot -kernel linux -initrd initrd-preseed.gz -append "auto=true priority=critical locale=en_US.UTF-8 keymap=us hostname=xfce domain= console=ttyS0,115200n8 DEBIAN_FRONTEND=text" -drive file=disk.qcow2,if=virtio -netdev user,id=n0 -device virtio-net-pci,netdev=n0 -chardev socket,id=s0,path=serial.sock,server=on,wait=off,logfile=install-serial.log -serial chardev:s0`
   (about 20 minutes; QEMU exits when the installer powers off).
4. Boot the disk with `-netdev user,id=n0,hostfwd=tcp:127.0.0.1:<port>-:22`, SSH in as `x` with the key from the late command and run: `dpkg-query -W network-manager systemd-resolved`, `systemctl is-active NetworkManager systemd-resolved`, `ls -l /etc/resolv.conf; cat /etc/resolv.conf`, `sudo NetworkManager --print-config`, `busctl list | grep -E "NetworkManager|resolve1"`.

The preseed used:
```
d-i debian-installer/locale string en_US.UTF-8
d-i keyboard-configuration/xkb-keymap select us
d-i keyboard-configuration/layoutcode string us
d-i keyboard-configuration/variant select English (US)
d-i keyboard-configuration/model select Generic 105-key PC
d-i console-setup/ask_detect boolean false
d-i netcfg/choose_interface select auto
d-i netcfg/get_hostname string xfce
d-i netcfg/get_domain string
d-i netcfg/hostname string xfce
d-i hw-detect/load_firmware boolean false
d-i mirror/country string manual
d-i mirror/http/hostname string deb.debian.org
d-i mirror/http/directory string /debian
d-i mirror/http/proxy string
d-i passwd/root-login boolean false
d-i passwd/user-fullname string X User
d-i passwd/username string x
d-i passwd/user-password password <any>
d-i passwd/user-password-again password <any>
d-i clock-setup/utc boolean true
d-i time/zone string UTC
d-i clock-setup/ntp boolean false
d-i partman-auto/disk string /dev/vda
d-i partman-auto/method string regular
d-i partman-auto/choose_recipe select atomic
d-i partman-partitioning/confirm_write_new_label boolean true
d-i partman/choose_partition select finish
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true
d-i apt-setup/cdrom/set-first boolean false
d-i apt-setup/non-free-firmware boolean true
tasksel tasksel/first multiselect standard, desktop, xfce-desktop, ssh-server
popularity-contest popularity-contest/participate boolean false
d-i grub-installer/only_debian boolean true
d-i grub-installer/bootdev string /dev/vda
d-i preseed/late_command string in-target sh -c 'mkdir -p -m 700 /home/x/.ssh && echo "<public key>" > /home/x/.ssh/authorized_keys && chown -R x:x /home/x/.ssh && chmod 600 /home/x/.ssh/authorized_keys && echo "x ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/90-x && chmod 440 /etc/sudoers.d/90-x'
d-i finish-install/reboot_in_progress note
d-i debian-installer/exit/poweroff boolean true
```

Pitfalls:
- Without the three `keyboard-configuration/layoutcode`, `variant`, `model` lines the installer stops at "Select and install software 1%" with a keyboard-variant question on the serial console (`xkb-keymap` alone is not enough once the desktop task configures the console keyboard). It looks like a hang: the disk stops growing. The socket chardev lets a stuck run be answered by hand.
- The preseeded install equals the interactive one only in what the tasks install; the interactive install was not done by hand. `ssh-server` was added for access; it does not touch networking.


## E159 Resolver mode `networkmanager` resolves hlab names and stop restores `/etc/resolv.conf`

- Result: confirmed; while the cloud runs `api.hetzner.internal`, `console.hetzner.internal` and a zone record of a server resolve and SSH by name works; `hlab cloud stop` restores the file with the same hash, mode and owner; when NetworkManager rewrites the file hlab takes it back within about 5 s, and hlab names do not resolve in that gap
- Checked on: 2026-12-19, Debian 13 cloud image switched to NetworkManager and started as `test/debpkg` does (E134, E150, E152), and the Xfce install of E158
- By: experiment
- Status: valid

## E160 The NetworkManager drop-in `90-hlab.conf` takes effect only after NetworkManager reloads its configuration

- Result: confirmed; after the package installs it, NetworkManager does not read it until a restart, so the first cloud start treats hlab's links as managed (nothing broke); after `systemctl restart NetworkManager` the links are `unmanaged`. `nmcli general reload conf` was not tried
- Checked on: 2026-12-19, as E159
- By: experiment
- Status: valid

## E161 Names outside hlab stop resolving while the cloud runs when the host's DNS server is `10.0.2.3`

- Result: confirmed as observed, cause inferred: with QEMU user networking's DNS `10.0.2.3` (also VirtualBox NAT) the appliance's forwarder sends outside lookups back to hlab and they fail; with `9.9.9.9` they resolve. Not relevant on Hyper-V or in the `resolved` mode; automated tests of this mode in the package VMs must set a real DNS server
- Checked on: 2026-12-19, as E159
- By: experiment
- Status: valid

Repeat (E159 to E161):

#### Assumption 2: resolver mode `networkmanager` makes hlab names resolve on such a host, and stop restores `/etc/resolv.conf`

Result: confirmed, with two findings (A, B) below. DUI-04 can rely on it.

Done twice:

1. As asked, in the Debian 13 cloud image (`debian-13-genericcloud-amd64.qcow2`, booted with `test/pkgvm.Boot`, 8 GiB, 4 CPUs, 80G overlay, as `test/debpkg` does after E134, E150, E152) turned into a NetworkManager host.
2. In addition, on the real Xfce installation from assumption 1 (8 GiB, 30G disk, no server because of the 50 GB disk reserve).

Turning the cloud image into a NetworkManager host (as `t`, the sudo user):
```
sudo apt-get update && sudo apt-get install -y network-manager
echo "network: {config: disabled}" | sudo tee /etc/cloud/cloud.cfg.d/99-disable-network-config.cfg
sudo rm -f /etc/netplan/50-cloud-init.yaml
sudo systemctl disable systemd-networkd.service systemd-networkd.socket systemd-networkd-wait-online.service
sudo apt-get purge -y systemd-resolved libnss-resolve
sudo systemctl reboot
```
After the reboot: interface `enp0s2` (no longer renamed to `eth0`), `Wired connection 1` managed by NetworkManager 1.52.1-1, `/etc/resolv.conf` a regular file `# Generated by NetworkManager` / `nameserver 10.0.2.3`, only NetworkManager on the bus. This is the same state as on the Xfce installation (same NetworkManager version and configuration). Purging `systemd-resolved` alone leaves a regular copy of resolved's upstream file; NetworkManager rewrites it at the next start.

Then: copy `hlab_0.0.1-1_amd64.deb`, `sudo DEBIAN_FRONTEND=noninteractive apt install -y ./hlab_0.0.1-1_amd64.deb`, `sudo usermod -aG hlab u`, and as `u` (new SSH login) `hlab cloud start`.

Decisive output while the cloud runs (cloud image; the Xfce system gave the same for the first three):
```
$ cat /etc/resolv.conf
nameserver 198.19.0.1
$ sudo cat /var/lib/hlab/hostnet-restore.json
{"exists":true,"content":"IyBHZW5lcmF0ZWQgYnkgTmV0d29ya01hbmFnZXIKbmFtZXNlcnZlciAxMC4wLjIuMwo=","perm":420}
$ getent hosts api.hetzner.internal
198.19.0.1      api.hetzner.internal
$ getent hosts console.hetzner.internal
198.19.0.1      console.hetzner.internal
```
Server name (cloud image only): with a project token from `hlab token create --project nmexp --name nmexp --output json`, `curl` from inside the VM to `http://api.hetzner.internal/v1` created an SSH key, a `cpx02` server from `debian-13` in `fsn1` (address `198.19.0.4`), and the zone `nmexp.test` with `rrsets: [{name: nmexp, type: A, records: [{value: 198.19.0.4}]}]`. Then:
```
$ getent hosts nmexp.nmexp.test
198.19.0.4      nmexp.nmexp.test
$ ssh root@nmexp.nmexp.test hostname     # after "No route to host" while it booted
nmexp
```
Stop and restore: after deleting server and zone and `hlab cloud stop` (state `stopped`):
```
-rw-r--r-- 1 root root 50 ... /etc/resolv.conf
# Generated by NetworkManager
nameserver 10.0.2.3
cb138d579f8c910ee33892217a4c653362a90ecb6b044b7668ac0340790fc7ca   (same sha256, mode, owner and size as before the start)
```
`hostnet-restore.json` was gone, `api.hetzner.internal` no longer resolved, `deb.debian.org` resolved again. Same result on the Xfce installation (same hash before and after).

NetworkManager overwriting the file while the cloud runs: `sudo nmcli general reload dns-rc` made NetworkManager write its own file again (`nameserver 10.0.2.3` seen 0.5 s later); 7.5 s later hlab's `nameserver 198.19.0.1` was back and `api.hetzner.internal` resolved. So for up to about 5 s after NetworkManager rewrites the file (reconnect, DHCP renewal with a DNS change, Wi-Fi change) hlab's names do not resolve.

Repeated with the NetworkManager drop-in active (`sudo systemctl restart NetworkManager`, journal: `Read config: ... /usr/lib/NetworkManager/conf.d/{90-hlab.conf,no-mac-addr-change.conf}`) and an upstream of `9.9.9.9`: start, resolution and exact restore (other hash, again identical before and after) as above, and `nmcli -t dev` showed `hlab`, `hlab-host`, `hlab-hp`, `hlab-t0`, `hlab-t1` as `unmanaged`.

#### Finding A: the NetworkManager drop-in is not in effect until NetworkManager restarts

NetworkManager reads `/usr/lib/NetworkManager/conf.d/90-hlab.conf` only at its start or on reload; the package installs it without telling NetworkManager. On both systems the first cloud start after `apt install` therefore ran without it: NetworkManager took the bridge `hlab` and the tun links `hlab-t0`/`hlab-t1` as `connected (externally)` (journal: `state change: ... reason 'connection-assumed', managed-type: 'external'`), `hlab-host` and `hlab-hp` were `unmanaged` anyway. Nothing broke in these runs (names, server, SSH, stop and restore all worked), but the protection the drop-in is meant to give is missing until the next reboot.

Proposal: the `.deb` postinst (configure) runs `nmcli general reload conf` when NetworkManager is active, ignoring failures (a configuration reload does not drop connections; not tried here, the experiment used `systemctl restart NetworkManager`); postrm does the same after removing the file. The Arch package has no such step either (`packaging/` contains no `nmcli` or NetworkManager reload). Low cost; it does not change any interface. If nobody wants it, the manual check of DUI-04 should at least reboot after installing, or the guide should say a reboot completes the installation.

#### Finding B: names outside hlab stop resolving while the cloud runs when the host's nameserver is `10.0.2.3`

With NetworkManager's file naming `nameserver 10.0.2.3` (the DNS address of a QEMU user network, also the default of VirtualBox NAT), `getent hosts deb.debian.org` failed while the cloud ran (rc 2 after 8 s), on both systems. With `nameserver 9.9.9.9` (`nmcli connection modify "Wired connection 1" ipv4.ignore-auto-dns yes ipv4.dns 9.9.9.9 ipv6.ignore-auto-dns yes`) it resolved in 0.02 s through the appliance. Cause (inferred from the setup, not traced packet by packet): in modes `networkmanager` and `direct` `DNSServers` hands the appliance the servers of the original file, here `10.0.2.3`; the appliance's own uplink is a QEMU user network (`-netdev user,id=up`) where `10.0.2.3` is that QEMU's built-in forwarder, which asks the host's current `/etc/resolv.conf`, which names `198.19.0.1`, the appliance itself. hlab's own names are unaffected.

This does not affect DUI-04 on the Hyper-V VM `release-check-debian` (its nameserver is the Hyper-V switch, not `10.0.2.3`), and it does not affect mode `resolved` (E152). It does affect any QEMU or VirtualBox NAT guest that uses NetworkManager without resolved, and any future automated test of mode `networkmanager` inside `test/pkgvm` VMs: such a test must set a real upstream server in NetworkManager, as above.

Proposal for the architecture (not urgent, for the backlog if wanted): when an upstream server lies in the appliance's user network (`10.0.2.0/24`), either give the appliance's uplink user network another subnet (`-netdev user,net=...`), so `10.0.2.3` is reached through the host's own sockets, or pass `10.0.2.3`'s own upstream instead. A test inside `test/pkgvm` covers it with the `9.9.9.9` setting turned off.

Pitfalls for whoever repeats or automates this:
- The first `hlab cloud start` downloads `debian-13-generic-amd64.raw` (3 GiB) and took 10 to 15 minutes here with a second download running in parallel; one attempt failed with `connection reset by peer` from the mirror at 2.5 of 3 GiB (shown in `/var/lib/hlab/status.json` and `hlab cloud status`); a second start succeeded. `hlab cloud start` blocks until the cloud runs.
- `curl` exists in the cloud image but not on the Xfce desktop (`wget` does).
- `test/pkgvm.VM` does not export its SSH port or key; the port is in the QEMU command line (`hostfwd=tcp:127.0.0.1:<port>-:22`), the key is `<vm dir>/id_ed25519`.
- After the cloud image stops being configured by cloud-init's network config, the interface is `enp0s2`, not `eth0`.
- The server got `198.19.0.4` and answered `No route to host` for about 2.5 minutes until it had booted, then `Connection refused` briefly.


## E162 `systemctl daemon-reload` during "activating" drops `EXTEND_TIMEOUT_USEC`

- Result: confirmed; `TimeoutStartSec=infinity` avoids it
- Checked on: 2026-12-19, systemd 262 (CachyOS), user manager; not repeated on the systemd of Debian 13
- Status: valid

A stand-in service (`systemd-run --user -p Type=notify -p NotifyAccess=all -p TimeoutStartSec=5 ext.sh`) sends `EXTEND_TIMEOUT_USEC=8000000` every second for 40 s and then `READY=1`. Without a reload it starts. With `systemctl --user daemon-reload` after 20 s the journal shows at once "start operation timed out. Terminating." and the service gets SIGTERM. With `TimeoutStartSec=infinity` and the same reload it starts. hlabd reads SIGTERM only after its start is through and then stops cleanly, so a start ended this way shows "the service stopped before the cloud started" after the last step and no error. Whether the same happens to an extended stop was not tried.


## E163 Windows 11 Pro installs as a KVM guest without a person, with Secure Boot and TPM and no installer check bypassed

- Result: confirmed
- Checked on: 2026-12-19/20, test machine (CachyOS, kernel 7.3.9, i7-1370P, 62 GB), QEMU 11.1.4, edk2-ovmf 202611-1, swtpm 0.10.2, virt-firmware 26.12, xorriso 1.5.8, ISO `Windows11_Client_x64_de-de_26300_9457.iso` (build 26300.9457, WinPE 26100.9457)
- By: experiment (three complete installations)
- Status: valid

The ISO is a consumer multi-edition medium (`sources/install.wim`, UDF only: `xorriso` and `bsdtar` see just the ISO9660 stub with `README.TXT`; `sudo mount -o loop,ro -t udf` works; `wimlib-imagex info` lists the editions): Home, Home N, Education, Education N, Pro (index 5), Pro N, Pro Education, Pro Education N, Pro for Workstations, Pro N for Workstations.

Firmware and devices (all Windows inbox drivers, no virtio-win, which is not in the official Arch repositories):
```
virt-fw-vars --input /usr/share/edk2/x64/OVMF_VARS.4m.fd --output vars.fd \
  --enroll-microsoft --microsoft-kek all --microsoft-db all --secure-boot
swtpm socket --tpm2 --tpmstate dir=tpm --ctrl type=unixio,path=tpm/sock --terminate --daemon
qemu-system-x86_64 -machine q35,smm=on,accel=kvm -global driver=cfi.pflash01,property=secure,value=on \
  -cpu <see E164> -smp 12,sockets=1,cores=6,threads=2 -m 32G \
  -drive if=pflash,format=raw,readonly=on,file=/usr/share/edk2/x64/OVMF_CODE.secboot.4m.fd \
  -drive if=pflash,format=raw,file=vars.fd \
  -chardev socket,id=chrtpm,path=tpm/sock -tpmdev emulator,id=tpm0,chardev=chrtpm -device tpm-crb,tpmdev=tpm0 \
  -drive if=none,id=disk,file=disk.qcow2,format=qcow2,cache=none,aio=native,discard=unmap -device nvme,drive=disk,serial=x,bootindex=0 \
  -drive if=none,id=win,media=cdrom,readonly=on,file=<Windows ISO> -device ide-cd,drive=win,bus=ide.0,bootindex=1 \
  -drive if=none,id=ans,media=cdrom,readonly=on,file=unattend.iso -device ide-cd,drive=ans,bus=ide.1 \
  -netdev user,id=n0,hostfwd=tcp:127.0.0.1:2222-:22 -device e1000e,netdev=n0 \
  -device qemu-xhci -device usb-tablet -vga std -display none -vnc 127.0.0.1:1 -monitor unix:monitor.sock,server,nowait
```
The answer file `autounattend.xml` sits in the root of a second ISO (`xorriso -as mkisofs -J -R -V HLABSETUP`). It sets de-DE, wipes disk 0 (EFI 300 MB FAT32, MSR 16 MB, rest NTFS), selects `/IMAGE/NAME` = `Windows 11 Pro`, `ProductKey` = Microsoft's published KMS client setup key (GVLK) for Windows 11 Pro `W269N-WFGWX-YVC9B-4J6C9-T83GX` with `WillShowUI OnError` (it only selects the edition and activates nothing; Windows stays unactivated), a local administrator `hlab` with a password, `AutoLogon` (LogonCount 9999), `OOBE` with `HideOnlineAccountScreens`, `HideLocalAccountScreen`, `ProtectYourPC 3`, and one `FirstLogonCommands` entry that runs a PowerShell script from the same medium. That script sets power settings, the network to Private, installs `OpenSSH.Server` with `Add-WindowsCapability` (fallback: the Win32-OpenSSH MSI from GitHub, not needed), sets PowerShell as SSH default shell, writes `C:\ProgramData\ssh\administrators_authorized_keys` (ACL: Administrators and SYSTEM only), opens port 22 for all profiles, enables `Microsoft-Hyper-V-All`, `VirtualMachinePlatform`, `Microsoft-Windows-Subsystem-Linux`, and reboots.

Observed: the installer accepted the GVLK on the consumer medium and passed its TPM 2.0, Secure Boot and CPU checks without any bypass. No screen needed a key press except the UEFI "Press any key to boot from CD" prompt (sent with `sendkey spc` through the monitor every 0.5 s for the first 15 s). Time from QEMU start to SSH answering: 1273, 1283 and 1286 s in three installs; of that about 10 to 11 minutes are `Add-WindowsCapability OpenSSH.Server` downloading from Windows Update (log 23:22:55 to about 23:33). Logon of the desktop after about 9 minutes. Total until Hyper-V runs (E164): about 22 minutes. Disk after installation 32 GB of a 256 GB qcow2 (sparse).

Pitfalls:
- A wrong key (a typo in the GVLK) stops setup on the product key page; a correct GVLK goes through.
- Booting the Windows ISO again with the answer-file ISO attached starts a new unattended install that wipes disk 0 at once (lost one installation this way while trying to reach a recovery prompt with Shift+F10). For repairs, boot the ISO without the answer medium.
- `sendkey` sends US scancodes; the guest keyboard is German (y/z swapped, `/` is shift-7, `{` `}` `\` need AltGr). A small mapping helper was needed for typing in recovery.
- Files copied from the CD keep the read-only attribute (`attrib -R` before overwriting them over `scp`).
- Windows PowerShell 5.1 hands a JSON array from `Invoke-RestMethod` down the pipeline as one object: `(Invoke-RestMethod url) | ForEach-Object { $_ } | Where-Object ...`.
- Scripts run over SSH need `powershell -ExecutionPolicy Bypass -File`; the default policy blocks `.ps1`.
- The host's kernel logs `x86/split lock detection: #AC: CPU n/KVM/... took a split_lock trap` now and then (12 lines in a day). Throttling is off on this host (`/proc/sys/kernel/split_lock_mitigate` = 0, CachyOS default), so the trap only warns; `split_lock_detect=off` would not change the speed (E166).


## E164 Nested Hyper-V in the Windows 11 guest starts only when nested MBEC or CET is hidden from the guest (kernel 7.3.9)

- Result: refuted for the plain `-cpu host` family (every such variant fails); confirmed with `-vmx-mbec` (or `-cet-ss,-cet-ibt`)
- Checked on: 2026-12-20, test machine i7-1370P (13th gen, hybrid: P-cores = CPUs 0-11, E-cores = 12-19), CachyOS kernel 7.3.9 (`kvm_intel` nested=Y, mbec=Y, cet=Y, `CONFIG_KVM_HYPERV=y`), QEMU 11.1.4, Windows 11 Pro 26300.9457
- By: experiment
- Status: valid

Symptom: after the Hyper-V features are enabled and Windows reboots, the boot manager starts and the guest resets within about 3 s, again and again; after two tries Windows shows "Ihr Gerät ist auf ein Problem gestoßen und konnte nicht repariert werden" (automatic repair). No blue screen stays visible even with `CrashControl\AutoReboot=0`, so the reset happens in the hypervisor loader, before the Windows kernel. Host side: no message in `dmesg` (also with `kvm_intel.dump_invalid_vmcs=Y`); tracing `kvm_exit` for VMX instructions (reasons 19-27, i.e. VMCLEAR..VMXON) and triple fault, plus `kvm_nested_vmenter`/`_failed`, showed not a single VMXON or nested entry during a failed boot, while a working boot shows hundreds of thousands of VMRESUME. So the guest's hypervisor gives up before it enters VMX operation: a check of the virtual CPU, not a nesting failure in KVM. `bcdedit /set {default} hypervisorlaunchtype off` from the recovery prompt makes the same disk boot again (launch is what fails). `kvm.ignore_msrs=1` changed nothing.

Method: a clean base installed by E163 that powers off before Hyper-V is enabled (disk, OVMF vars, TPM state kept read-only). Per variant: qcow2 overlay on the base plus copies of vars and TPM state, boot with the variant, enable the three features over SSH under that variant, reboot, and wait 360 s for SSH. Success = SSH back, `Win32_DeviceGuard.VirtualizationBasedSecurityStatus` = 2, and a Generation 2 probe VM (`New-VM -NoVHD; Start-VM`) reaches `Running`.

`MINE` = `host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_time,hv_vpindex,hv_synic,hv_stimer,hv_tlbflush,hv_ipi,hv_frequencies`; `GUIDE` = the user's guide line `host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_vpindex,hv_runtime,hv_synic,hv_stimer,hv_frequencies,hv_tlbflush,hv_ipi,hv_evmcs` plus `hv_time`; "pin12" = `taskset -c 0-11` and `-smp 12,sockets=1,cores=6,threads=2 -m 16G`; "pin4" = `taskset -c 0-11 -smp 4 -m 8G`.

| Variant | TPM | Result |
|---|---|---|
| GUIDE exactly as given (without `hv_time`), with or without `vmx=on`, pinned or not | tis | QEMU refuses to start: "Hyper-V synthetic timers (hv-stimer) requires Hyper-V clocksources (hv-time)" |
| MINE, 16 vCPUs, unpinned | crb | fails (reset loop, repair) |
| MINE, pin12 | crb | fails |
| GUIDE, pin4 | tis | fails |
| GUIDE with `vmx=on`, pin4 | tis | fails |
| GUIDE, pin12 | tis | fails |
| GUIDE, 4 vCPUs, unpinned | tis | fails |
| `host,hv_passthrough`, pin12 | tis | fails |
| `host` (no enlightenments), pin12 | tis | fails |
| MINE + `hv_evmcs`, 16 unpinned (first install) | crb | fails |
| `host,hv_passthrough,level=30,-waitpkg` (Proxmox forum), 16 unpinned, with and without `kvm.ignore_msrs=1` (on a disk already through repair) | crb | fails (hangs or loops) |
| `host`, `host,hv_passthrough` pin4 / 16 unpinned (disk already through repair) | tis/crb | fail |
| MINE + `-vmx-mbec`, pin12 | crb | works |
| MINE + `-vmx-mbec`, 16 unpinned | crb | works |
| MINE + `-cet-ss,-cet-ibt`, pin12 | crb | works |
| MINE + `-cet-ss,-cet-ibt`, 16 unpinned | crb | works |
| GUIDE + `-vmx-mbec,-cet-ss,-cet-ibt`, pin12 | tis | works |
| GUIDE + `-vmx-mbec`, 16 unpinned | crb | hypervisor up (VBS 2); probe VM raced the start of the management service |
| `host,-vmx-mbec`, 16 unpinned | crb | hypervisor up (VBS 2); probe raced the management service as above |
| Complete fresh install under MINE + `-vmx-mbec`, pin12, 32 GB, Hyper-V enabled by the first-logon script | crb | works: VBS 2, probe VM Running, 22 min from empty disk |

Consequence: the CPU model must hide nested MBEC (`-vmx-mbec`); hiding CET instead also works. Neither pinning to P-cores, the vCPU count, the TPM interface, `hv_evmcs`, `hv_runtime`, `vmx=on`, `hv_passthrough`, `level=30`, `-waitpkg` nor a clean installation changed the outcome; the `-vmx-mbec` variant works pinned and unpinned. `vmx-mbec` (mode-based execute control, which Hyper-V uses for memory integrity) and nested CET are offered to guests by recent kernels (`kvm_intel` parameters `mbec` and `cet`, both Y here); which of the two the Windows loader trips over in combination was not narrowed down further, since hiding either suffices. Alternative on the host side, not tried: loading `kvm_intel` with `mbec=0`, which would affect all VMs. The chosen line for the experiment VM is `-cpu host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_time,hv_vpindex,hv_synic,hv_stimer,hv_tlbflush,hv_ipi,hv_frequencies,-vmx-mbec`, pinned to CPUs 0-11 with 12 vCPUs (6 cores x 2 threads), because the hybrid CPU's P- and E-cores report different CPUID data; that pinning is a precaution, not shown to be needed. Whether Linux guests with nested KVM (the development VMs of phase 42) are affected was not tested; they do not use the Windows loader.

Pitfalls:
- `/sys/module/kvm_intel/parameters/nested` shows booleans as `Y`/`N`; `nested=1` on the module line and `Y` in sysfs are the same setting.
- A one-time boot entry (`bcdedit /bootsequence`) with the hypervisor on is retried after every failed launch, so a failing entry cannot be tried safely that way; use disk overlays.
- After enabling the features, Windows sets `hypervisorlaunchtype Auto` itself at the completing reboot even if it was set to Off before.
- After a failed launch, later boots go straight to "Diagnose des PCs wird ausgeführt"; the recovery prompt is under Problembehandlung, Erweiterte Optionen, Eingabeaufforderung (arrow keys and Enter via `sendkey`).


## E165 The Windows end-to-end suite runs in the Windows 11 KVM guest: tools, WSL2, build and dev service unattended; most failures are slowness

- Result: confirmed with limits: the whole suite runs at the second nesting level (Hyper-V VMs inside the KVM guest); run 3: 4 h 49 min, 232 PASS, 16 FAIL lines (10 failing leaf tests), 1 SKIP, against 87 min and 249 PASS on the user's PC. Rerun alone, 6 of the 10 pass; the 4 that fail again fail by deadlines that a slow nested guest misses (see below). The run time is the problem, and E166 shows most of it is a missing CPU flag.
- Checked on: 2026-12-20, test machine (as E163/E164), guest Windows 11 Pro 26300.9457, 12 vCPUs pinned to CPUs 0-11, 32 GB, `-cpu` = E164 line with `-vmx-mbec`, repository `wcc/milestone-2` at 9624feb
- By: experiment
- Status: valid

Steps after E163/E164, all over SSH without a person (scripts beside the experiment: `guest/tools.ps1`, `guest/wsl.ps1`, `guest/run-interactive.ps1`; the whole chain is `create-vm.sh <vm dir>`, written afterwards from these steps and not run end to end once as a whole):
- Dev tools (SPEC "Machine prerequisites") into `C:\tools` and the machine PATH: Go 1.27.5, Node 24, Task, golangci-lint, hcloud, OpenTofu, MinGit, .NET 10 SDK (`dotnet-install.ps1`), WiX 7 with extensions and its EULA acceptance: 299 s.
- WSL2: the inbox `wsl.exe` of this build is only a stub; `wsl --install --web-download` over SSH fails. Installing the MSI of the latest `microsoft/WSL` GitHub release (`msiexec /i wsl.<ver>.x64.msi /qn`, here 3.0.5.0, kernel 6.18.58.1) and then `wsl --install -d Ubuntu-24.04 --no-launch --web-download` works. Then user `hlab` with passwordless sudo, `wsl.conf` (systemd, default user), apt `rsync borgbackup smbclient lftp curl`, `uv` with `ansible-core` 2.22.1 and collection `hetzner.hcloud` 7.3.0: 160 s.
- Clone (`git clone --branch wcc/milestone-2`), `task build` 485 s, `scripts\dev-setup.ps1` elevated over SSH (service `hlab-dev` registered), account added to Hyper-V Administrators by SID `S-1-5-32-578` (the group name is localised), one reboot so the limited token carries the group.
- `task e2e` refuses an elevated shell and hlabd needs a logged-on console user, so the suite runs in the auto-logged-on desktop session: a scheduled task with `LogonType Interactive`, `RunLevel Limited`, started over SSH, writing the log and the exit code to files (`run-interactive.ps1`). A `-run` pattern with `^` and `|` must go into a `.cmd` file with the pattern in double quotes; inline in the task's command line `cmd` eats them.

Run 1 (aborted, 2 h 27 min, 145 of 159 started sections ended): mostly `412 resource_unavailable: 40 GB more disk are needed; 1 GB are free beyond the reserve` from hlab's own disk accounting (C: had about 200 GB free of a 256 GB disk), and a Windows Update restart at 06:02 (event 1074 by MoUsoCoreWorker) killed the run; afterwards processes failed with 0xc0000142 until reboot. Fixes before run 3: disk grown to 1 TiB virtual (`qemu-img resize`, `reagentc /disable`, recovery partition removed, C: extended, `reagentc /enable`; 975 GB free), policies `HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU` `NoAutoUpdate=1` and `NoAutoRebootWithLoggedOnUsers=1`; Windows had switched on BitLocker device encryption by itself (protection off, but encrypted): `Disable-BitLocker C:` and `HKLM\SYSTEM\CurrentControlSet\Control\BitLocker PreventDeviceEncryption=1`. The answer file now sets these three values in `specialize`. Then `uninstall-cleanup` and `dev-setup.ps1` again for a clean dev cloud.

Run 3 (`task e2e -- -v -timeout 360m`, 06:56 to 11:46, `go test` 17337 s): 232 PASS, 1 SKIP (CAT-03: no hcloud context "HLab", expected without the user's context), failing leaves and their rerun alone (`-run` on exactly these, 40 min):

| Test | Run 3 message | Alone | Class |
|---|---|---|---|
| FAULT-11 restored smb/sftp/webdav from WSL | `smbclient`/`sftp`/WebDAV from WSL2 exit 1/255 right after the fault ended | pass (all 18 leaves) | product defect, see E167 |
| UI-19 | console page not found within the test's own 30 s | pass | test defect, see E170 |
| SRV-16 | `the server needs 4096 MB RAM; 0 MB are free beyond the reserve` | pass | load: 32 GB guest full with the parallel rows |
| SRV-23, SRV-24 centos-stream-9 | `no adapter with MAC ... in the guest: condition not met within 5m0s` | pass | slowness |
| SRV-23, SRV-24 fedora-44 | `ssh root@198.19.0.x: condition not met within 10m0s`, connection timed out | fail again; pass with the CPU line of E166 | slowness |
| SRV-11 | `ssh root@... into rescue with the returned password: condition not met within 5m0s`, `Permission denied (publickey,password)` while key login works | fail again; pass with the CPU line of E166 | slowness: the key comes in cloud-init's init stage, the password (`chpasswd`, `ssh_pwauth`) in the later config stage |
| CLI-01/servers | `hcloud server reboot`: `InitiateShutdown of vm ... returned 32768` | fail again; pass in the full run with the CPU line of E166 | slowness against a product deadline: hlab asks the guest's shutdown integration service for 2 min (`guestReadyTimeout` in `internal/platform/hyperv`); the guest powered on just before was not that far after 2 min |

No failure points at nesting as such (no VM that would not start, no hypervisor error), and apart from FAULT-11 (E167) none is a product defect: all ten pass alone with the CPU line of E166; CLI-01's 2-minute limit in hlab is the one place where a slow host meets a fixed deadline in the product itself, which a slow real PC could meet as well. The tests were not changed.

Address ranges: the guest's own network is QEMU's user network 10.0.2.0/24 and hlab's public range 198.19.0.0/16 with gateway 172.31.1.1 exists only inside the guest, so it cannot collide with the host's dev service (`hlab-dev` on the host was inactive and not touched). DNS in the guest goes through 10.0.2.3 to the host's resolver (see E161 for the Linux side).

Resources: guest 32 GB RAM (about 20 GB free during run 1, full in run 3 at the peak: SRV-16), 12 vCPUs, about 43 % guest CPU during run 1. Disk: clean base after installation 27 GB; the e2e VM 90 GB used of 1 TiB virtual after three runs; hlab demands 40 GB free beyond its reserve per server creation, so the virtual disk must be far larger than the space actually used. Installation to Hyper-V running 22 min, tools and WSL 8 min, build 8 min, dev setup and reboot about 3 min: about 45 min from the ISO to the first `task e2e`.

Recreation and templates: `make-media.sh` (answer ISO, Secure Boot vars, disk) and `start-vm.sh <dir> install` give an installed guest with Hyper-V; `create-vm.sh` chains the remaining steps. A template works as a qcow2 backing file: `~/vm/win11-clean/base.qcow2` (installed, SSH, no Hyper-V, read-only) with its `base-vars.fd` and `base-tpm` served as base for all E164 overlays; vars and the TPM directory must be copied together with the overlay, because the TPM state belongs to that Windows (BitLocker, Windows Hello). Unactivated Windows (generic key only) worked for all of this.

Pitfalls:
- Windows Update restarts the guest during a long run unless the policies above are set; the default active hours do not protect a run at night.
- Windows 11 switches on device encryption by itself on a TPM machine; disk resizes and copies of the VM then depend on the TPM state.
- hlab's disk check counts the free space of the data folder's drive: a 256 GB guest disk is too small for the suite.
- A `Start-Process ssh -NoNewWindow` from a script started with `powershell ... 2>$null` hangs until killed when its stderr is not redirected; redirect both streams to files.
- `Select-String`/`Get-Content` on the live e2e log over SSH can take minutes when the guest is loaded; copy the log with `scp` instead.


## E166 Most of the slowness of the nested Windows guest is missing Hyper-V enlightenments: an explicit flag list (or `hv_passthrough`) makes server boots 2.5 to 3 times faster

- Result: confirmed: 3 servers at once are reachable by SSH after 90 s instead of 236 s, reboots take 50 s instead of 160 s, and the full Windows suite takes 1 h 55 min instead of 4 h 49 min ("Full run" below)
- Checked on: 2026-12-20, test machine and guest as E165, QEMU 11.1.4, kernel 7.3.9
- By: experiment
- Status: valid

Why Windows is slower than Linux on the same host: the Linux suite runs its servers as first-level KVM VMs; in the Windows guest they are Hyper-V VMs inside a KVM VM, so every exit of a server goes to the host's KVM first and is passed on to the guest's Hyper-V and back. The host counters (`/sys/kernel/debug/kvm/<qemu pid>-*/exits` and `nested_run`, sampled 60 s, `kvmrate.sh`) during the rerun of E165 showed 512,000 exits/s and 197,000 nested VM entries per second for the guest (no comparison measured on a guest without nesting). Compute inside a server runs at native speed (`sum(range(30000000))` in Python: 0.34 to 0.63 s in the server, 0.8 s on the host); the cost is in boots, interrupts, timers and TLB flushes. `perf` is not installed; the debugfs counters replaced `perf kvm stat`.

Benchmark (`guest/bench.ps1`, after a fresh boot of the guest with the variant): `hlab cloud start`, then one `hcloud server create --type cx23 --image ubuntu-24.04` and the time from the create command until `ssh root@<ip> echo ok` answers, then `systemd-analyze` and a direct-I/O `dd` of 1 GiB inside the server. `MINE` as in E164, always with `-vmx-mbec`, 12 vCPUs pinned to 0-11 unless noted.

| Variant | create to SSH | server kernel + userspace boot | server dd | guest write-through |
|---|---|---|---|---|
| A: MINE (the line of E164, used for run 3) | 84 s (second sample) | 12.8 + 30.9 s | 1.6 GB/s | 653 to 801 MB/s |
| B: MINE + `hv_runtime,hv_evmcs` | 70 s | 10.1 + 26.3 s | 2.0 GB/s | 760 MB/s |
| C: MINE with `-cet-ss,-cet-ibt` instead of `-vmx-mbec` (MBEC stays visible) | 123 s | 19.8 + 50.2 s | 1.3 GB/s | 739 MB/s |
| D: `host,hv_passthrough,-vmx-mbec`, two samples | 46 s, 38 s | 6.5 + 21.0 s, 4.5 + 15.4 s | 2.4, 3.2 GB/s | 1122, 1058 MB/s |
| E: MINE, 16 vCPUs unpinned | 124 s | 17.6 + 52.0 s | 1.0 GB/s | 687 MB/s |
| F: MINE, 8 vCPUs pinned | 114 s | 17.4 + 47.3 s | 1.1 GB/s | 748 MB/s |
| G: MINE, disk `cache=writeback,aio=threads` instead of `cache=none,aio=native` | 116 s | 19.0 + 47.1 s | 1.2 GB/s | 722 MB/s |
| H: MINE + `hv_runtime,hv_evmcs,hv_emsr_bitmap,hv_tlbflush_direct,hv_tlbflush_ext,hv_stimer_direct,hv_xmm_input,hv_apicv,hv_reenlightenment` | 42 s | 5.6 + 18.7 s | 2.9 GB/s | 1092 MB/s |
| I: MINE + `hv_evmcs,hv_emsr_bitmap,hv_tlbflush_direct` | 91 s | 12.9 + 35.5 s | 1.8 GB/s | 793 MB/s |
| J: as D, 16 vCPUs unpinned | 47 s | 6.3 + 20.8 s | 3.1 GB/s | 882 MB/s |
| K: MINE + `hv_apicv` | 113 s | 17.2 + 49.5 s | 1.2 GB/s | 796 MB/s |
| L: MINE + `hv_stimer_direct` | 112 s | 18.0 + 46.3 s | 1.3 GB/s | 817 MB/s |

The samples of the same line scatter (A 84 s, and C, E, F, G, K, L, which differ from A only in details, 112 to 124 s), but H, D and J (38 to 47 s, server kernel 4.5 to 6.5 s instead of 13 to 20 s) are apart from all others. Three servers at once (`guest/bench3.ps1`, as the suite's three server slots): A all three reachable after 236 s (201, 232, 234), `hcloud server reboot` of all three back after 160 to 164 s, server boot 25.1 + 58.1 s; H after 90 s (79, 88, 76), reboots 48 to 53 s, server boot 7.3 + 18.3 s.

What was looked at and did not matter:
- Hiding CET instead of MBEC (C), so that MBEC stays usable for the guest's memory integrity: not faster. Memory integrity (HVCI) is not running in the guest anyway (`Win32_DeviceGuard.SecurityServicesRunning` = 0, VBS 2 only because the hypervisor runs), so there was nothing to switch off.
- vCPU count and pinning (E, F, J): no clear effect; pinning to the P-cores stays a precaution.
- Disk cache mode (G): no effect; guest and server disks are not the bottleneck (guest 650 to 1100 MB/s write-through, server 1 to 3 GB/s direct). A virtio disk was not tried (virtio-win is not in the official Arch repositories, and the inbox NVMe driver is fast enough).
- Huge pages: transparent huge pages already back most of the guest (KVM `pages_2m` 10,000 to 20,000, i.e. 20 to 40 GB in 2 MB pages); explicit hugetlbfs was not tried. No memory balloon device is attached.
- Split lock: the host has `kernel.split_lock_mitigate` = 0, so a split lock in the guest only logs a warning and is not throttled; `split_lock_detect=off` would not change the speed. No reboot of the host was done.
- `hv_apicv` alone (K), `hv_stimer_direct` alone (L), and `hv_evmcs,hv_emsr_bitmap,hv_tlbflush_direct` (I, the flags documented for nested Hyper-V) are not enough; the gain needs the full list of H. Which of the remaining four (`hv_runtime`, `hv_tlbflush_ext`, `hv_xmm_input`, `hv_reenlightenment`) or which combination does it was not narrowed down.

Full run with H (run 4, same guest, 32 GB, 12 vCPUs pinned; 15:42 to 17:39, `go test` 6909 s = 1 h 55 min instead of 4 h 49 min): 209 PASS, 1 SKIP (CAT-03), failing leaves: 28 image rows of SRV-23/SRV-24, SRV-02 and SRV-11 all with `the server needs 4096 MB RAM; 2400 MB are free beyond the reserve` (the faster run keeps more servers alive at once and the 32 GB guest runs out of memory; hlab's own check, no crash), FAULT-11 restored from WSL (three leaves, as in run 3) and UI-19 (as in run 3). CLI-01/servers, which failed twice before, passed. Rerun of exactly the failed rows alone under H (`-run "^TestE2E$/^(FAULT-11|SRV-02|SRV-11|UI-19|SRV-23|SRV-24)$"`, 36 min): 61 PASS, 0 FAIL, including fedora-44 and the rescue password of SRV-11, which had failed alone under A. So the remaining failures of a full run are guest memory (more than 32 GB needed; 48 GB is the next size to try, not tried), a product defect (FAULT-11 from WSL2, E167) and a test defect (UI-19, E170).

Consequence: the CPU line for a Windows guest with Hyper-V is H, written out explicitly rather than `hv_passthrough` (passthrough copies whatever the host kernel offers, the same risk as MBEC in E164):
```
-cpu host,hv_relaxed,hv_vapic,hv_spinlocks=0x1fff,hv_time,hv_vpindex,hv_synic,hv_stimer,hv_tlbflush,hv_ipi,hv_frequencies,hv_runtime,hv_evmcs,hv_emsr_bitmap,hv_tlbflush_direct,hv_tlbflush_ext,hv_stimer_direct,hv_xmm_input,hv_apicv,hv_reenlightenment,-vmx-mbec
```
H was measured on the guest whose Hyper-V was already switched on under A; a fresh install directly under H was not done (E164's fresh install used A; the extra flags are only enlightenments, `-vmx-mbec` is what the start of Hyper-V needs).

Pitfalls:
- One sample per variant is not enough: the same line gave 84 s and 124 s on different boots. Compare only differences well beyond that spread, or take several samples.
- In PowerShell, a `foreach ($n ...)` loop variable and a `[int]$N` script parameter are the same variable (names are case-insensitive): the loop fails with a conversion error.
- Run measurements right after the guest's boot settled (here 60 s after SSH answers) and with the cloud stopped before, so every sample includes the same `hlab cloud start`.


## E167 WSL2 cannot reach the servers when WSL starts for the first time after a Windows boot and the cloud is already running

- Result: confirmed as a product defect (breaks HOST-03 and makes FAULT-11 `restored/*/wsl` fail); an idle stop or `wsl --shutdown` is not the trigger
- Checked on: 2026-12-20, test machine, guest of E163 to E166 with 48 GB and the CPU line of E166, Windows 11 Pro 26300.9457, WSL 3.0.5.0 (NAT), product code at 9624feb
- By: experiment
- Status: valid

Method: `Get-NetIPInterface -AddressFamily IPv4` for `vEthernet (WSL*`, then TCP port 22 of a server from WSL2.

| Case | WSL adapter | Forwarding | WSL2 to server:22 |
|---|---|---|---|
| WSL first started after the cloud | created now | Disabled | timeout |
| then forwarding enabled by hand | same | Enabled | works at once |
| adapter exists at cloud start (WSL VM running or stopped) | same | Enabled by the start | works |
| `wsl --shutdown`, idle stop or `Restart-Service WSLService`, then restart | same index, GUID, subnet | stays Enabled | works |
| WSL's HNS network removed, then WSL started | new GUID, same index and subnet | Disabled | timeout |

Cause: `upScript` (`internal/hostnet/windows/scripts.go`) enables forwarding only on adapters that exist while the cloud starts, and `WatchWSL` (`internal/hostnet/windows/hostnet.go`) is an empty stub that nothing calls. After a real guest reboot FAULT-11 failed in exactly the three `restored/*/wsl` leaves; with the watcher of E168 and the adapter removed beforehand the unmodified test passed all 18.

Repeat without a reboot (elevated, cloud running): `wsl --shutdown; Get-HnsNetwork | ? Name -like 'WSL*' | Remove-HnsNetwork`, then start WSL and connect to a server.

Not tested: whether sleep, hibernation, a WSL update or an HNS restart recreates the adapter.

Pitfalls: `wsl -- bash -c '...$x...'` expands `$` twice (use `wsl -e` or a script file); `hlab cloud stop` returns before the stop is finished, wait for `state: stopped`.

## E168 `NotifyIpInterfaceChange` shows a SYSTEM process the new WSL adapter in time for the first connection

- Result: confirmed
- Checked on: as E167, Go 1.27.5, `golang.org/x/sys` v0.50.0
- By: experiment (Go program run as SYSTEM through a scheduled task, not as a real service)
- Status: valid

```go
// callback: func(ctx uintptr, row *windows.MibIpInterfaceRow, typ uint32) uintptr; typ 0 param, 1 add, 2 delete, 3 initial
windows.NotifyIpInterfaceChange(windows.AF_INET, windows.NewCallback(cb), nil, true, &h)
// on a channel reader, outside the callback:
row := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceLuid: luid}
windows.GetIpInterfaceEntry(&row)
row.ForwardingEnabled = 1; row.SitePrefixLength = 0
// iphlpapi.dll SetIpInterfaceEntry(&row): not in x/sys, load it with NewLazySystemDLL
// alias: iphlpapi.dll ConvertInterfaceLuidToAlias, prefix "vEthernet (WSL"
```

Observed: the `add` event comes 1.6 to 1.7 s after `wsl` is called, with the final alias; the repair took 4 ms and no later event reset it; WSL's first command runs 4.7 to 8.4 s after the event. A connection made as WSL's very first command worked in 3 of 3 rounds with the repair and timed out without it. Forwarding enabled 4 s and 9 s late gave connection times of 1.1 s and 11.2 s.

Consequence: use the event, not a 30 s poll (the ssh checks give up after 10 s).

Not tested: leaving out `SitePrefixLength = 0`, the latency of `Set-NetIPInterface` through PowerShell.

Pitfall: an adapter that appeared after `Up` is not in `hostnet-restore.json`, so it stayed `Enabled` after `hlab cloud stop`; its previous value must be recorded before forwarding is enabled.

## E169 FAULT-11 `blocked/*/wsl` passes for the wrong reason when WSL2 has no forwarding

- Result: confirmed
- Checked on: as E167, after a real guest reboot
- By: experiment (each access tried once just before the fault was set)
- Status: valid

Before the fault sftp, smb and webdav worked from server and host, and failed from WSL2 (after 10, 5 and 30 s); all `blocked/*/wsl` leaves then passed. `testFAULT11` (`test/e2e/fault_net_test.go`) sets the fault without first checking that the accesses work; requiring every `works()` to succeed once before it makes the row fail with the real cause.

## E170 UI-19 fails when the page fixture picks the console window UI-15 left open

- Result: confirmed as a test defect; the tray works
- Checked on: as E167, Wails v3.1.0
- By: experiment (UI-15 and UI-19 repeated 8 times with a fresh tray each)
- Status: valid

UI-15 ends with Playwright's `win.close()` (`ui/frontend/tests/e2e/serverconsole.spec.ts`), which does not close the Wails window (10 s limit, error swallowed). UI-19 connects anew, and the `page` fixture (`ui/frontend/tests/e2e/fixtures.ts`) takes the first page on the tray's origin, in varying order. If that is the console window, the fixture navigates it to the project list, "Console" only focuses the same window, and no page has the console route. Original fixture: 4 of 8 rounds had the console page first, and those 4 failed. Fixture skipping `#/server-console/`: 8 of 8 pass.

```ts
context.pages().find((p) => p.url().startsWith(appOrigin) && !p.url().includes("#/server-console/"))
```

The `waitForEvent` predicate below it needs the same filter (not tested). `WM_CLOSE` (the X button) closed window, tray entry and page in 8 of 8 rounds.

Repeat: `task e2e -- -v -run "^TestE2E$/^(UI-15|UI-19)$"`, several times.

## E171 A fresh Windows 11 VM is built from the ISO by one command, up to an answering dev service, in 48 minutes

- Result: confirmed (one run from start to end without a retry); the fixed WSL step of E173 has not yet run inside a complete create
- Checked on: 2026-12-20, test machine (CachyOS, kernel 7.3.9, i7-1370P, 62 GB), QEMU 11.1.4, swtpm 0.10.2, ISO `Windows11_Client_x64_de-de_26300_9457.iso`, CPU line of SPEC.md, 48 GB, 12 vCPUs pinned to 0-11, 1 TiB sparse qcow2, repository at 5ca43b5
- By: experiment (scripts `create-vm.sh`, `lib.sh`, `guest/*.ps1` beside the experiment)
- Status: valid

`create-vm.sh <new vm dir> <repo>` refuses a folder that already has a disk and writes `vm.env` (`MEM=48G`), the SSH key, a generated password file (`openssl rand -hex 10`, mode 600) and `stages.log`.

| Stage | Time |
|---|---|
| media (answer ISO, Secure Boot vars, disk) and QEMU start | 17 s |
| unattended install until SSH answers (about 10 min of it `Add-WindowsCapability OpenSSH.Server`) | 1235 s |
| first-logon script enables Hyper-V and restarts; done when VBS = 2, `vmms` Running and explorer runs | 68 s |
| tools (`tools.ps1`, then a PATH check of go, node, task, golangci-lint, hcloud, tofu, git, dotnet, wix) | 330 s |
| WSL2 (`wsl.ps1`, then a check of ansible, the collection, rsync, borg, smbclient, lftp, curl) | 193 s |
| restart | 35 s |
| commit handover (E172) and `task build` from scratch | 516 s |
| `dev-setup.ps1` over SSH (elevated) | 4 s |
| first `hlab cloud start` unelevated in the desktop session, API answers 401 without a token, stop, wait for the service to stop | 471 s |
| total | 2869 s = 48 min |

Tools and WSL are wrapped in three tries; none was needed. The install passed directly under the full CPU line at 48 GB.

Pitfalls:
- With `set -e`, a command substitution running ssh while the guest restarts ends the script silently: write `b=$(boot_id) || b=` and use `set -E` so the ERR trap fires inside functions.
- Wait for a restart by comparing `LastBootUpTime.Ticks` before and after; waiting for "SSH down, then up" races.
- Wrap every ssh call in `timeout`; `ConnectTimeout` does not bound a hanging session.
- Check the WSL tools again after the restart that follows the WSL install (E173).

## E172 A commit that is not pushed reaches the guest as a git bundle, for the first checkout and for an existing checkout with build output

- Result: confirmed
- Checked on: as E171, MinGit 2.56.1 in the guest
- By: experiment (`handover.sh`, `guest/checkout.ps1`)
- Status: valid

Host: `git -C <repo> bundle create <vm>/commit.bundle HEAD` (full history, 6.3 MB), then `scp` of the bundle and `checkout.ps1` to `C:\hlabsetup\`. Guest, unelevated in the desktop session so `.git` belongs to the user: stop a running dev cloud and wait until the service is Stopped (it holds `bin\hlabd.exe`); `git init` if there is no `.git`; `git fetch -q --no-tags <bundle> '+HEAD:refs/heads/handover'`; `git checkout -q --force --detach <sha>`; `git clean -fdq` (ignored build output stays); `git rev-parse HEAD` must equal the sha.

Observed: first checkout 35 s, then `task build` about 500 s. Second handover of a local-only commit with Go and CSS changes and a deleted file, over a checkout with a changed tracked file and an untracked file, with the cloud running: both leftovers discarded, 28 s, incremental `task build` 126 s, `go version -m bin\hlabd.exe` shows the new `vcs.revision` and `vcs.modified=false`.

Pitfalls: `git bundle create` needs a ref, so bundle `HEAD`. Use `git init` plus `fetch` rather than `git clone`, so first and later checkouts take the same path.

## E173 A Windows restart within seconds of the WSL install leaves the new files in the distro empty

- Result: confirmed (a defect of the setup chain, not of hlab)
- Checked on: as E171, WSL 3.0.5.0, kernel 6.18.58.1, Ubuntu 24.04
- By: experiment
- Status: valid

Full run 1 failed 24 leaves (all of CLI-03, CLI-04/ansible, four of CLI-07 with an empty `ansible --version`; CERT-04 with the CA not removed). 6983 of 7006 files below `~/.local` and `~/.ansible` and 314 apt files below `/usr` and `/etc` (`/etc/ca-certificates.conf` among them) were empty: written 15 s before `Restart-Computer -Force`, which killed the WSL VM before ext4 wrote its delayed blocks. An empty executable runs as an empty shell script with exit 0.

Fix: `wsl.ps1` ends with `wsl -d <distro> -u root -- sync` and `wsl --shutdown`; the create chain checks ansible after the restart. After re-registering the distro this way, the rerun of CERT-04, CLI-03, CLI-04 and CLI-07 passed 27 of 28 leaves; the one left (CLI-07/storage_boxes, a cold storage VM timing out after 2 min in a rerun alone) passed in the next full run.

## E174 The full Windows `task e2e` at 48 GB is green in 2 h 49 min

- Result: confirmed: 248 PASS (220 leaves), 1 SKIP (CAT-03, no hcloud context "HLab"), 0 FAIL, exit 0; first green Windows run since ecf8fd4, covering phases 39 to F3
- Checked on: as E171, `task e2e -- -json -timeout 240m`, started 2026-12-21 02:06, with WSL started just before (see below)
- By: experiment (`rune2e.sh`, `report.py`, `guest/sampler.ps1`, `hostsample.sh`)
- Status: valid

Timing: 10126 s; setup (build and cloud start) 3 min 20 s, serial rows (LIFE, FAULT, UI) 42 min, parallel rows 2 h 10 min; longest rows SRV-23 and SRV-24 about 76 min each, SRV-02 71 min. Slower than E166's 1 h 55 min because the image rows now really run instead of failing for lack of RAM.

Memory: least free guest memory 15.7 GB of 48 GB (8 Hyper-V VMs, 26 GB assigned), so 48 GB is enough. Host MemAvailable never below 9.6 GB, QEMU RSS 49.3 GB, no real swapping.

FAULT-11 passed only because WSL was started (`wsl -d Ubuntu-24.04 -e true`) before `task e2e`, so its adapter existed at the cloud start (E167). Without it, right after a guest restart, API-01/wsl failed (`wsl.exe did not finish within 2m0s`). UI-19 passed in both runs (its failure of E170 is intermittent). No new product or test defect.

Repeat: `WARM=1 rune2e.sh <vm> full 16800 '-timeout 240m'`.

## E175 `go test -json` through `task e2e` gives a complete report, also after a build failure, a timeout or a guest restart

- Result: confirmed
- Checked on: as E171, Go 1.27.5 (guest), Task 3.55.0
- By: experiment (deliberate breakage in the guest's checkout only)
- Status: valid

`run-interactive.ps1` runs `call <cmd> > log 2>&1`, then `> done.tmp echo %errorlevel%` and a `move` to `.done`; it takes `-Hours` for the task limit. `report.py <log> <code>` keeps non-JSON lines as notes, collects `build-output` and `build-fail` events, classes every test by its last action (pass, fail, skip, or unfinished), and calls the run ok only with code 0, no failed, no unfinished test and no failed or missing package.

| Case | Exit code in .done | Log |
|---|---|---|
| all pass | 0 | `pass` package event |
| a test fails | 201 (task's code for any failed command) | `fail` per leaf with output |
| a test file does not compile | 201 | `build-output`, `build-fail`, package `fail` |
| the product does not compile (TestMain's `task build`) | 201 | no tests; compiler error in the package output |
| `-timeout` hit | 201 | `*** Test killed: ran too long`; running tests stay unfinished |
| guest restart during the run | no .done; the host sees the new boot time | log ends mid-line, every started test unfinished |
| task time limit reached | no .done; `LastTaskResult` 0x41306 | log cut off |

Pitfalls:
- `-timeout` counts from the start of the test binary, TestMain's build and cloud start (3 min or more) included; there is no teardown after a timeout. 240 m fits a 2 h 50 min run, under the 6 h task limit.
- `echo %errorlevel%> file` writes nothing (`0>` redirects handle 0): put the redirection first.
- task exits 201 for every failed command; use other codes on the host side for "deadline" and "aborted".
- Copy the log with scp and parse it on the host; `Select-String` over SSH on the live log is slow and fails on mixed lines.
- A host-side wait started as a Bash-tool background job was killed after 20 min while the guest task kept running; start it with `setsid nohup`.

## E176 `shutdown /s /t 0` over SSH ends QEMU and swtpm; the VM starts again with dev cloud data and TPM state intact

- Result: confirmed (3 shutdowns)
- Checked on: as E171
- By: experiment
- Status: valid

QEMU ended 8 s after the command with the cloud stopped and 15 s with it running; swtpm ended with it (`--terminate`). hlabd logged `cloud stopping reason=host_shutdown`, the appliance was Saved. The System log shows clean shutdowns (1074, 6006, 6005; no 41 or 6008); SSH answered 17 to 24 s after QEMU started. Afterwards `Get-Tpm` was ready and owned, VBS 2, BitLocker off, `hlab cloud start` worked unelevated, a project created before the shutdown was listed and the image cache (32 GB) was there.

Repeat: `shutdown /s /t 0` over SSH, poll `kill -0 $(cat qemu.pid)`, then `start-vm.sh <vm>`.

## E177 Task's `dotenv:` gives a real environment variable precedence in commands and ignores a missing file

- Result: confirmed with one trap
- Checked on: Task 3.55.0, scratch Taskfile with `dotenv: ['made-up.env', 'absent.env']`
- By: experiment
- Status: valid

| Case | `$HLAB_WINDOWS_ISO` in a command or script | `{{.HLAB_WINDOWS_ISO}}` template |
|---|---|---|
| only in the file | from the file | from the file |
| real variable set | real variable | from the file (the trap) |
| real variable set but empty | empty | - |
| `task x HLAB_WINDOWS_ISO=...` | from the file | from the command line |
| file missing | empty, exit 0, no message | - |
| task run from a subfolder | from the file (relative to the Taskfile) | - |

Parsing: `KEY=/a b.iso # comment` gives `/a b.iso`; `export KEY=` works; `$HOME`, `${HOME}` and `~` are not expanded (only variables of the same file); malformed lines are ignored silently. Every variable of `.env` reaches every task's commands.

Consequence: scripts read the environment variable, not the template; the value must be an absolute path; a missing or empty value must be caught by the script itself.

## E178 The dev service keeps working after a checkout of another commit and a rebuild, without elevated rights

- Result: confirmed for one change of commit; a commit that changes what `hlabd install --dev` registers was not tested
- Checked on: as E171/E172
- By: experiment
- Status: valid

`dev-setup.ps1` ran once. After the handover from 5ca43b5 to another commit (E172), the unelevated checkout, `task build` and a cloud start in the desktop session worked: service path `C:\Users\hlab\hlab\bin\hlabd.exe`, the new `vcs.revision`, API answered 401 after 94 s. The service uses `bin\hlabd.exe` of the checkout, so every rebuild takes effect at the next service start. A commit that changes the registration would need `dev-setup.ps1` elevated over SSH again (4 s).

## E179 Kubuntu 26.04.1 installs without a person through its own Calamares, driven over QMP with a preset configuration

- Result: confirmed with limits (one click and seven key presses on the installer's screens; layout-dependent)
- Checked on: 2026-12-22, test machine (CachyOS, kernel 7.3.9, i7-1370P, 62 GB), QEMU 11.1.4, edk2-ovmf (OVMF_CODE.4m.fd, no Secure Boot), `kubuntu-26.04.1-desktop-amd64.iso` (from cdimage.ubuntu.com, checked against the published SHA-256 sum), Calamares with `calamares-settings-kubuntu`
- By: experiment
- Status: valid

Boot: `-kernel /casper/vmlinuz -initrd /casper/initrd -append "systemd.debug_shell=ttyS0 --- quiet splash"`, extracted with `xorriso -osirrox on -indev <iso> -extract …`, with the ISO on `ide-cd`, a virtio disk, `-device VGA -device qemu-xhci -device usb-tablet -device usb-kbd`, `-chardev socket,id=s0,path=serial.sock,server=on,wait=off,logfile=serial.log -serial chardev:s0`, `-qmp unix:qmp.sock,server,nowait` and `-no-reboot`. On ttyS0 a root shell (debug-shell.service) waits without a login.

Before Calamares starts, over the serial shell:
- in `/etc/calamares/modules/users.conf`: `sed -i 's/^doAutologin: false/doAutologin: true/'`, and append `presets: {fullName: {value: X, editable: false}, loginName: {value: X, editable: false}}` and `hostname: {location: EtcFile, writeHostsFile: true, template: "<name>"}`;
- append `initialPartitioningChoice: erase` to `partition.conf`.

Then, through QMP: close the Welcome Center, double-click "Install Kubuntu 26.04" on the desktop, `alt-n` five times (Welcome, Location, Keyboard, Customize, Partitions; erase is preselected), click the password field, type the password, `tab`, type it again, `alt-n`, `alt-i` (Install), `ret` (Install Now). Calamares ran about 6 minutes and shows "All done." (`/root/.cache/calamares/session.log`). Then over the serial shell: `mount /dev/vda2 /mnt`, rbind dev/proc/sys/run, and in a chroot `apt-get install -y openssh-server`, the key and a sudoers file. `/etc/sddm.conf` had `[Autologin] User=… Session=plasma`. The installed system boots to Plasma (Wayland, autologin) with NetworkManager, systemd-resolved and the stub `resolv.conf`.

Pitfalls:
- Calamares reads its configuration at start: edit first. A duplicate YAML key breaks it.
- The window is fullscreen at first and changes size later. Use `alt-n` and `alt-i`, not fixed coordinates, for Next and Install.
- `poweroff` from the debug shell can hang on busy mounts: sync, then QMP `quit`.
- The live session starts the Welcome Center and the installer prompt. `pkill -f plasma-welcome` on the installed system.

Not shown: Calamares driven by Tab only, without the one click.

## E180 Linux Mint 27 installs without a person through its own live-installer engine, run from a script without its window

- Result: confirmed (second run; the first failed, see pitfalls)
- Checked on: 2026-12-22, as E179, `linuxmint-27-cinnamon-64bit.iso` (released 2026-12-18; from ftp5.gwdg.de, checked against Mint's `sha256sum.txt`), `live-installer` 2026.12.14.1
- By: experiment
- Status: valid

Mint 27 replaced Ubiquity with LMDE's live-installer, which has no answer file. Its engine (`/usr/lib/live-installer/installer.py`, classes `InstallerEngine` and `Setup`) is separate from the window. Boot: `/casper/vmlinuz` and `/casper/initrd.lz`, `boot=casper uuid=<from grub.cfg> username=mint hostname=mint quiet splash systemd.debug_shell=ttyS0 --`, 12 GB RAM. Script, run as root with `python3 -O` (the engine skips work when `__debug__` is set):

```
sys.path.insert(0,"/usr/lib/live-installer"); os.chdir(same); gettext.install("live-installer","/usr/share/locale")
import partitioning; from installer import InstallerEngine, Setup
s=Setup(); s.is_mint=True; s.oem_config=False; s.language="en_US"; s.timezone="UTC"
s.keyboard_model,s.keyboard_layout,s.keyboard_variant="pc105","us",""
s.real_name=s.username="tester"; s.hostname="mint-vm"; s.password1=s.password2=<from file>
s.autologin=True; s.automated=True; s.disk,s.diskname,s.grub_device="/dev/vda","vda","/dev/vda"
s.gptonefi=partitioning.is_efi_supported(); h=type("H",(),{})(); h.setup=s; partitioning.installer=h
e=InstallerEngine(s); e.set_progress_hook(print); e.set_error_hook(<collect>); e.start_installation(); e.finish_installation()
```

Output: GPT with a 513 MiB ESP, ext4 root, swapfile, a GRUB "Ubuntu" boot entry, "All done". `autologin-user=<user>` was written into `/etc/lightdm/lightdm.conf`, and `70-linuxmint.conf` sets `user-session=cinnamon`. The installed system starts Cinnamon on X11 (`Type=x11`; a Wayland session is installed but not the default) with autologin, NetworkManager and systemd-resolved. SSH is added by chroot as in E179. About 18 minutes.

Pitfalls:
- With 8 GB the live overlay `/cow` (half the RAM) filled during the copy, and rsync ended with code 11 ("system files could not be copied"). With 12 GB it stayed at 39 MB. The cause was not traced.
- debconf falls back to its Readline frontend, and a background job reading the serial tty stops (SIGTTIN). Run with `DEBIAN_FRONTEND=noninteractive`, stdin from `/dev/null`, under `setsid`.
- Without `s.oem_config` the engine logs "Failed to write the installation choices" (harmless).
- The engine is internal to Mint; check its fields after each Mint release.

## E181 Ubuntu 26.04.1 Desktop installs without a person with autoinstall from a NoCloud seed

- Result: confirmed
- Checked on: 2026-12-22, as E179, `ubuntu-26.04.1-desktop-amd64.iso` (from ftp.halifax.rwth-aachen.de because releases.ubuntu.com was slow, checked against the official SHA256SUMS)
- By: experiment
- Status: valid

Kernel `/casper/vmlinuz` and `/casper/initrd`, `autoinstall systemd.debug_shell=ttyS0 --- quiet splash`, plus a second CD `xorriso -as mkisofs -V CIDATA -J -R seed/` with `meta-data` and this `user-data`:

```
#cloud-config
autoinstall:
  version: 1
  identity: {realname: tester, username: tester, hostname: ubuntu-vm, password: "<openssl passwd -6>"}
  ssh: {install-server: true, allow-pw: false, authorized-keys: ["<key>"]}
  storage: {layout: {name: direct}}
  timezone: UTC
  late-commands:
    - "printf '[daemon]\\nAutomaticLoginEnable=true\\nAutomaticLogin=tester\\n' > /target/etc/gdm3/custom.conf"
    - "echo 'tester ALL=(ALL) NOPASSWD:ALL' > /target/etc/sudoers.d/90-tester"
  shutdown: poweroff
```

No prompt appeared. Progress is in `/var/log/installer/subiquity-server-debug.log`; QEMU ends at the poweroff. The run took under 23 minutes, including about 6 minutes of security updates that autoinstall always runs. Installed: GNOME on Wayland with autologin, the `ubuntu-appindicators@ubuntu.com` extension enabled, NetworkManager and systemd-resolved. `gnome-initial-setup` opens at first login: `touch ~/.config/gnome-initial-setup-done; pkill -f gnome-initial-setup`. (Not enough at later logins: see E203.)

## E182 CachyOS installs without a person with its own command-line installer in headless mode, after three repairs

- Result: confirmed with repairs (ext4 instead of btrfs; SSH through ufw; autologin for plasmalogin written by hand)
- Checked on: 2026-12-22, as E179, `cachyos-desktop-linux-261123.iso` (from cdn77.cachyos.org because iso.cachyos.org was slow, checked against the published SHA-256 sum), `cachyos-cli-installer-new` 0.13.1 (already on the ISO, binary `cachyos-installer`)
- By: experiment
- Status: valid

Boot: `/arch/boot/x86_64/vmlinuz-linux-cachyos` and `initramfs-linux-cachyos.img`, `archisobasedir=arch archisosearchuuid=2026-11-23-00-22-34-00 cow_spacesize=10G copytoram=n systemd.debug_shell=ttyS0`. Then `cachyos-installer --config /root/settings.json` (mode 600, in the live system only) with `{"install_type":"simple","headless_mode":true,"allow_auto_partition":true,"device":"/dev/vda","fs_name":"ext4","hostname":…,"locale":"en_US","xkbmap":"us","timezone":"UTC","user_name":…,"user_pass":…,"root_pass":…,"user_shell":"/bin/bash","kernel":"linux-cachyos","desktop":"kde","bootloader":"systemd-boot","autologin":true,"post_install":"/root/post.sh"}`. `post.sh <mountpoint>` runs on the live system after the install: `arch-chroot $1 pacman -S --noconfirm openssh`, `systemctl enable sshd`, key and sudoers. It is an online net install of about 12 minutes; the field list is in `docs/config.md` of the installer.

Pitfalls:
- With `fs_name: btrfs` pacstrap fails: `error: target not found: btrfs-assistant-git` (the 0.13.1 package list is out of date). ext4 works, but the default of the graphical installer is btrfs.
- CachyOS enables `ufw` (the test machine has it active too). SSH answers "Connection timed out during banner exchange" until `ufw allow 22/tcp` runs in `post.sh`.
- The display manager is `plasmalogin` (Plasma Login Manager 6.8.4, also on the test machine). The installer's autologin step does not configure it; write `/etc/plasmalogin.conf` with `[Autologin]`, `User=<user>`, `Session=plasma`.
- Result: Plasma on Wayland with autologin; NetworkManager and systemd-resolved both active, but `/etc/resolv.conf` is a regular 75-byte file (not resolved's stub link), as on the test machine.

## E183 Debian 13 Xfce by preseed (E158) also installs under UEFI; a backslash in `late_command` breaks the finish step

- Result: confirmed after a manual repair (the preseed's late command failed)
- Checked on: 2026-12-22, netboot `linux` and `initrd.gz` of trixie (checked against SHA256SUMS), OVMF, 4 GB, preseed of E158 with `passwd/user-password-crypted`
- By: experiment
- Status: valid

`printf "[Seat:*]\\nautologin-user=…"` inside `preseed/late_command` became a line break in the debconf value. Finish-install failed ("07preseed returned error code 2", "Illegal number") and the installer fell back to its main menu at priority critical; none of the late command had run. Write that file with two `echo` commands, never backslashes. After the repair the system starts Xfce on X11 with autologin (`/etc/lightdm/lightdm.conf.d/90-autologin.conf`), NetworkManager active, systemd-resolved inactive, and `/etc/resolv.conf` "# Generated by NetworkManager". About 19 minutes. Name resolution of hlab's names (TM-05) was not checked again.

## E184 The dev cloud runs one level deep in a Linux guest with plain `-cpu host`; SRV-01 passes

- Result: confirmed for one row
- Checked on: 2026-12-22, guest from the Arch cloud image (kernel 7.3.9-arch1), host `kvm_intel` nested=Y, mbec=Y, cet=Y, `-machine q35,accel=kvm -cpu host -smp 8 -m 24G`, 1 TiB qcow2 overlay, user networking, repository HEAD 92b23c7 brought in as a git bundle
- By: experiment
- Status: valid

In the guest `/dev/kvm` exists and `vmx` is shown. Setup steps: the CachyOS package list of `docs/development/setup.md` (`pacman -Syu`, about 6 minutes, two mirror retries); the `task` link and the Ansible collection; `task build` (143 s); `sudo scripts/dev-setup.sh`, then a new SSH login for the group.

`task e2e -- -run 'TestE2E/SRV-01$' -v`: SRV-01 PASS after 3 min 11 s, the package 698 s in all, including the first `hlab cloud start` with the 3 GB appliance download. `debpkg` fails at once: "podman is needed on the host". Run again with the cloud running (`go test -tags e2e ./test/e2e/... -run …`): SRV-01 17 s, package 37 s. The same on the test machine: SRV-01 12 s, package 30 s (about 1.4 times slower in the guest). The server VMs inside the guest run with `-cpu host` and KVM. No `-vmx-mbec` was needed; E164 concerns the Windows hypervisor loader.

Not shown: the developer guide's setup inside a Debian-family guest or a real CachyOS desktop guest; LUI-01 in a Plasma development VM.

## E185 The full Linux suite in the nested guest hangs after 107 rows; memory and disk of the part that ran

- Result: unclear; the run hung (test harness); capacity measured on the part that ran
- Checked on: as E184, `go test -tags e2e -count=1 -timeout 240m -p 1 -parallel 24 -json ./test/e2e/...`
- By: experiment
- Status: valid

107 rows passed. 15 failed for reasons of the headless guest, not of nesting: the UI and LUI-03 rows because Playwright's Chromium lacks `libnspr4.so` (the cloud image has no desktop), and LUI-01 because there is no Plasma session. 13 were skipped.

After 26 minutes no test made progress and hlabd got no API call for 17 minutes, with 3 idle server VMs alive. SIGQUIT stacks:
- 53 goroutines in `runImageCases` (SRV-23, SRV-24 and LHOST-11 across the image keys, `images_test.go:433/436`);
- 15 in `slotPool.acquire` (`server_test.go:205`; LHOST-04/isolation, SRV-07 and others);
- `sharedLB` stuck in a `sync.Once` (`lb_test.go:79`, from LDNS-04 through `startGate.row`).

All three server slots looked held by image fixtures while the rows that would release them waited. This looks like a harness deadlock, possibly linked to the start gates of phase 44, possibly triggered by the rows that failed early. Not traced further, and not tried directly on the test machine (the full run there on 8a703a0 was green).

Re-read in phase 42 (2026-12-22): at the dump no image fixture held a slot; SRV-15 and the SRV-12 snapshot fixture held one each, PIP-02 held the pool's `order` mutex waiting for 2 slots. SRV-15 had logged "live session does not answer SSH" 8 s before the SIGQUIT, after its 15-minute live-session wait, and was in its last 10-minute wait. So E185 was most likely a run stopped while SRV-15 waited legitimately (its live session not answering SSH in the nested guest), not a proven deadlock. Phase 42 still releases image fixtures no selected row needs at once, which removes a real deadlock of the same shape (an `extra` fixture holding its slot until LHOST-11 ends while a 2-slot request holds `order`).

Resources, sampled every 20 s over 40 minutes: at most 6842 MB used, at least 17180 MB available, 12 GB written to disk, load below 3 on 8 vCPUs. hlab refuses a server when available memory minus `reserve_ram_mb` (4096) is below the server's RAM, so a guest needs room for 4 GB plus 4 GB above the peak: 20 to 24 GB RAM, 8 vCPUs, a 1 TiB sparse disk; 2 such VMs at a time on 62 GB (3 at 18 GB not shown; several VMs in parallel not shown at all). Estimate: about 110 minutes per system plus 15 to 30 minutes of first downloads in a fresh VM (about 3 GB appliance plus one image per server image the tests use), 4 to 6 hours for all five.

## E186 QMP screenshots and QMP input operate the tray on Plasma Wayland, GNOME Wayland, Cinnamon X11 and Xfce X11; the icon is found by its colour

- Result: confirmed on four desktops (Kubuntu, Ubuntu, Mint 27, Debian 13); the KDE result stands for CachyOS (CachyOS VM not exercised)
- Checked on: 2026-12-22, VMs of E179 to E183, `-device VGA` (all desktops 1280×800), `usb-tablet`, `usb-kbd`, `hlab_0.0.0-1_amd64.deb` built from 92b23c7 with `task package:deb`
- By: experiment (Go helper with the standard library only: QMP over a unix socket, image/png)
- Status: valid

Commands:
- screenshot: `{"execute":"screendump","arguments":{"filename":"/abs/x.png","format":"png"}}`;
- pointer: `input-send-event` with `abs` x and y scaled to 0..32767 from the screenshot size, then `btn` down and up;
- keys: `send-key` with US qcodes.

The package was installed with `sudo apt-get install -y ./hlab_0.0.0-1_amd64.deb` over SSH, and the tray started with `systemd-run --user --unit=hlabtray /usr/bin/hlab-tray`. Every desktop's user manager had DISPLAY or WAYLAND_DISPLAY. The window opens at the first start on all four.

Finding the icon: close the window (`alt-f4`), then look for blobs of pixels within 60 (sum over R, G and B) of the icon blue `#2f6fdf` in the top and bottom 60-pixel strips. Each desktop gave one square blob:

| Desktop | Panel | Icon blob | Click | Result |
|---|---|---|---|---|
| Kubuntu, Plasma on Wayland | bottom, y 745-800 | 22×22 at (996,772) | right click | menu "Cloud stopped / Open HLab / Start cloud / Quit" |
| Ubuntu, GNOME on Wayland | top, y 0-32 | 16×16 at (1157,15) | left click | menu |
| Mint 27, Cinnamon on X11 | bottom, y 755-800 | 24×24 at (1097,779) | right click | menu |
| Debian 13, Xfce on X11 | top, y 0-40 | 22×22 at (1141,12) | right click | menu "Your user is not in the group hlab / Open HLab / Start cloud (disabled) / Quit" |

With the window open, the task-bar button and the pager also show blue blobs, so close the window first. A screenshot diff before and after starting the tray also finds the icon, but neighbouring tray icons shift and Plasma's translucent panel changes completely when a window opens. The notice ("Your user is not in the group hlab. Run this command, then log in again. `sudo usermod -aG hlab tester`") was shown and photographed on Xfce only. Not shown: the console window; the notice on KDE, GNOME and Cinnamon. `virtio-vga` needs the extra package `qemu-hw-display-virtio-vga`; std VGA is enough.

## E187 A guest account named `hlab` is already in the group `hlab`, so the notice never shows

- Result: confirmed
- Checked on: Ubuntu VM of E181 with user `hlab`
- By: experiment
- Status: valid

The installer creates the user's private group `hlab` (GID 1000). The `.deb` then finds the group `hlab` already there (`getent group hlab` → `hlab:x:1000:`). The tray treated the user as a member, and "Start cloud" started the cloud. The VMs of TM-03 must use another account name (`tester` in the experiment).

## E188 Pinned installation media: Ubuntu, Kubuntu and Mint stay downloadable by name; CachyOS and Debian netboot do not

- Result: confirmed for Ubuntu/Kubuntu 26.04.1 and Mint 27; refuted for CachyOS snapshots and dated Debian installer directories
- Checked on: 2026-12-22, by reading the mirrors and comparing with the sums of the cached copies in `~/vm/exp-linux/media/`
- By: research
- Status: valid

Ubuntu and Kubuntu 26.04.1: `releases.ubuntu.com/26.04/` and `cdimage.ubuntu.com/kubuntu/releases/26.04/release/` with `SHA256SUMS`, which lists 26.04 and 26.04.1 side by side (select the line by file name); after the next point release Ubuntu moves the old one to `old-releases.ubuntu.com/releases/<ver>/` (fallback URL; the Kubuntu archive path is unclear). Mint: `linuxmint-27-cinnamon-64bit.iso` and `sha256sum.txt` in the mirror directory `27/`; every release keeps its own directory; mirror hosts vary, keep two. CachyOS: `mirror.cachyos.org/ISO/desktop/261123/` (also `cdn77.cachyos.org`) with `.sha256`, but the listing keeps only the last three snapshots and there is no archive: treat the ISO as a cached artifact keyed by its SHA-256. Debian trixie netboot: only `current/` and two dated directories remain under `installer-amd64/`; fetch `SHA256SUMS` at run time and take `linux` and `initrd.gz` from the same directory, then cache them.

## E189 Playwright's Chromium installs in the desktop guests; CachyOS needs it without `--with-deps`

- Result: confirmed
- Checked on: 2026-12-22, VMs of E179 to E183 (Mint 27, Debian 13 Xfce, CachyOS KDE), Playwright 1.65.1, Node 24
- By: experiment
- Status: valid

`(cd ui/frontend && npx playwright install --with-deps chromium)` works on Mint 27 (falls back to the ubuntu24.04 package set, which installs cleanly) and Debian 13 in about 50 s; headless and windowed Chromium start. The Debian Xfce guest has no `curl`, install it first. On CachyOS `--with-deps` fails with `apt-get: command not found`; `npx playwright install chromium` works and `ldd` of both Chromium binaries finds every library, because `firefox` pulls in `nss` and `nspr` (E185's guest had no desktop, hence the missing `libnspr4.so`). For an Arch system without a desktop, derived from `ldd` but not tried: `pacman -S --needed nss alsa-lib at-spi2-core libcups libxkbcommon libxcomposite libxdamage libxrandr mesa pango cairo`.

## E190 apt locks after boot do not block the setup on Mint 27 and Debian 13; `apt-get update` does not wait for a lock

- Result: confirmed, with one limit
- Checked on: 2026-12-22, Mint 27 and Debian 13 VMs of E180 and E183 (second boot, not the first), apt 3.0 and 3.2
- By: experiment
- Status: valid

Lock holders watched for 14 minutes on Mint and 11 on Debian (`fuser /var/lib/dpkg/lock-frontend /var/lib/apt/lists/lock` every few seconds): nothing but the experiment's own commands held one; neither system has unattended-upgrades or periodic apt settings; Mint's Update Manager skips its refresh while its welcome page is not confirmed. `apt-get -o DPkg::Lock::Timeout=600 install` waits for a held lock, but `apt-get update` fails at once on a held lists lock, also the update `playwright install --with-deps` runs first: retry updates and that step with a deadline.

## E191 CachyOS's active ufw lets the dev cloud's bridge traffic pass while `br_netfilter` is not loaded

- Result: confirmed by a model (network namespaces on a bridge in the CachyOS guest), not by a full cloud start
- Checked on: 2026-12-22, CachyOS KDE VM of E182, ufw default rules (the same as on the test machine)
- By: experiment
- Status: valid

With ufw active and `br_netfilter` not loaded, traffic the host starts and traffic across the bridge pass; only connections from a VM to the host are dropped, which hlab does not need. With `br_netfilter` loaded, everything through the bridge is dropped until `ufw route allow in on <bridge> out on <bridge>`, which hlab's existing `firewall_blocks` check already tells the user.

## E192 A run started over SSH reaches the autologin desktop session through `systemd-run --user`; the group `hlab-dev` needs a reboot

- Result: confirmed on Plasma Wayland (Kubuntu 26.04.1) and Cinnamon X11 (Mint 27)
- Checked on: 2026-12-22, VMs of E179 and E180 with autologin
- By: experiment
- Status: valid

`systemctl --user show-environment` holds what the desktop imported at login (`DISPLAY`, `WAYLAND_DISPLAY` on Wayland, `XAUTHORITY` on X11, `XDG_CURRENT_DESKTOP`, `XDG_SESSION_TYPE`, `XDG_RUNTIME_DIR`, `DBUS_SESSION_BUS_ADDRESS`). Over SSH, `systemd-run --user --collect -p StandardOutput=file:<log> -p StandardError=file:<log> <cmd>` gets all of it and outlives the SSH connection; on Kubuntu a probe making LUI-01's calls (StatusNotifierItem by PID, KWin scripts calling back over D-Bus, the tray window with `desktopFileName` `com.webcodingcat.hlab-tray`) passed, on Mint a zenity window appeared on the display. Importing `bash -c 'set -a; eval "$(systemctl --user show-environment)"; set +a; setsid nohup <cmd> &'` works too, but replaces `PATH` (import only the named variables) and needs bash for `$'...'` values. A plain `setsid nohup` over SSH has no `DISPLAY` (Mint: "Failed to open display"; Kubuntu passed only through the default `wayland-0`). Pitfalls: with `--collect` the unit vanishes, so the command writes its own exit code to a file; the user manager's `PATH` is the system default, so give tools by full path. After `sudo scripts/dev-setup.sh` plasmashell, kwin_wayland and the user manager lack `hlab-dev` until `sudo systemctl reboot`; after it all carry it (`systemd-run --user --wait --pipe -q id -Gn`). The session was ready 7 s after the reboot; wait for `WAYLAND_DISPLAY` and `org.kde.StatusNotifierWatcher` with a deadline anyway.

## E193 The image cache seeds a fresh guest fastest as a tar file on a read-only virtio disk; the dev cloud then downloads nothing

- Result: confirmed (appliance and the `ubuntu-24.04` server image; other server images, ISOs and the rescue image share the code path but were not tried)
- Checked on: 2026-12-22, Ubuntu 26.04.1 VM of E181 with 24 GB RAM, 8 vCPUs, disk grown to a 1000 GB sparse file, dev service set up with `dev-setup.sh`
- By: experiment
- Status: valid

Host: the cache below `/var/lib/hlab-dev/data` is root-only (`images/`, `isos/`, `cache/`, `cache/debs/` `root:root 0750`, debs and ISO `0600`), so stage a copy with `sudo cp --reflink=always` (btrfs, instant) and `chown` it, then `tar -C <src> --owner=0 --group=0 -cf seed.tar images cache` and attach it with `-drive if=none,id=st,file=seed.tar,format=raw,readonly=on,cache=none,aio=native -device virtio-blk-pci,drive=st,serial=seedtar`. Guest: `sudo install -d -o root -g hlab-dev -m 0750 /var/lib/hlab-dev/data; sudo tar -C /var/lib/hlab-dev/data --no-same-permissions --same-owner -xf /dev/disk/by-id/virtio-seedtar; sudo chmod 0750 /var/lib/hlab-dev/data/{images,cache,cache/debs}`. Throughput on a 5.9 GB sample from cold caches: tar disk 1240 MB/s unpacked (4.8 s to build); ext4 image by `mkfs.ext4 -d` 1000 MB/s copy but about 100 MB/s to build; virtiofs 700 MB/s and needs a shared memory backend and a daemon; scp over user networking 320 MB/s. hlab checks only that the file exists by name (`os.Stat` in `images.Store.Ensure`, `EnsureISO`, `EnsureRescue`, `cloud.debFiles`), no checksum, owner or mode. The first `hlab cloud start` took 22.6 s with 1 KiB received; a `cpx11` server from `ubuntu-24.04` had `cloud-init status: done` 14 s after the create, 31 KiB received. `rescue-v3.qcow2` refers to `debian-13.qcow2` by the absolute path `/var/lib/hlab-dev/data/images/…`, so the guest keeps the dev data path and `debian-13` is always seeded with it. A server create needs `reserve_disk_gb` (50 GB) plus each server disk free: it failed on a 60 GB guest disk.

## E194 A desktop VM with the installed package fits the cloud and one cpx11 only with a larger disk or lowered reserves

- Result: changed (SPEC's 8 GB / 60 GB desktop VM does not fit a server with the default reserves)
- Checked on: 2026-12-23, test machine (CachyOS, 62 GB, QEMU 11.1.4), Debian 13 Xfce and CachyOS Plasma VMs from `scripts/testmachine/linux/install.sh` at 0e5e876, release package of that commit
- By: experiment
- Status: valid

hlab refuses a server when its RAM exceeds `MemAvailable - reserve_ram_mb` or when the new disk (40 GB for cpx11) exceeds free disk minus `reserve_disk_gb` (`internal/resources/servers/limits.go`); the cloud start checks neither. With defaults (4096 MB, 50 GB) a cpx11 needs 90 GiB free: refused at 89.5 GiB, created at 90.5 GiB (simulated with `fallocate` of a filler file, which does not grow the sparse qcow2). Smallest sparse disk about 113 GiB (CachyOS) / 112 GiB (Debian); 120 GiB proposed. RAM: Debian Xfce needs about 7.5 GB (8 GB passes, 7 GB refused), CachyOS Plasma about 8.1 GB (8 GB refused by 42 to 53 MB). Desktop alone uses 600 MB (Xfce) / 958 MB (Plasma); appliance QEMU 470 to 830 MB RSS, cpx11 about 600 MB, hlabd 31 MB. With `[resources] reserve_ram_mb = 2048` and `reserve_disk_gb = 0` in `/etc/hlab/settings.toml` (absent after install; `/etc/hlab` is `2775 root:hlab`; applies at the next `hlab cloud start`) a real 60 GB CachyOS disk had 40.15 GiB free and the cpx11 answered SSH in 15 s: fits exactly one server, fragile. On the host a desktop VM occupies its full `-m` once its page cache fills (8198 MB for 8 GB), KSM off: plan `-m` + 0.2 GB per VM plus about 5 GB for the host; five at 10 GB come to about 56 GB of 62. Five at once were not run. Plasma locks the screen and blanks after about 15 idle minutes; `screendump` then returns 640x480 "Guest has not initialized the display"; `loginctl unlock-session` over SSH helps.

## E195 The seed tar of E193 works for the release profile after rebasing the rescue image

- Result: confirmed with one repair
- Checked on: 2026-12-23, as E194
- By: experiment
- Status: valid

The release cache is `/var/lib/hlab/data/` (`images/` with `debian-13.qcow2` 1.1 GB and one file per server image, `ubuntu-24.04.qcow2` 1.85 GB; `cache/debs/` 14 MB). Host: reflink-copy `debian-13`, `ubuntu-24.04`, `rescue-v3` from `/var/lib/hlab-dev/data/images` and `cache/debs`, then `qemu-img rebase -u -F qcow2 -b /var/lib/hlab/data/images/debian-13.qcow2 rescue-v3.qcow2` on the copy, then `tar --owner=0 --group=0 -cf seed.tar images cache` (3.1 GB). Guest after the package: `sudo install -d -o root -g hlab -m 0750 /var/lib/hlab/data; sudo tar -C /var/lib/hlab/data --no-same-permissions --same-owner -xf /dev/disk/by-id/virtio-hlabseed; sudo chmod 0750 /var/lib/hlab/data/{images,cache,cache/debs}`. Unpacking 3 to 5 s, first `hlab cloud start` 25 to 47 s with no download, cpx11 SSH in 15 s. Without the rebase `enable_rescue` fails with `server_error` "Could not open backing file … /var/lib/hlab-dev/…"; with it the rescue system answers SSH in 40 s. Without a seed the first start took 306 s (258 s the base image) and the first server ran 62 s after its POST.

## E196 Project, token and server in a desktop guest without hcloud

- Result: confirmed (wget on Debian 13, python3 urllib on all five)
- Checked on: 2026-12-23, as E194 and E199
- By: experiment
- Status: valid

`hlab cloud start; hlab project create demo; umask 077; hlab token create --project demo --name t > ~/tok`, then POST `{"name":"web","server_type":"cpx11","image":"ubuntu-24.04","location":"fsn1"}` to `http://api.hetzner.internal/v1/servers` with `Authorization: Bearer <token>`: `wget -q -O - --content-on-error --header=… --post-data=…`, or python3 `urllib.request.Request(url, data=…, headers=…)` (an `HTTPError` carries hlab's JSON error). Debian 13 from `install/debian.sh` has curl (preseed `pkgsel/include`); Ubuntu, Mint and Kubuntu desktops have no curl, python3 everywhere. `hlab` needs the group `hlab` (log in again) or `sudo`. `location: fsn1` works although the catalog marks it unavailable.

## E197 On Debian 13 with Xfce hlab's names resolve over NetworkManager without a reload; servers get no automatic name

- Result: confirmed, with one finding
- Checked on: 2026-12-23, Debian 13 Xfce VM from `install/debian.sh` (post_boot DNS 1.1.1.1), release `.deb` of 0e5e876
- By: experiment
- Status: valid

Before the cloud: NetworkManager active, systemd-resolved inactive, `/etc/resolv.conf` "# Generated by NetworkManager" (the facts of resolver mode `networkmanager`; hlabd does not print the mode). `apt-get install -y ./hlab_*.deb` 22 s; at the first cloud start hlab's links (`hlab`, `hlab-host`, `hlab-hp`, `hlab-t0`, `hlab-t1`) were already `unmanaged` in `nmcli device`: the postinst's reload settles E160, no reload or reboot needed. While the cloud runs `/etc/resolv.conf` is `nameserver 198.19.0.1`. After `usermod -aG hlab tester` and a reboot: `getent hosts api.hetzner.internal` → 198.19.0.1; a zone record (`lab.test`, RRSet `web/A`, created by POST `/v1/zones` and `/v1/zones/lab.test/rrsets`) resolves; the server's PTR name `static.4.0.19.198.clients.your-server.de` resolves; outside names resolve. Finding: `<server>.<project>.hlab.test` does not exist (hlab names no server automatically), so a check must create a zone and record.

## E198 The Arch package installs on the CachyOS desktop VM and its tray starts

- Result: confirmed
- Checked on: 2026-12-23, CachyOS KDE VM from `install.sh`, Arch package of 0e5e876
- By: experiment
- Status: valid

`sudo pacman -U --noconfirm ./hlab-*.pkg.tar.zst` exit 0 in 23 s with 30 dependencies from the repositories; group `hlab` created. `systemd-run --user --unit=hlabtray --collect /usr/bin/hlab-tray` shows the window with the group notice and the icon in the bottom panel. A Gdk Vulkan warning in the log is harmless.

## E199 The tray window with the group notice opens by itself at every start on all five desktops; its place differs

- Result: confirmed on CachyOS, Kubuntu, Ubuntu 26.04, Mint 27, Debian 13
- Checked on: 2026-12-23, desktop VMs from `install.sh` at 0e5e876 (4 vCPUs, 8 GB, std VGA 1280x800, usb-tablet, usb-kbd), packages from `task package`
- By: experiment
- Status: valid

Started with `systemd-run --user`, the window appears 0.5 to 4 s later with the red banner, the command `sudo usermod -aG hlab tester`, the pill "Not in group hlab" and a disabled "Start cloud". Places (1200x760 window): Plasma and Cinnamon x 40-1239 with the title at y 0; GNOME maximises it to the work area (x 67-1279, y 32-799); Xfce x 40 at first start, x 0 when shown again, bottom off-screen. CachyOS uses a dark page (`#16181d`). The 24x24 in-page logo (`#2f6fdf`, same in dark theme) is the anchor for clicks. Mint additionally shows hlab's desktop notification at the bottom right.

## E200 The tray icon is found by its blue body and its state read from the badge colour

- Result: confirmed (error and running photographed; stopped not)
- Checked on: 2026-12-23, as E199
- By: experiment
- Status: valid

All four icons share body `#2f6fdf`; the badge is stopped `#5d6472`, running `#1f9d55`, busy `#c98a0a`, error `#d0343a`; panels draw them exactly. E186's search (8-connected pixels within |dR|+|dG|+|dB| <= 60 of `#2f6fdf` in the top and bottom 60 rows, window closed, components of a 12 to 26 px square) found one blob per desktop: CachyOS and Kubuntu 22x22 bottom, Ubuntu 16x16 top, Mint 24x24 bottom, Debian 22x22 top. The state is the badge colour with the most pixels within 60 inside the blob box (24 to 54), minimum about 10 (stray panel pixels give 0 to 3). The icon moves between runs; search every time. Excluded by the square filter: Kubuntu's Discover icon, title-bar icons, Xfce's pager.

## E201 Menu and window of the tray are opened over QMP and their appearance is detected from screenshots

- Result: confirmed on all five
- Checked on: 2026-12-23, as E199
- By: experiment
- Status: valid

Pointer by `input-send-event` `abs` scaled to 32767, 300 ms, button down, 60 ms, up; keys by `send-key` qcodes. Menu: left click on GNOME, right click elsewhere; open when the screenshot differs from the one before the click in more than 3000 pixels changed by more than 30 (menus 30 000 to 55 000, the pointer alone about 1200), 0.4 to 1.2 s. "Open HLab": keys `down`, `ret` on every desktop (GNOME also double click). Window open: a 23-25 px square `#2f6fdf` blob outside the top 30 rows and above y 740; `alt-f4` hides it everywhere. Move the pointer away before a screenshot (tooltip). Check that the PNG is 1280x800 (a blanked display gives 640x480). Polling every 0.3 s with 20 to 60 s deadlines; none ran out.

## E202 The console window opens from the server row on all five desktops; WebKitGTK sometimes fails the first connection

- Result: confirmed, with a product defect
- Checked on: 2026-12-23, as E199, with 12 GB guest RAM, seeded release cache (E195), one `debian-13` cpx11
- By: experiment
- Status: superseded in part: phase 43's runs found a second cause, one "Console" click sent two `request_console` calls and the second replaced the VNC password ("Authentication failed" in about 1 of 5 first connections); fixed in the console page, after which Kubuntu and Mint connected at the first try. The state pill sits about 60 px above the canvas in the letterboxed view, so search 100 px above it

Relative to the logo (lx,ly) and the window's right edge x1 (right end of the largest `#f6f7f9`, dark `#16181d`, component): project card (lx+71, ly+185), then a "Create server" blob (90-140 x 28-36 of `#2f6fdf`, dark `#5b8ff0`) shows the Servers list; row "..." (x1-52, ly+268); "Console" (x1-197, ly+487). Held on all five including GNOME's maximised and Xfce's shifted window. The console window shows the server when a black component of at least 700x400 has a green 8x8 dot (`#1f9d55`, dark `#3cc47a`) in the 50 px above it and more than 100 pixels brighter than 128 inside; a red dot (`#d0343a`, dark `#ef5a5f`) is "Disconnected". Defect: on Kubuntu (2 of 2) and Mint (1 of 1) the first connection shows "Disconnected" with "undefined is not a constructor (evaluating 'new l(...". "Reconnect" connects at once. Likely cause, not proven: the console page's dynamic `import("@novnc/novnc")` resolves in WebKitGTK before noVNC 1.7.0's module with a top-level `await` (`core/util/browser.js`) has finished; LUI-03 runs in Chromium and does not see it.

## E203 First-login screens of the desktops are dismissed for good over SSH; the tray has no autostart

- Result: changed (E181's Ubuntu dismissal is not enough; Mint and CachyOS need their own)
- Checked on: 2026-12-23, as E199
- By: experiment
- Status: valid

Ubuntu 26.04: `gnome-initial-setup-upgrade-login.service` shows "Welcome to Ubuntu 26.04.1 LTS!" at every login until `~/.config/gnome-initial-setup/upgrade-26.04-done` exists; touch it and `pkill -f gnome-initial-setup`. Kubuntu: `pkill -f plasma-welcome` once is enough (records `LastSeenVersion`). Mint 27: `touch ~/.linuxmint/mintwelcome/norun.flag; pkill -f mintwelcome`; Cinnamon's own "Check your video drivers" notice under software rendering appears at every login, top right, not on the notification bus, removed by a click on its close button at (1237,35). CachyOS: `rm -f ~/.config/autostart/cachyos-hello.desktop; pkill -f cachyos-hello`. Debian Xfce: nothing. CachyOS locked the screen after 7 idle minutes (disabling lock and blanking not tried). The packages install no autostart entry and the tray writes none: after a reboot it is started with `systemd-run --user`.

## E204 A cached installed base per desktop with a throw-away overlay makes a tray run about 2 minutes

- Result: confirmed
- Checked on: 2026-12-23, as E199
- By: experiment
- Status: valid

Overlay: `qemu-img create -f qcow2 -b <base>/disk.qcow2 -F qcow2 disk.qcow2` plus a copy of the base's `vars.fd`; the base must be shut down. Installing from the medium took 8 (CachyOS), 15.2 (Kubuntu), 29.2 (Ubuntu), 9 (Mint), 10 (Debian) minutes, two at a time; from an overlay the session is up in 10 to 20 s, the last tray screenshot after 35 to 46 s (package install 13 to 23 s included), the console screenshot after 85 to 123 s. Base disks 6.7 to 11 GB, overlays after a console run 4 to 7 GB. Mint's installer rewrites `vm.env` to 24 GB at its end, so a desktop VM writes its own `vm.env` after the install.
