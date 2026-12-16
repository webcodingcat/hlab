//go:build e2e && linux

package e2e

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// hlabRouteProtocol is the routing protocol number of the routes hlab adds
// on the Linux host.
const hlabRouteProtocol = 98

// The rows below run as subtests of TestE2E on Linux.

// linuxSerialRows registers the Linux rows that stop and start the cloud.
// LDNS-01/stopped and LLIFE-07 share one stop and start (linuxCycle); each
// row checks what the cycle observed, so a filter selecting only one of
// them still runs the whole cycle.
func linuxSerialRows(t *testing.T) {
	t.Run("LDNS-01/stopped", logged(testLDNS01Stopped))
	t.Run("LLIFE-07", logged(testLLIFE07))
	t.Run("LHOST-02", logged(testLHOST02))
}

// linuxUIRows registers the Linux tray rows; they run after the milestone 1
// UI rows. LUI-03 uses the shared test build of the tray; LUI-01 starts
// its own GUI build and stops and starts the cloud, so it runs last.
func linuxUIRows(t *testing.T) {
	t.Run("LUI-03", logged(testLUI03))
	t.Run("LUI-01", logged(testLUI01))
}

// testLUI03: with "Trust CA" off, "Console" in the actions menu of the
// shared server makes the test build hold the window "Console: <name>";
// its page in the browser shows the screen, takes keys, and pointer moves,
// a left click and one wheel step reach the guest's tablet. If "Trust CA"
// is on, it is switched off for the row and on again afterwards.
func testLUI03(t *testing.T) {
	e, srv := sharedServer(t)
	trusted, err := caTrusted()
	if err != nil {
		t.Fatal(err)
	}
	if trusted {
		t.Cleanup(func() {
			if r, err := runHlab(context.Background(), 5*time.Minute, "ca", "trust", "on"); err != nil {
				t.Errorf("restore: hlab ca trust on: %v\n%s", err, r)
			}
		})
		if r, err := runHlab(context.Background(), 5*time.Minute, "ca", "trust", "off"); err != nil {
			t.Fatalf("hlab ca trust off: %v\n%s", err, r)
		}
	}
	in := startGuestInput(t, e, srv, guestMouse, "tablet")
	runSpec(t, "LUI-03", 5*time.Minute, []string{
		"HLAB_E2E_PROJECT=" + e.project,
		"HLAB_E2E_API_TOKEN=" + e.token,
		"HLAB_E2E_SERVER_ID=" + strconv.FormatInt(srv.ID, 10),
		"HLAB_E2E_SERVER_NAME=" + srv.Name,
	}, e.token)
	in.wait(t, 30*time.Second, "absolute moves, left button down and up, one wheel step from the console page", func(evs []inputEvent) bool {
		anyValue := func(int) bool { return true }
		moved := hasEvent(evs, evAbs, absX, anyValue) || hasEvent(evs, evAbs, absY, anyValue)
		down := hasEvent(evs, evKey, btnLeft, func(v int) bool { return v == 1 })
		up := hasEvent(evs, evKey, btnLeft, func(v int) bool { return v == 0 })
		wheel := hasEvent(evs, evRel, relWheel, func(v int) bool { return v != 0 })
		return moved && down && up && wheel
	})
}

// linuxParallelRows registers the other Linux rows; they run in parallel
// with the milestone 1 rows.
func linuxParallelRows(t *testing.T) {
	t.Run("LHOST-01", parallel(testLHOST01))
	t.Run("LHOST-04/host", parallel(testLHOST04Host))
	t.Run("LHOST-04/isolation", parallel(testLHOST04Isolation))
	t.Run("LHOST-05/internet", parallel(testLHOST05Internet))
	t.Run("LHOST-05/loopback", parallel(testLHOST05Loopback))
	t.Run("LDNS-01/running", parallel(testLDNS01Running))
	// LDNS-04 uses the shared load balancer of LB-02 to LB-05 in place of
	// CERT-04, which stays Windows-only.
	t.Run("LDNS-04", parallel(testLDNS04))
	// LHOST-11 uses the per-image servers SRV-23 and SRV-24 share.
	t.Run("LHOST-11", imageRow(testLHOST11))
	t.Run("LHOST-10", parallel(testLHOST10))
}

// testLHOST01: with the cloud running and one server, every QEMU process of
// the profile is a child of hlabd's main process and runs accel=kvm, and no
// libvirt process exists.
func testLHOST01(t *testing.T) {
	sharedServer(t)
	pid, err := hlabdPID()
	if err != nil {
		t.Fatalf("hlabd main PID: %v", err)
	}
	if pid <= 0 {
		t.Fatalf("hlabd main PID is %d; the dev service does not run", pid)
	}
	procs, err := qemuProcesses()
	if err != nil {
		t.Fatalf("QEMU processes: %v", err)
	}
	if len(procs) < 2 {
		t.Fatalf("%d QEMU processes of the profile, want at least the appliance and the shared server: %+v", len(procs), procs)
	}
	for _, p := range procs {
		if p.PPID != pid {
			t.Errorf("QEMU process %d (%s) has parent %d, want hlabd's main process %d", p.PID, argAfter(p.Args, "-name"), p.PPID, pid)
		}
		if m := argAfter(p.Args, "-machine"); !slices.Contains(strings.Split(m, ","), "accel=kvm") {
			t.Errorf("QEMU process %d (%s) runs -machine %q, want accel=kvm", p.PID, argAfter(p.Args, "-name"), m)
		}
	}
	if lv := libvirtProcesses(); len(lv) > 0 {
		t.Errorf("libvirt processes run: %v", lv)
	}
}

// argAfter returns the argument following flag, or "".
func argAfter(args []string, flag string) string {
	i := slices.Index(args, flag)
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	return args[i+1]
}

// libvirtProcesses lists the processes whose name is one of libvirt's
// daemons (libvirtd or the modular virt*d daemons).
func libvirtProcesses() []string {
	comms, _ := filepath.Glob("/proc/[0-9]*/comm")
	var found []string
	for _, c := range comms {
		b, err := os.ReadFile(c)
		if err != nil {
			continue // the process ended
		}
		name := strings.TrimSpace(string(b))
		if strings.HasPrefix(name, "libvirt") || (strings.HasPrefix(name, "virt") && strings.HasSuffix(name, "d")) {
			found = append(found, filepath.Base(filepath.Dir(c))+":"+name)
		}
	}
	return found
}

// testLHOST04Host: the host reaches the API by name with the run's token,
// and the server created with the hcloud CLI answers SSH on its public IPv4.
func testLHOST04Host(t *testing.T) {
	e, srv := sharedServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, locationsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+e.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", locationsURL, err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET %s: status %d, want 200", locationsURL, resp.StatusCode)
	}
	if r, err := e.ssh(srv, 2*time.Minute, "", "true"); err != nil || r.ExitCode != 0 {
		t.Errorf("ssh root@%s: %v\n%s", srv.IPv4, err, r)
	}
}

// publicNIC returns the guest interface holding the server's public IPv4
// and its MAC.
func publicNIC(t *testing.T, e *env, s *server) (dev, mac string) {
	t.Helper()
	script := `d=$(ip -o -4 addr show | awk '{split($4,a,"/"); if (a[1]=="` + s.IPv4 + `") {print $2; exit}}'); ` +
		`[ -n "$d" ] && echo "$d $(cat /sys/class/net/$d/address)"`
	fields := strings.Fields(e.guest(t, s, script))
	if len(fields) != 2 {
		t.Fatalf("%s: no interface with %s: %q", s.Name, s.IPv4, fields)
	}
	return fields[0], strings.ToLower(fields[1])
}

// testLHOST04Isolation: with a hand-made on-link /32 route from A to B's
// public IP, A never learns B's MAC and B sees no frame from A's MAC
// addressed to it, while A reaches B routed through the appliance.
func testLHOST04Isolation(t *testing.T) {
	e, a := sharedServer(t)
	takeServerSlots(t, 1)
	name := harness.runID + "-lhost04"
	t.Cleanup(func() {
		if err := e.deleteServer(name); err != nil {
			t.Errorf("delete %s: %v", name, err)
		}
	})
	b, err := e.createServer(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.waitReady(b); err != nil {
		t.Fatal(err)
	}
	aIf, aMAC := publicNIC(t, e, a)
	bIf, bMAC := publicNIC(t, e, b)

	e.guest(t, b, "command -v tcpdump")
	const unit = "hlab-lhost04"
	t.Cleanup(func() { _, _ = e.ssh(b, time.Minute, "", "systemctl stop "+unit) })
	filter := "ether src " + aMAC + " and (ether dst " + bMAC + " or host " + b.IPv4 + ")"
	e.guest(t, b, "systemd-run --unit="+unit+" --collect sh -c 'exec tcpdump -p -lnei "+bIf+
		" \""+filter+"\" >/run/"+unit+".out 2>/run/"+unit+".err'")
	var last result
	if err := waitFor(time.Minute, time.Second, func() (bool, error) {
		r, err := e.ssh(b, 30*time.Second, "", "grep -q 'listening on' /run/"+unit+".err")
		last = r
		return err == nil, nil
	}); err != nil {
		t.Fatalf("capture on %s of B did not start: %v\n%s", bIf, err, last)
	}

	// Routed through the appliance.
	e.waitPing(t, a, b.IPv4)

	t.Cleanup(func() {
		_, _ = e.ssh(a, time.Minute, "", "ip route del "+b.IPv4+"/32 dev "+aIf+"; ip neigh flush to "+b.IPv4)
	})
	e.guest(t, a, "ip route replace "+b.IPv4+"/32 dev "+aIf)
	for round := range 5 {
		out := e.guest(t, a, "ping -c 2 -W 1 "+b.IPv4+" >/dev/null; ip neigh show to "+b.IPv4+" dev "+aIf)
		if strings.Contains(strings.ToLower(out), bMAC) {
			t.Errorf("round %d: A's neighbour entry for %s on %s holds B's MAC %s: %q", round, b.IPv4, aIf, bMAC, out)
		}
	}

	out := e.guest(t, b, "systemctl stop "+unit+"; cat /run/"+unit+".out")
	if s := strings.TrimSpace(out); s != "" {
		t.Errorf("B saw frames from A's MAC addressed to it on %s:\n%s", bIf, s)
	}
}

// testLHOST05Internet: a server fetches https://deb.debian.org/ and resolves
// deb.debian.org; the host's forwarding settings and firewall files are as
// before the harness started the cloud.
func testLHOST05Internet(t *testing.T) {
	e, srv := sharedServer(t)
	var last result
	if err := waitFor(3*time.Minute, 5*time.Second, func() (bool, error) {
		r, err := e.ssh(srv, time.Minute, "", "getent hosts deb.debian.org")
		last = r
		return err == nil && strings.TrimSpace(r.Stdout) != "", nil
	}); err != nil {
		t.Errorf("server %s: getent hosts deb.debian.org: %v\n%s", srv.Name, err, last)
	}
	if err := waitFor(3*time.Minute, 5*time.Second, func() (bool, error) {
		r, err := e.ssh(srv, time.Minute, "", "curl -sS -o /dev/null -w '%{http_code}' --max-time 20 https://deb.debian.org/")
		last = r
		return err == nil && strings.TrimSpace(r.Stdout) == "200", nil
	}); err != nil {
		t.Errorf("server %s: https://deb.debian.org/ did not answer 200: %v\n%s", srv.Name, err, last)
	}

	now, err := takeHostSnapshot()
	if err != nil {
		t.Fatalf("host snapshot: %v", err)
	}
	for _, c := range hostChanges(harness.hostBefore, now) {
		t.Error(c)
	}
}

// hostChanges lists how now differs from before in the forwarding settings
// (of the links present before) and the firewall configuration files.
func hostChanges(before, now hostSnapshot) []string {
	var changes []string
	for k, v := range before.Forwarding {
		if nv, ok := now.Forwarding[k]; ok && nv != v {
			changes = append(changes, fmt.Sprintf("forwarding %s is %q, was %q", k, nv, v))
		}
	}
	for f, m := range before.FirewallMtimes {
		nm, ok := now.FirewallMtimes[f]
		switch {
		case !ok:
			changes = append(changes, fmt.Sprintf("firewall file %s is gone", f))
		case !nm.Equal(m):
			changes = append(changes, fmt.Sprintf("firewall file %s modified at %s, was %s", f, nm, m))
		}
	}
	for f := range now.FirewallMtimes {
		if _, ok := before.FirewallMtimes[f]; !ok {
			changes = append(changes, fmt.Sprintf("firewall file %s was created", f))
		}
	}
	slices.Sort(changes)
	return changes
}

// testLHOST05Loopback: a server cannot open a TCP connection to hlabd's API
// on the host's loopback through the user network within 5 s.
func testLHOST05Loopback(t *testing.T) {
	e, srv := sharedServer(t)
	out := e.guest(t, srv, "timeout 5 bash -c 'exec 3<>/dev/tcp/10.0.2.2/8780' 2>/dev/null; echo rc=$?")
	if strings.TrimSpace(out) == "rc=0" {
		t.Errorf("server %s opened a TCP connection to 10.0.2.2:8780", srv.Name)
	}
}

// waitResolves waits until name resolves on the host to want.
func waitResolves(name, want string) error {
	var got []string
	var rerr error
	err := waitFor(dnsWait, 3*time.Second, func() (bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, rerr = resolveHost(ctx, name)
		return slices.Contains(got, want), nil
	})
	if err != nil {
		return fmt.Errorf("getent %s gave %v (%v), want %s: %w", name, got, rerr, want, err)
	}
	return nil
}

// waitUnresolved waits until name no longer resolves on the host.
func waitUnresolved(name string) error {
	var got []string
	err := waitFor(dnsWait, 3*time.Second, func() (bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, _ = resolveHost(ctx, name)
		return len(got) == 0, nil
	})
	if err != nil {
		return fmt.Errorf("getent %s still gives %v: %w", name, got, err)
	}
	return nil
}

// testLDNS01Running: while the cloud runs, api.hetzner.internal and a zone's
// record resolve on the host through nss, example.com resolves to a public
// address, and the host link carries only routing domains, default route off.
func testLDNS01Running(t *testing.T) {
	e := sharedEnv(t)
	const addr = "198.51.100.9"
	zone := zoneName("ldns01")
	e.createZone(t, zone, []map[string]any{{
		"name": "www", "type": "A", "records": []map[string]any{{"value": addr}},
	}})
	if err := waitResolves("api.hetzner.internal", applianceDNS); err != nil {
		t.Error(err)
	}
	if err := waitResolves("www."+zone, addr); err != nil {
		t.Error(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	got, err := resolveHost(ctx, "example.com")
	if err != nil || len(got) == 0 {
		t.Errorf("getent example.com: %v %v", got, err)
	}
	own := netip.MustParsePrefix(publicRange)
	for _, g := range got {
		a, perr := netip.ParseAddr(g)
		if perr != nil || !a.IsGlobalUnicast() || a.IsPrivate() || own.Contains(a) {
			t.Errorf("example.com resolves to %s, want a public address", g)
		}
	}

	link := tag + "-host"
	rl, err := readResolverLink(link)
	if err != nil {
		t.Fatalf("resolvectl %s: %v", link, err)
	}
	if !rl.Exists || len(rl.Domains) == 0 {
		t.Errorf("%s has no resolver domains: %+v", link, rl)
	}
	for _, d := range rl.Domains {
		if !strings.HasPrefix(d, "~") {
			t.Errorf("%s has domain %q, want only routing domains (~)", link, d)
		}
	}
	if rl.DefaultRoute {
		t.Errorf("%s is a default route for DNS, want off", link)
	}
}

// linuxCycle is the one stop and start of the cloud the serial Linux rows
// share. It observes, after the stop and after the start, everything the
// rows check; the rows then judge the observations.
var linuxCycle struct {
	once sync.Once
	err  error // the stop or start itself failed

	zone, record, recordAddr string

	// After `hlab cloud stop`.
	stopNamesGone []error // api.hetzner.internal and the record still resolve
	stopResolver  resolverLink
	stopLinks     []string
	stopRoutes    []string
	stopQEMU      []qemuProc
	stopHost      []string // changes against the snapshot before the harness started the cloud

	// After `hlab cloud start`.
	startNames  []error // api.hetzner.internal and the record do not resolve
	startLinks  []string
	startRoutes []string
	startSSH    error
}

// runLinuxCycle runs the shared stop and start once and records what it saw.
func runLinuxCycle(t *testing.T) {
	t.Helper()
	c := &linuxCycle
	c.once.Do(func() { c.err = linuxCycleRun(t) })
	if c.err != nil {
		t.Fatalf("shared stop and start: %v", c.err)
	}
}

func linuxCycleRun(t *testing.T) error {
	c := &linuxCycle
	e, srv := sharedServer(t)
	c.zone = zoneName("lstop")
	c.record = "www." + c.zone
	c.recordAddr = "198.51.100.10"
	e.createZone(t, c.zone, []map[string]any{{
		"name": "www", "type": "A", "records": []map[string]any{{"value": c.recordAddr}},
	}})
	for name, want := range map[string]string{"api.hetzner.internal": applianceDNS, c.record: c.recordAddr} {
		if err := waitResolves(name, want); err != nil {
			return fmt.Errorf("before the stop: %w", err)
		}
	}

	ctx := context.Background()
	if r, err := runHlab(ctx, 10*time.Minute, "cloud", "stop"); err != nil || r.ExitCode != 0 {
		return fmt.Errorf("hlab cloud stop: %v\n%s", err, r)
	}
	if err := waitCloudState("stopped", 10*time.Minute); err != nil {
		return err
	}
	if err := waitFor(5*time.Minute, 2*time.Second, func() (bool, error) {
		pid, err := hlabdPID()
		return err == nil && pid == 0, nil
	}); err != nil {
		return fmt.Errorf("hlabd did not end after the stop: %w", err)
	}

	for _, name := range []string{"api.hetzner.internal", c.record} {
		if err := waitUnresolved(name); err != nil {
			c.stopNamesGone = append(c.stopNamesGone, err)
		}
	}
	var err error
	if c.stopResolver, err = readResolverLink(tag + "-host"); err != nil {
		return fmt.Errorf("resolvectl after the stop: %w", err)
	}
	if c.stopLinks, err = hostLinks(tag); err != nil {
		return fmt.Errorf("links after the stop: %w", err)
	}
	if c.stopRoutes, err = hostRoutes(hlabRouteProtocol); err != nil {
		return fmt.Errorf("routes after the stop: %w", err)
	}
	if c.stopQEMU, err = qemuProcesses(); err != nil {
		return fmt.Errorf("QEMU processes after the stop: %w", err)
	}
	snap, err := takeHostSnapshot()
	if err != nil {
		return fmt.Errorf("host snapshot after the stop: %w", err)
	}
	c.stopHost = hostChanges(harness.hostBefore, snap)

	if r, err := runHlab(ctx, 10*time.Minute, "cloud", "start"); err != nil || r.ExitCode != 0 {
		return fmt.Errorf("hlab cloud start: %v\n%s", err, r)
	}
	if err := waitCloudState("running", 15*time.Minute); err != nil {
		return err
	}
	for name, want := range map[string]string{"api.hetzner.internal": applianceDNS, c.record: c.recordAddr} {
		if err := waitResolves(name, want); err != nil {
			c.startNames = append(c.startNames, err)
		}
	}
	if c.startLinks, err = hostLinks(tag); err != nil {
		return fmt.Errorf("links after the start: %w", err)
	}
	if c.startRoutes, err = hostRoutes(hlabRouteProtocol); err != nil {
		return fmt.Errorf("routes after the start: %w", err)
	}
	c.startSSH = e.waitReady(srv)
	return nil
}

// testLDNS01Stopped: after `hlab cloud stop` the names no longer resolve on
// the host and the host link has no resolver entry; after `hlab cloud start`
// they resolve again.
func testLDNS01Stopped(t *testing.T) {
	runLinuxCycle(t)
	c := &linuxCycle
	for _, err := range c.stopNamesGone {
		t.Errorf("after the stop: %v", err)
	}
	if r := c.stopResolver; r.Exists && (len(r.DNS) > 0 || len(r.Domains) > 0) {
		t.Errorf("after the stop %s-host still has a resolver entry: %+v", tag, r)
	}
	for _, err := range c.startNames {
		t.Errorf("after the start: %v", err)
	}
}

// testLLIFE07: after `hlab cloud stop` no link of the tag, no route of
// protocol 98 and no QEMU process of the profile exist and the host's
// forwarding settings and firewall files are unchanged; after `hlab cloud
// start` the bridge, the host link and the route are back and the shared
// server answers SSH.
func testLLIFE07(t *testing.T) {
	runLinuxCycle(t)
	c := &linuxCycle
	if len(c.stopLinks) > 0 {
		t.Errorf("after the stop links of %s remain: %v", tag, c.stopLinks)
	}
	if len(c.stopRoutes) > 0 {
		t.Errorf("after the stop routes of protocol %d remain: %v", hlabRouteProtocol, c.stopRoutes)
	}
	if len(c.stopQEMU) > 0 {
		t.Errorf("after the stop QEMU processes of the profile remain: %+v", c.stopQEMU)
	}
	for _, ch := range c.stopHost {
		t.Errorf("after the stop: %s", ch)
	}

	for _, l := range []string{tag, tag + "-host"} {
		if !slices.Contains(c.startLinks, l) {
			t.Errorf("after the start link %s is missing (links %v)", l, c.startLinks)
		}
	}
	if !slices.Contains(c.startRoutes, publicRange) {
		t.Errorf("after the start no route of protocol %d to %s (routes %v)", hlabRouteProtocol, publicRange, c.startRoutes)
	}
	if c.startSSH != nil {
		t.Errorf("after the start the shared server does not answer SSH: %v", c.startSSH)
	}
}

// kvmSettingRe matches the kvm key of the [cloud] section, the only key of
// that name in settings.toml.
var kvmSettingRe = regexp.MustCompile(`(?m)^[ \t]*kvm[ \t]*=.*$`)

// testLHOST02: with kvm = false in settings.toml and the cloud stopped and
// started, `hlab cloud status` prints a problem saying servers run slower, a
// server created with the hcloud CLI boots, answers SSH and runs accel=tcg;
// with the setting restored and the cloud restarted the problem is gone and
// QEMU runs accel=kvm.
func testLHOST02(t *testing.T) {
	e := sharedEnv(t)
	path := settingsPath()
	orig, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read %s: %v", path, err)
	}
	restored := false
	restore := func() error {
		if existed {
			return os.WriteFile(path, orig, 0o644)
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	// A row that fails before the restore leaves the cloud with KVM again
	// for the rows after it.
	t.Cleanup(func() {
		if restored {
			return
		}
		if err := restore(); err != nil {
			t.Errorf("restore %s: %v", path, err)
			return
		}
		if err := restartCloud(); err != nil {
			t.Errorf("restart with the settings restored: %v", err)
		}
	})

	if err := writeKVMSetting(path, orig, false); err != nil {
		t.Fatalf("write kvm = false to %s: %v", path, err)
	}
	if err := restartCloud(); err != nil {
		t.Fatalf("restart with kvm = false: %v", err)
	}
	status := cloudStatusText(t)
	if !strings.Contains(status, "servers run slower") {
		t.Errorf("hlab cloud status with kvm = false prints no problem saying servers run slower:\n%s", status)
	}
	t.Run("tray", logged(testLHOST02Tray))

	takeServerSlots(t, 1)
	srv := ownServer(t, e, "lhost02")
	if r, err := e.ssh(srv, 2*time.Minute, "", "true"); err != nil || r.ExitCode != 0 {
		t.Errorf("ssh root@%s with kvm = false: %v\n%s", srv.IPv4, err, r)
	}
	if accel, err := vmAccel(vmName(srv.ID)); err != nil {
		t.Errorf("with kvm = false: %v", err)
	} else if accel != "tcg" {
		t.Errorf("with kvm = false the QEMU process of %s runs accel=%s, want tcg", srv.Name, accel)
	}

	restored = true
	if err := restore(); err != nil {
		t.Fatalf("restore %s: %v", path, err)
	}
	if err := restartCloud(); err != nil {
		t.Fatalf("restart with the settings restored: %v", err)
	}
	status = cloudStatusText(t)
	if strings.Contains(status, "servers run slower") {
		t.Errorf("hlab cloud status with the settings restored still prints the problem:\n%s", status)
	}
	procs, err := qemuProcesses()
	if err != nil {
		t.Fatalf("QEMU processes: %v", err)
	}
	if len(procs) == 0 {
		t.Fatal("with the settings restored no QEMU process of the profile runs")
	}
	for _, p := range procs {
		if m := argAfter(p.Args, "-machine"); !slices.Contains(strings.Split(m, ","), "accel=kvm") {
			t.Errorf("with the settings restored QEMU process %d (%s) runs -machine %q, want accel=kvm", p.PID, argAfter(p.Args, "-name"), m)
		}
	}
}

// writeKVMSetting writes cur to path with [cloud] kvm set to on, keeping
// the rest.
func writeKVMSetting(path string, cur []byte, on bool) error {
	line := fmt.Sprintf("kvm = %t", on)
	var next string
	switch text := string(cur); {
	case kvmSettingRe.MatchString(text):
		next = kvmSettingRe.ReplaceAllLiteralString(text, line)
	case cloudSectionRe.MatchString(text):
		loc := cloudSectionRe.FindStringIndex(text)
		next = text[:loc[1]] + "\n" + line + text[loc[1]:]
	default:
		next = text + "\n[cloud]\n" + line + "\n"
	}
	return os.WriteFile(path, []byte(next), 0o644)
}

// restartCloud stops the cloud, waits until hlabd has ended, so the next
// start reads settings.toml again, and starts it.
func restartCloud() error {
	ctx := context.Background()
	if r, err := runHlab(ctx, 10*time.Minute, "cloud", "stop"); err != nil || r.ExitCode != 0 {
		return fmt.Errorf("hlab cloud stop: %v\n%s", err, r)
	}
	if err := waitCloudState("stopped", 10*time.Minute); err != nil {
		return err
	}
	if err := waitFor(5*time.Minute, 2*time.Second, func() (bool, error) {
		pid, err := hlabdPID()
		return err == nil && pid == 0, nil
	}); err != nil {
		return fmt.Errorf("hlabd did not end after the stop: %w", err)
	}
	if r, err := runHlab(ctx, 10*time.Minute, "cloud", "start"); err != nil || r.ExitCode != 0 {
		return fmt.Errorf("hlab cloud start: %v\n%s", err, r)
	}
	return waitCloudState("running", 15*time.Minute)
}

// cloudStatusText is the output of `hlab cloud status`.
func cloudStatusText(t *testing.T) string {
	t.Helper()
	r, err := runHlab(context.Background(), time.Minute, "cloud", "status")
	if err != nil {
		t.Fatalf("hlab cloud status: %v\n%s", err, r)
	}
	return r.Stdout + r.Stderr
}

// vmAccel returns the accelerator of the QEMU process of the VM.
func vmAccel(vm string) (string, error) {
	procs, err := qemuProcesses()
	if err != nil {
		return "", fmt.Errorf("QEMU processes: %w", err)
	}
	for _, p := range procs {
		name, _, _ := strings.Cut(strings.TrimPrefix(argAfter(p.Args, "-name"), "guest="), ",")
		if name != vm {
			continue
		}
		for _, opt := range strings.Split(argAfter(p.Args, "-machine"), ",") {
			if a, ok := strings.CutPrefix(opt, "accel="); ok {
				return a, nil
			}
		}
		return "", fmt.Errorf("QEMU process %d of %s has no accel in -machine %q", p.PID, vm, argAfter(p.Args, "-machine"))
	}
	return "", fmt.Errorf("no QEMU process of %s", vm)
}

// biosProbe prints "efi" or "bios" for /sys/firmware/efi and then the DMI
// BIOS vendor.
const biosProbe = "if [ -d /sys/firmware/efi ]; then echo efi; else echo bios; fi; cat /sys/class/dmi/id/bios_vendor"

// checkLegacyBIOS fails the test unless the server has no
// /sys/firmware/efi and reports the DMI BIOS vendor SeaBIOS.
func checkLegacyBIOS(t *testing.T, e *env, s *server) {
	t.Helper()
	r, err := e.ssh(s, time.Minute, "", biosProbe)
	if err != nil {
		t.Fatalf("firmware probe on %s: %v\n%s", s.Name, err, r)
	}
	lines := strings.Split(strings.TrimSpace(r.Stdout), "\n")
	if len(lines) < 2 {
		t.Fatalf("firmware probe on %s printed %q, want two lines", s.Name, r.Stdout)
	}
	if mode := strings.TrimSpace(lines[0]); mode != "bios" {
		t.Errorf("%s has /sys/firmware/efi (%s), want a legacy BIOS boot", s.Name, mode)
	}
	if vendor := strings.TrimSpace(lines[1]); vendor != "SeaBIOS" {
		t.Errorf("%s reports DMI BIOS vendor %q, want SeaBIOS", s.Name, vendor)
	}
}

// testLHOST11: on Linux the shared server and the server of every system
// image of CAT-06 and CAT-09 boot with legacy BIOS: no /sys/firmware/efi,
// DMI BIOS vendor SeaBIOS.
func testLHOST11(t *testing.T) {
	e := sharedEnv(t)
	startImageRow(t, e)
	t.Run("shared", logged(func(t *testing.T) {
		e, s := sharedServer(t)
		checkLegacyBIOS(t, e, s)
	}))
	runImageCases(t, imageNames, func(t *testing.T, key string) {
		f := imageFixture(t, key)
		checkLegacyBIOS(t, e, f.srv)
	})
}

// linuxCABundle is the system bundle curl and OpenSSL read on the host.
const linuxCABundle = "/etc/ssl/certs/ca-certificates.crt"

// testLDNS04: after `hlab ca trust on` the hlab CA is in the system bundle
// and a plain curl to the shared load balancer's managed certificate
// succeeds; after `hlab ca trust off` the CA is gone from the bundle and
// curl fails with exit 60 (the peer certificate cannot be verified).
func testLDNS04(t *testing.T) {
	lb := sharedLB(t)
	url := "https://www." + lb.zone + "/"

	file := filepath.Join(t.TempDir(), "hlab-ca.pem")
	if r, err := runHlab(context.Background(), time.Minute, "ca", "export", file); err != nil {
		t.Fatalf("hlab ca export: %v\n%s", err, r)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read exported CA: %v", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatalf("exported CA is no PEM certificate: %q", data)
	}
	caBody := base64.StdEncoding.EncodeToString(block.Bytes)

	trust := func(state string) {
		t.Helper()
		if r, err := runHlab(context.Background(), 5*time.Minute, "ca", "trust", state); err != nil {
			t.Fatalf("hlab ca trust %s: %v\n%s", state, err, r)
		}
	}
	t.Cleanup(func() {
		if r, err := runHlab(context.Background(), 5*time.Minute, "ca", "trust", "off"); err != nil {
			t.Errorf("cleanup: hlab ca trust off: %v\n%s", err, r)
		}
	})

	inBundle := func() (bool, error) {
		b, err := os.ReadFile(linuxCABundle)
		if err != nil {
			return false, err
		}
		flat := strings.NewReplacer("\r", "", "\n", "").Replace(string(b))
		return strings.Contains(flat, caBody), nil
	}
	wait := func(what string, want bool) {
		t.Helper()
		err := waitFor(2*time.Minute, 2*time.Second, func() (bool, error) {
			got, err := inBundle()
			return got == want, err
		})
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}

	trust("on")
	wait("CA in "+linuxCABundle+" after trust on", true)
	if r, err := curlHost("-o", "/dev/null", url); err != nil {
		t.Errorf("curl %s on the host with trust on: %v\n%s", url, err, r)
	}

	trust("off")
	wait("CA gone from "+linuxCABundle+" after trust off", false)
	if r, _ := curlHost("-o", "/dev/null", url); r.ExitCode != 60 {
		t.Errorf("curl %s on the host with trust off: exit %d, want 60 (verification failed)\n%s", url, r.ExitCode, r)
	}
}

// testLHOST02Tray: while the cloud runs without KVM, the status line of the
// tray's test build carries the warning.
func testLHOST02Tray(t *testing.T) {
	sharedTray(t)
	const want = "without KVM, servers run slower"
	var last string
	if err := waitFor(2*time.Minute, 2*time.Second, func() (bool, error) {
		var m struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(trayCall(t, "main.TrayTest.State"), &m); err != nil {
			return false, fmt.Errorf("TrayTest.State: %w", err)
		}
		last = m.Status
		return strings.Contains(m.Status, want), nil
	}); err != nil {
		t.Errorf("tray status line with kvm = false does not carry %q: %v; last %q", want, err, last)
	}
}
