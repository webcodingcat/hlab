# Build and test

All commands run from the repository root without elevated rights.
`task --list` shows every task.

## Build

```
task build
```

builds the tray frontend and `bin\hlabd.exe`, `bin\hlab.exe`,
`bin\hlab-tray.exe` and the static Linux binary `bin\hlab-agent`, all for the
`dev` profile. `task build:agent` builds only `hlab-agent`. hlabd puts the
current `bin\hlab-agent` on the appliance at every cloud start, so a changed
agent needs a rebuild and a cloud restart, not a new appliance.

On Linux, `task build` builds the frontend and the native programs
`bin/hlabd`, `bin/hlab` and `bin/hlab-tray` (the tray needs cgo and the
GTK 4 and WebKitGTK 6 development packages), plus `bin/hlab-agent`. It
also compiles the three Windows programs to nowhere, as a check that the
Windows build still works.

`task frontend:build` builds only the frontend (Vite, into
`ui\frontend\dist`); it runs `npm ci` first through
`task frontend:install`. `bin\hlab-tray.exe` embeds `dist`. A committed
placeholder file lets Go compile the tray without a frontend build, but
its window then stays empty.

## Lint

```
task lint
task lint -- ./internal/store/...
task lint:frontend
```

`task lint` runs golangci-lint on `./...` (or the packages after `--`) and
svelte-check on the frontend; `task lint:frontend` runs only svelte-check.
On Linux `task lint` runs golangci-lint twice, for Linux and with
`GOOS=windows`, so both halves of the platform-specific code are checked.

## Fast tests

```
task openapi
task test
task test -- ./internal/resources/...
task test -- ./internal/resources/... -run 'TestResources/API-10'
```

`task test` runs `go test ./...`, or `go test` with the arguments after
`--`. Run `task openapi` once per machine first: it downloads Hetzner's
two OpenAPI descriptions, the Cloud API pinned by SHA-256 in
`api/openapi.lock` and the Hetzner API (storage boxes) pinned in
`api/hetzner-openapi.lock`, checks each against its pin and caches them in
your user cache folder (`%LocalAppData%\hlab\openapi\cloud.spec.json` and
`hetzner.spec.json`). Every API test validates the responses against the
description of its path (`/hetzner/v1/...` against `hetzner.spec.json`)
and fails with "run `task openapi`" when it is missing.

When Hetzner has changed a published description since it was pinned,
`task openapi` stops without caching it:

```
openapi: cloud.spec.json: Hetzner has changed the published description at https://docs.hetzner.cloud/cloud.spec.json; the pin in api/openapi.lock no longer matches (published SHA-256 <hash>, pinned SHA-256 <hash>); a deliberate re-pin is needed: update the lock file and run task openapi (see docs/development/releasing.md)
```

[Releasing](releasing.md#openapi-pins) describes the re-pin.

Test names carry the requirement they prove (`TestResources/API-10`), so
`-run` selects one requirement.

```
task test:frontend
```

runs the frontend unit tests in `ui\frontend\tests\unit` with Playwright
Test, without a browser.

## End-to-end tests

```
task e2e
task e2e -- -run 'TestE2E/SRV-01'
```

The end-to-end tests drive the development service, real Hyper-V and the
real clients: hcloud and OpenTofu on Windows, Ansible in WSL2. They take
several minutes. They need:

- the service `hlab-dev` registered from this working copy
  (see [Developer setup](setup.md#register-the-development-service)),
- hcloud on `PATH` and OpenSSH from Windows,
- OpenTofu 1.13.9 or newer as `tofu` on `PATH`; `tofu init` downloads the newest
  provider hetznercloud/hcloud 1.x into `%LocalAppData%\hlab-e2e\tofu-plugins`,
- one WSL2 distribution with Ubuntu 24.04 or newer, with `curl` and, as in
  the [tool list](setup.md#tools), ansible-core
  2.22.0 with hcloud-python 2.27.0 and the collection hetzner.hcloud 7.2.0
  (or newer),
- a normal, not elevated, terminal.

The harness checks these minimum versions, accepts newer ones of the same major version and installs nothing. It uses the WSL2
distribution named in `HLAB_E2E_WSL_DISTRO`, or else the only registered
distribution whose name starts with `Ubuntu`; it never falls back to the
default distribution. With several Ubuntu distributions, set the variable:

```powershell
$env:HLAB_E2E_WSL_DISTRO = "Ubuntu-24.04"
task e2e
```

It copies the run's SSH key into a temporary folder inside that
distribution and deletes the folder at the end of the run.

Run Windows commands with UNC paths, such as `net use \\server\share`
when you check an SMB share by hand, from PowerShell or cmd, not from Git
Bash, which collapses the leading `\\` (`System error 67`). The row
`SBOX-22` calls `net.exe` directly for this reason.

The row `CAT-03` runs `hlab catalog update` with the token of the hcloud
context for the real API (`HLab`, or the name in `HLAB_HCLOUD_CONTEXT`; see
[Developer setup](setup.md#optional-access-to-the-real-hetzner-api)); it is
skipped when there is no such context.

The `UI-` rows test the tray program. The harness builds
`bin\hlab-tray-e2e.exe` with the build tag `e2e`, which opens a WebView2
remote debugging port on 127.0.0.1 and runs beside a tray you may have
open. Each row then runs the Playwright test of its ID from
`ui\frontend\tests\e2e`, which connects to the real tray window over CDP;
this needs the frontend dependencies (`task frontend:install`). `UI-01`
stops and starts the cloud. `UI-02` runs one spec per project section:
Servers and SSH Keys in a project of their own; Volumes, Load Balancers,
Networks, Firewalls, Floating IPs, Primary IPs, DNS, Certificates and
Placement Groups in one shared project `e2e-ui02-res-<time>`, made and
deleted through `hlab`, each creating a resource through its form,
labelling and deleting it; ISOs only checks the list. `UI-04` updates the server types with the
token of the same hcloud context as `CAT-03`, and without one checks
Hetzner's refusal of an invalid token. `UI-15` opens the console window
of the run's shared server and runs last of the `UI-` rows; it needs the
HLab CA untrusted, so when trust is on it runs `hlab ca trust off` first
and `hlab ca trust on` afterwards. Release builds never carry the
`e2e` tag.

`CON-01` takes the URL and password from `hcloud server request-console`
on the shared server and opens one VNC session with the test's own
client, which trusts only the HLab CA. Its subtests `CON-01/screen`,
`CON-01/keyboard` and `CON-01/mouse` run in that session one after the
other and check over SSH that the input reached the guest's keyboard
and mouse devices.

### End-to-end tests on Linux

`task e2e` runs the end-to-end suite (`task e2e:suite`, which takes the
same `-- -run` filter) and then the package tests (`task e2e:package`);
each of the two can be run alone.

`task e2e` runs the end-to-end suite (`task e2e:suite`, which takes the
same `-- -run` filter) and then the package tests (`task e2e:package`);
each of the two can be run alone. On Linux it runs without root rights, as your own user in the
group `hlab-dev` (see [Developer setup](setup.md#linux-development-machine)),
against the unit `hlabd-dev.service` and QEMU. The harness reads only what a
normal user may read (links, routes, resolver entries, forwarding sysctls,
`/proc`); the LHOST-05 rows need internet access. The Windows-only rows
(Hyper-V, PowerShell, WSL2) do not exist on Linux; each is skipped with
the reason "Windows only" and the Linux row that covers the requirement
(for example `LIFE-01` with `LLIFE-01`, `INST-01` with `LPKG-01`; the list
is `windowsOnlyRows` in the same file). The other rows are skipped with
a reason.
The rows that run are the host rows and the milestone 1 rows listed in
`portedRows` in `test/e2e/host_linux_test.go` (the client rows CLI-01
to CLI-07, CAT-03, META-01, SRV-01 to
03, 05, 07 to 12, 15, 16, 19, 21, 23, 24, VOL-02 to 04, LIFE-02 to 04, NET-02
to 04, PIP-02, FIP-02, FW-02, FW-03, DNS-02, RDNS-02 and LB-02 to 05), the
console row CON-01, the fault rows FAULT-05 to FAULT-11 (with their
restart rows), the Storage Box rows SBOX-03 to 07, 11 to 16, 18 and 19 and
the MCP row MCP-05. The
host row LDNS-04 also runs, on the shared load balancer:

```
task e2e -- -run 'TestE2E/(LHOST|LDNS|LLIFE|NET|FW|LB)'
task e2e -- -run 'TestE2E/(CON-01|FAULT-|SBOX-|MCP-05|LHOST-10)'
```

The Storage Box and fault rows need these host tools: `smbclient`, `lftp`,
`borg`, `rsync` and `cifs-utils`. LHOST-10 mounts a box's share on the host
through `sudo /usr/local/libexec/hlab-dev-mount`, the wrapper that
`scripts/dev-setup.sh` installs; its sudoers rule allows only that wrapper,
which mounts cifs shares and unmounts them below `/run/hlab-dev/mnt`. Where
the wrapper is missing (a machine set up with an older script), the test
falls back to a direct `sudo mount -t cifs`, which needs the older rule. The
test needs the `cifs` module of the running kernel: after a kernel update,
reboot before you run it, or it fails with a message that says so.

The host rows check that the QEMU processes are children of `hlabd` and use
KVM (LHOST-02 turns KVM off through `[cloud] kvm` and checks that the VMs
run emulated; LHOST-11 checks that VMs boot with BIOS), the
host link, the bridge and its isolation, internet access of the appliance
and the loopback listeners of the API, name resolution while the cloud runs
and after it stops, and a stop and start of the cloud that leaves nothing
behind.

The tray has two kinds of rows on Linux. The `UI-` rows listed in
`portedRows` run their Playwright specs against a test build of the tray in
Wails server mode (`-tags e2e,server`, no window, no cgo): the harness
serves the pages on 127.0.0.1 and Playwright's own browser opens them. They
need the frontend dependencies (`task frontend:install`, which runs only
`npm ci`) and the Chromium that Playwright launches, downloaded once with
`cd ui/frontend && npx playwright install chromium`, only after `task build`
or `task frontend:install`: without `node_modules`, `npx` fetches another
Playwright version, whose browser build the tests do not find; `LUI-03` opens
the server console in that test build. `LUI-01` drives the
real GUI build in your own Plasma Wayland session and fails when there is
none: it reads the tray icon (a StatusNotifierItem) and its menu over D-Bus,
clicks the items and finds the window through KWin scripts. It uses its own
single-instance ID, so your running tray stays. Run it with:

```
task e2e -- -run 'TestE2E/LUI-01'
```

### Package tests on Linux

```
task e2e:package
task e2e:package -- -run 'TestPackage/LPKG-03'
task e2e:package -- -run 'TestDebPackage/debian-13/DEB-01'
```

These tests check the Arch package in a throwaway VM, not on your machine:
they build two package versions with `tools/package`, boot an Arch Linux
cloud image under QEMU (4 vCPU, 6 GiB, a 20 GiB overlay, a seed from
`internal/cidata`), run `pacman -Syu` and install the package. The rows
are LPKG-01 (installation), LLIFE-01 (a group member and a sudo user use
the cloud with `hlab`), LPKG-02 (an upgrade keeps the state), LPKG-03
(`pacman -R` with a running cloud) and LPKG-04 (after the printed delete
command no path with "hlab" in its name remains). The test needs QEMU with
KVM, `ssh`, `makepkg` or podman, and internet access, and no dev cloud; the Arch image
is cached in your user cache folder (`hlab-e2e`) for 7 days. `task e2e`
runs these tests after the dev cloud tests, so the 6 GiB VM never runs
beside them.

The Debian package has its own test, `TestDebPackage` in `test/debpkg`. It
builds two `.deb` versions with `task package:deb`'s tool, boots the
official Debian 13 and Ubuntu 26.04 cloud images (checked against their
published checksums, cached like the Arch image) and runs, per image, the
rows DEB-01 (`apt install` of the file installs hlab and its dependencies,
creates the group and the menu entry), DEB-02 (a group member starts the
cloud and creates a `cpx02` server from `debian-13` through the cloud API;
it must answer SSH under its name from the VM, then server and zone are
deleted and `hlab cloud stop` leaves nothing the cloud added to the
host), DEB-06 (`hlab ca trust on` and `off`
change the system bundle), DEB-03 (an upgrade with a running cloud keeps
settings and project), DEB-04 (`apt remove` with a running cloud removes
what the cloud added and keeps the data) and DEB-05 (after `apt purge` no
path named `hlab` remains, except the group). The two VMs run in parallel
when the host has the memory for both. The VM code both package tests use
is in `test/pkgvm`. The host needs podman for the `.deb` build, as
`task package:deb` does.

### Client matrix

```
task e2e -- -run '^TestE2E$/^CLI-0[1-4]$/'
task e2e -- -run 'TestE2E/CLI-02/volumes'
task e2e -- -run '^TestE2E$/^CLI-02$/^servers$'
task e2e -- -run '^TestE2E$/^CLI-0[1-3]$/^zones$'
```

On Linux the client rows run on the host: the clients are the host's own
`hcloud`, `tofu` and, for Ansible, a login bash on the host with
`ansible-core`, `python-hcloud` and the collection installed natively (see
[Developer setup](setup.md#linux-development-machine)); SSH goes from the
host only. All rows below, `CLI-01` to `CLI-07`, run on Linux as well.

The rows `CLI-01` (hcloud), `CLI-02` (OpenTofu) and `CLI-03` (Ansible in
WSL2 on Windows) drive one client through every resource type, one subtest per
type: `servers`, `images`, `ssh_keys`, `placement_groups`, `networks`,
`primary_ips`, `floating_ips`, `volumes`, `firewalls`, `load_balancers`,
`certificates`, `zones`, `server_types`, `locations`,
`load_balancer_types` and `isos` (not for OpenTofu, which has no ISO data
source), plus `rdns` for OpenTofu and Ansible (hcloud sets reverse DNS in
each type's row) and `inventory` for Ansible. Each row changes only the
client's endpoint and token, checks every step through the API, deletes
what it made with the same client and checks that it is gone. `CLI-04`
has one row per client (`hcloud`, `tofu`, `ansible`); each builds the
example environment in a project of its own (network, firewall, two
servers, volume, floating IP, load balancer with a TCP service to SSH,
DNS zone), reaches both servers over SSH from Windows and WSL2 on their
public IPv4 and once through the load balancer, and deletes it again.

The rows of one client that need a running server share a fixture
server labelled `client=<client>` and run one after another; the other
rows run in parallel. At most three servers of a run exist at a time, so
a row waits until enough of them are free: the `servers` rows take one,
each `CLI-04` row two. All client rows together took about 14 minutes in
one run; `task e2e` gives the whole suite 120 minutes, about twice its last full run (58 minutes).

`go test` splits a `-run` pattern at the slashes and matches each part
against one level of subtest names. One pattern therefore selects one
group: a single row, all rows of a client, or one type across clients as
in the last example. Rows of different groups, such as `CLI-01/servers`
and `CLI-02/volumes`, need one run each. Anchor the parts (`^servers$`)
where a name is part of another one.

Not covered by the matrix: the datacenter commands, data sources and
module (the API answers 410 as at Hetzner), `hcloud server
request-console` (covered by `CON-01`), vSwitch subnets and `hcloud
network expose-routes-to-vswitch`, storage boxes, and `hcloud all list`,
which needs storage boxes from the Hetzner endpoint. The Ansible
`servers` row attaches no ISO, because the `server` module of
hetzner.hcloud 7.2.0 has no ISO option, and the OpenTofu
`load_balancers` row does not read the services from the
`hcloud_load_balancer` data source, which provider 1.70.2 never fills.

The harness runs `task build`, starts the development cloud if it is
stopped (and stops it again at the end if it started it), creates one
project `e2e-<yyyymmdd-hhmmss>` with an SSH key per run, and deletes that
project with everything in it at the end, also after a failed row. At the
start it deletes projects of that exact name pattern that earlier,
interrupted runs left behind; other projects stay. A development cloud
that runs holds `bin\hlabd.exe`, so the harness stops it before the build,
starts it again afterwards and leaves it running at the end. A cloud that
is still starting is waited for (up to 15 minutes) and then handled by the
state it reaches; a cloud that is stopping is waited for until it has
stopped. It refuses to run while
the release cloud (service `hlab`) runs, when
`hlab-dev` points to another working copy, or in an elevated terminal.

## CI on Linux

Besides the Windows jobs, the CI workflow has four Ubuntu jobs:
`build-linux` runs `task build`, `lint-linux` runs `task lint`,
`test-linux` runs `task openapi` and `task test` (with the OpenAPI
descriptions cached in `~/.cache/hlab/openapi`, keyed on both lock files)
and `frontend-linux` runs `task test:frontend`.

## Arch package

```
task package:arch VERSION=1.0.0
```

builds the release package `bin/hlab-1.0.0-1-x86_64.pkg.tar.zst` on Arch
Linux or CachyOS (without `VERSION` the version is 0.0.0). `tools/package`
builds the release-profile binaries `hlabd`, `hlab`, `hlab-tray`
and `hlab-agent` into a staging folder and runs `makepkg --nodeps` on
[packaging/arch](../../packaging/arch), so the build host needs `base-devel`,
the Go and Node tools and the GTK 4 and WebKitGTK 6 development packages
(see [Developer setup](setup.md#linux-development-machine)), but not QEMU
at runtime. The last line, `built <path>`, names the package. `VERSION`
must have the form `x.y.z`.

Where `makepkg` is missing (Kubuntu, Debian) but podman is installed, the
tool builds the package in a container of `archlinux:base-devel` instead,
on a copy of the checkout, and prints the same `built <path>` line. The
Arch package test then also runs without `makepkg` on the host. With
neither `makepkg` nor podman the build stops and says so.

## Debian package

```
task package:deb VERSION=1.0.0
```

builds `bin/hlab_1.0.0-1_amd64.deb` (without `VERSION` the version is
0.0.0). The package must be built against Debian 13's libraries so that it
also starts on Ubuntu 26.04, so `tools/package -format deb` runs the build in
a `debian:13` container with podman. At the first run it builds the image
`localhost/hlab-debbuild:<go version>-<hash>` from
`packaging/deb/Containerfile` (apt packages from
`packaging/deb/build-deps.sh`, Go from go.dev in the version of `go.mod`,
checked against go.dev's SHA-256) and reuses it until one of those files or
the Go version changes. It then runs the container with the repository
read-only and your Go module and build caches mounted. Without podman the
task stops and names it. The `.deb` is made with `dpkg-deb --build
--root-owner-group`; its dependencies carry the minimum versions of
[the README](../../README.md#prerequisites), and `dpkg-shlibdeps` adds
what the tray program needs. `task package` builds both the Arch package and
the `.deb`; `task package:arch` only the first.

The maintainer scripts are in `packaging/deb`: `postinst` creates the group
and prints how to join it, `prerm` writes the folders to delete to
`/var/lib/hlab/purge-paths` and stops the cloud, and `postrm` deletes them
at `apt purge`. `hlab.needrestart.conf` becomes
`/etc/needrestart/conf.d/hlab.conf`.

## Installers

```
task installer VERSION=1.0.0
```

builds the release installers: the four programs for the `release`
profile with that version into `bin\release\`, the MSI
`bin\hlab-1.0.0.msi` from [installer/Package.wxs](../../installer/Package.wxs)
and the setup program `bin\hlab-setup-1.0.0.exe` from
[installer/Bundle.wxs](../../installer/Bundle.wxs), which embeds the MSI and
the WebView2 bootstrapper. It needs WiX and its two extensions (see
[Developer setup](setup.md#tools)) and names the missing one otherwise.
Its last two lines, `built <path>`, name the MSI and the setup program.

`VERSION` must have the form `x.y.z` with major and minor at most 255 and
patch at most 65535, the limits of an MSI version:

```
> task installer VERSION=1.2
...
task: [installer] go run ./tools/installer 1.2
installer: version "1.2" is not of the form x.y.z (for example task installer VERSION=1.2.3)
exit status 1
task: Failed to run task "installer": exit status 1
```

The WebView2 bootstrapper is downloaded into
`%LocalAppData%\hlab-build-cache` and downloaded again when it is older
than seven days; a failed download uses the cached copy and says so. The
installers are not signed. Published releases are built by the `Release`
workflow on GitHub; see [Releasing](releasing.md).

Uninstalling a release deletes `%LocalAppData%\hlab` of the uninstalling
user, which holds the OpenAPI cache of the tests; run `task openapi` again
afterwards.

## Elevated installer suite

```
task e2e:elevated -- -v
task e2e:elevated -- -v -run 'TestInstall/INST-05'
```

installs, upgrades and uninstalls the release profile on this machine and
checks what is left in Hyper-V and on the host. Run it in an administrator
terminal; a full run can take several hours. With `-v`, `go test` prints
`=== RUN` and `--- PASS` for every row and subtest beside the suite's own
`start` and `end` lines. It builds the installers 0.0.1 and 0.0.2
from the working copy (so it needs everything `task installer` needs and
the frontend dependencies), stops the development cloud if it runs and
starts it again at the end, and copies the dev profile's base images and
appliance packages into the release data folder so the release cloud
downloads nothing. The CA rows need a running WSL2 distribution, selected
as for the [end-to-end tests](#end-to-end-tests) (`HLAB_E2E_WSL_DISTRO`).

It refuses to run in a terminal without elevated rights, and while a
release HLab is installed (the service `hlab` or a registered HLab setup
program): uninstall that first. It checks that the VMs and the switch of
the dev profile survive uninstalling the release. When a run fails, its
logs stay in the temporary folder `hlab-e2einstall-*` it names.

Because it installs and uninstalls a release, the suite is run for a
release in a development test VM rather than on the development machine;
[Release checks](release-checks.md#development-test-vm) says how to set
one up.

## Windows run on the test machine

On a Linux test machine with the Windows VM from
[Developer setup](setup.md#the-windows-vm-on-a-linux-test-machine),
`task tm:windows:e2e` runs the whole end-to-end suite in that VM:

```
task -x tm:windows:e2e
task -x tm:windows:e2e -- -run 'TestE2E/SRV-01'
```

Flags after `--` go to `task e2e` in the guest (always with `-json` and
`-timeout 240m`). The command takes `HEAD` of your checkout, pushed or not,
starts the VM (it must be the only VM running), runs the tests, shuts the VM
down and writes the report. A full run takes about 1.5 to 2 hours; the
command waits at most 6 hours.

Use `task -x`. Without it `task` replaces the command's exit code with 201
on any failure. With it you get the real one:

| Code | Meaning |
|---|---|
| 0 | all tests passed |
| 1 | at least one test failed |
| 2 | refused, nothing started (no VM, another QEMU VM or `hlabd-dev` runs, port 2222 in use) |
| 3 | aborted: deadline, guest restart, no exit code, or a step before the run failed (the message names it) |

The report is `~/vm/reports/windows-<commit>.txt` (set `HLAB_TM_REPORTS`
for another folder) with the full test log beside it as
`windows-<commit>.log`; the last line on the screen is `report: <path>`.
It is plain text: a header with the system, commit, result, exit code and
log path, the counts of passed, failed, skipped and unfinished tests, then
the lists `failed:`, `skipped:` (each with its reason) and `passed:`.
`CAT-03` is skipped unless the hcloud context `HLab` exists (see
[Developer setup](setup.md#optional-access-to-the-real-hetzner-api)); every
other test must pass.

`task tm:test` tests the Windows commands themselves: it needs `HLAB_WINDOWS_ISO`, builds a Windows VM
of its own in `~/vm/windows11-test`, runs a short test in it and checks the
refusals and the report. It takes hours, deletes and rebuilds that folder
at its start (the VM stays afterwards, shut down), and is only needed after
you change `scripts/testmachine/`. It does not touch `~/vm/windows11`.
Its Linux rows (in `test/testmachine/linux_test.go`) together exceed its
900-minute limit; run them one at a time with `-- -run <regexp>`, and they
build their VMs in `~/vm/linux-test/`, not in `~/vm/linux/`.

## Linux run on the test machine

On the test machine, `task tm:linux:e2e` runs `task e2e:suite` in the
development VMs of the five checked systems, two at a time, for `HEAD` of
your checkout (pushed or not). Build the VMs first with
`task tm:linux:create`
([Developer setup](setup.md#the-linux-vms-on-a-linux-test-machine)).

```
task -x tm:linux:e2e
task -x tm:linux:e2e -- -run 'TestE2E/SRV-01'
HLAB_TM_LINUX_SYSTEMS="cachyos debian-13" task -x tm:linux:e2e
```

Flags after `--` go to `task e2e:suite` in the guests (always with `-json`
and `-timeout 240m`); `HLAB_TM_LINUX_SYSTEMS` limits the run to some of the
systems. The command refuses, starting nothing, when a VM is missing,
`hlabd-dev` runs on the host, another QEMU VM runs, or the SSH port of a VM
is in use. The screen shows `start <system>` and `end <system> passed`,
`failed` or `aborted`, then `report: <path>`. A run of all five systems
took 2 h 47 min; the package tests (`task e2e:package`) add about 22 min.
Use `task -x` for the real exit code: 0 all passed, 1 a system failed,
2 refused, 3 a system aborted (a step before the run failed or the run did
not end; its report says aborted).

The reports are in `~/vm/reports` (`HLAB_TM_REPORTS` for another folder):
`linux-<commit>.txt` combines the systems; per system there are
`<system>-<commit>.txt` (laid out like the Windows report above), `.log`
(the test log) and `.out` (the steps of the run).

## Tray run on the test machine

`task tm:linux:tray` installs the package of `HEAD` in a fresh VM of each
of the five desktops, operates the tray there and writes one sheet of
screenshots. It builds the desktop bases on its first run
([Developer setup](setup.md#the-desktop-vms-for-the-tray-check)).

```
task -x tm:linux:tray
task -x tm:linux:tray -- --rebuild
HLAB_TM_LINUX_SYSTEMS="debian-13 mint-27" task -x tm:linux:tray
```

`--rebuild` builds the bases anew. The last line is `sheet: <path>`, by
default `~/vm/reports/tray-<commit>.html`. The exit codes, the files and
how to read the sheet are in
[Release checks](release-checks.md#the-tray-check-lui-04-dui-01-to-dui-04).

`task tm:test -- -run TestTestMachineDesktop` tests the command itself; it
is slow and is only needed after you change `scripts/testmachine/` or
`tools/tmscreen/`.

## Catalogs

```
task catalog
```

regenerates `catalog\locations.json`, `server-types.json`,
`load-balancer-types.json` and `pricing.json` from the real Hetzner Cloud
API, and `storage-box-types.json` from `https://api.hetzner.com/v1`, all
pages of each (see
[Developer setup](setup.md#optional-access-to-the-real-hetzner-api)).
`catalog\images.json` is maintained by hand.

## Icons

```
task icons
```

draws the application icon, the four tray state icons, the icon
resources (`rsrc_windows_amd64.syso`) of `hlabd`, `hlab` and `hlab-tray`,
the frontend's `app-icon.svg` and the README banner `docs\images\banner.svg`
from one geometry in [tools/icons](../../tools/icons). The outputs are
committed; run it only after changing the icon, and commit what it writes.

## README screenshots

```
task docs:screenshots
```

renders the screenshots of the README into `docs\images`: the project
list and the "API tokens" section of a project console, each in light
and dark mode. It needs the development cloud running and the frontend
dependencies (it runs `task frontend:install`). It creates the sample
projects `demo-web`, `demo-staging` and `demo-ci` and a token in
`demo-web`, starts the e2e build of the tray program and runs the
Playwright project `screenshots` from `ui\frontend\tests\screenshots`
against its window. Afterwards it deletes the projects it created; a
token value never appears on a screenshot. Commit the new images.
