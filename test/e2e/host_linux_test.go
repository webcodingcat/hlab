//go:build e2e && linux

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The harness runs against the dev profile: unit hlabd-dev.service, group
// hlab-dev, binaries in bin/ of this working copy.
const (
	tag            = "hlabdev" // bridge, link and TAP prefix, VM prefix
	devService     = "hlabd-dev"
	releaseService = "hlabd"
	devGroup       = "hlab-dev"
	vmPrefix       = tag
	hlabExe        = "hlab"
	sshExe         = "ssh"
	sshKeygenExe   = "ssh-keygen"
	sftpExe        = "sftp"
	scpExe         = "scp"
	mgmtSocket     = "/run/hlab-dev/hlab.sock"
)

// portedRows are the milestone 1 rows that run on Linux; every other row
// skips until the phases 33 to 38 port it. The rows of linux_test.go are
// not part of it.
var portedRows = map[string]bool{
	"CLI-01":                  true,
	"CLI-02":                  true,
	"CLI-03":                  true,
	"CLI-04":                  true,
	"CLI-05":                  true,
	"CLI-06":                  true,
	"CLI-07":                  true,
	"CAT-03":                  true,
	"NET-02":                  true,
	"NET-03":                  true,
	"NET-04":                  true,
	"PIP-02":                  true,
	"FIP-02":                  true,
	"FW-02":                   true,
	"FW-03":                   true,
	"DNS-02":                  true,
	"RDNS-02":                 true,
	"LB-02":                   true,
	"LB-03":                   true,
	"LB-04":                   true,
	"LB-05":                   true,
	"META-01":                 true,
	"SBOX-03":                 true,
	"SBOX-03/compact":         true,
	"SBOX-04":                 true,
	"SBOX-04/smb":             true,
	"SBOX-04/webdav":          true,
	"SBOX-04/ftp":             true,
	"SBOX-05":                 true,
	"SBOX-06":                 true,
	"SBOX-07":                 true,
	"SBOX-11":                 true,
	"SBOX-12":                 true,
	"SBOX-12/smb":             true,
	"SBOX-12/webdav":          true,
	"SBOX-12/ftp":             true,
	"SBOX-13":                 true,
	"SBOX-14":                 true,
	"SBOX-15":                 true,
	"SBOX-16":                 true,
	"SBOX-18":                 true,
	"SBOX-19":                 true,
	"MCP-05":                  true,
	"CON-01":                  true,
	"FAULT-05":                true,
	"FAULT-06":                true,
	"FAULT-06/restart":        true,
	"FAULT-07/cut":            true,
	"FAULT-07/loss":           true,
	"FAULT-07/restart":        true,
	"FAULT-08/locations":      true,
	"FAULT-08/server":         true,
	"FAULT-08/restart":        true,
	"FAULT-09":                true,
	"FAULT-09/restart":        true,
	"FAULT-10":                true,
	"FAULT-10/restart":        true,
	"FAULT-11":                true,
	"SRV-01":                  true,
	"SRV-02":                  true,
	"SRV-03":                  true,
	"SRV-05":                  true,
	"SRV-07":                  true,
	"SRV-08":                  true,
	"SRV-08/own_snapshot":     true,
	"SRV-09":                  true,
	"SRV-10":                  true,
	"SRV-11":                  true,
	"SRV-12":                  true,
	"SRV-15":                  true,
	"SRV-16":                  true,
	"SRV-19":                  true,
	"SRV-21":                  true,
	"SRV-23":                  true,
	"SRV-24":                  true,
	"VOL-02":                  true,
	"VOL-03":                  true,
	"VOL-04":                  true,
	"LIFE-02":                 true,
	"LIFE-03":                 true,
	"LIFE-04":                 true,
	"LIFE-04/netplan_private": true,
	"UI-02":                   true,
	"UI-03":                   true,
	"UI-04":                   true,
	"UI-05":                   true,
	"UI-06":                   true,
	"UI-10":                   true,
	"UI-11":                   true,
	"UI-12":                   true,
	"UI-13":                   true,
	"UI-14":                   true,
	"UI-16":                   true,
	"UI-17":                   true,
	"UI-19":                   true,
}

// windowsOnlyRows run on Windows only; the reason names the Linux row that
// covers the requirement.
var windowsOnlyRows = map[string]string{
	"LIFE-01": "Windows only; LLIFE-01 in test/archpkg covers it on Linux",
	"PROJ-05": "Windows only; LLIFE-01 in test/archpkg covers it on Linux",
	"API-01":  "Windows only; LHOST-04 (host) covers it on Linux",
	"HOST-01": "Windows only; LHOST-04 (isolation) covers it on Linux",
	"HOST-03": "WSL2 only; no Linux counterpart",
	"LIFE-07": "Windows only; LLIFE-07 covers it on Linux",
	"UI-01":   "Windows only; LUI-01 covers it on Linux",
	"UI-15":   "Windows only; LUI-03 covers it on Linux",
	"DNS-03":  "Windows only; LDNS-01 covers it on Linux",
	"CERT-04": "Windows only; LDNS-04 covers it on Linux",
	"SBOX-22": "Windows only; LHOST-10 covers it on Linux",
	"INST-01": "Windows only; LPKG-01 in test/archpkg covers it on Linux",
}

// rowSkipped reports whether the row is skipped on this host, and why.
func rowSkipped(name string) (string, bool) {
	if portedRows[name] {
		return "", false
	}
	// A subtest of a row ("CLI-04/hcloud") runs with its ported row.
	if i := strings.Index(name, "/"); i >= 0 && portedRows[name[:i]] {
		return "", false
	}
	if why, ok := windowsOnlyRows[name]; ok {
		return why, true
	}
	return "not on Linux yet (phase 33-38)", true
}

// hostCheckUser refuses to run as root and without the membership of the
// group that may use the management socket.
func hostCheckUser() error {
	if os.Geteuid() == 0 {
		return errors.New("the end-to-end tests must run without root rights; start them as your own user")
	}
	g, err := lookupGroupID(devGroup)
	if err != nil {
		return fmt.Errorf("group %q: %w; run the dev setup once and log in again", devGroup, err)
	}
	groups, err := os.Getgroups()
	if err != nil {
		return err
	}
	if !slices.Contains(groups, g) {
		return fmt.Errorf("this session is not a member of group %q; add your user to it and log in again", devGroup)
	}
	return nil
}

func lookupGroupID(name string) (int, error) {
	b, err := os.ReadFile("/etc/group")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(line, ":")
		if len(f) >= 3 && f[0] == name {
			return strconv.Atoi(f[2])
		}
	}
	return 0, errors.New("not found")
}

// unitState is what systemctl show reports of a unit.
type unitState struct {
	LoadState   string
	ActiveState string
	ExecStart   string // path of the program
}

func showUnit(name string) (unitState, error) {
	out, err := exec.Command("systemctl", "show", "-p", "LoadState,ActiveState,ExecStart", name+".service").Output()
	if err != nil {
		return unitState{}, fmt.Errorf("systemctl show %s: %w", name, err)
	}
	var u unitState
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "LoadState":
			u.LoadState = v
		case "ActiveState":
			u.ActiveState = v
		case "ExecStart":
			// { path=/x/hlabd ; argv[]=... ; ... }
			if _, rest, ok := strings.Cut(v, "path="); ok {
				u.ExecStart, _, _ = strings.Cut(rest, " ;")
			}
		}
	}
	return u, nil
}

// guardProfiles refuses to run while the release cloud is active and
// checks that the dev unit runs the binary of this working copy.
func guardProfiles() error {
	rel, err := showUnit(releaseService)
	if err != nil {
		return err
	}
	if rel.ActiveState != "inactive" && rel.ActiveState != "failed" && rel.LoadState != "not-found" {
		return fmt.Errorf("the release cloud (unit %s.service) is %s; stop it before running the end-to-end tests", releaseService, rel.ActiveState)
	}
	dev, err := showUnit(devService)
	if err != nil {
		return err
	}
	if dev.LoadState != "loaded" {
		return fmt.Errorf("unit %s.service is not installed; run the dev setup once", devService)
	}
	want := filepath.Join(harness.root, "bin", "hlabd")
	if filepath.Clean(dev.ExecStart) != want {
		return fmt.Errorf("unit %s.service runs %q, not %q of this working copy; run the dev setup from this working copy", devService, dev.ExecStart, want)
	}
	return nil
}

// systemTool finds a tool on PATH.
func systemTool(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

// reloadSettings sends POST /mgmt/v1/settings/reload through the socket.
func reloadSettings() error {
	client := &http.Client{
		Timeout: time.Minute,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", mgmtSocket)
		}},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Post("http://hlab/mgmt/v1/settings/reload", "application/json", nil)
	if err != nil {
		return fmt.Errorf("POST /mgmt/v1/settings/reload: %w", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("POST /mgmt/v1/settings/reload: status %d", resp.StatusCode)
	}
	return nil
}

// qemuProc is a QEMU process of the dev profile.
type qemuProc struct {
	PID, PPID int
	Args      []string // /proc/<pid>/cmdline
}

// qemuProcesses lists the qemu-system-x86_64 processes whose -name starts
// with vmPrefix.
func qemuProcesses() ([]qemuProc, error) {
	dirs, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return nil, err
	}
	var procs []qemuProc
	for _, d := range dirs {
		pid, err := strconv.Atoi(filepath.Base(d))
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(d, "cmdline"))
		if err != nil || len(b) == 0 {
			continue // gone, or a kernel thread
		}
		args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		if filepath.Base(args[0]) != "qemu-system-x86_64" {
			continue
		}
		name := argAfter(args, "-name")
		name = strings.TrimPrefix(name, "guest=")
		name, _, _ = strings.Cut(name, ",")
		if !strings.HasPrefix(name, vmPrefix) {
			continue
		}
		stat, err := os.ReadFile(filepath.Join(d, "stat"))
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...; comm may hold spaces and brackets.
		s := string(stat)
		fields := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
		if len(fields) < 2 {
			continue
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		procs = append(procs, qemuProc{PID: pid, PPID: ppid, Args: args})
	}
	return procs, nil
}

// hlabdPID is the main process of the dev unit, 0 when it is stopped.
func hlabdPID() (int, error) {
	out, err := exec.Command("systemctl", "show", "-p", "MainPID", "--value", devService+".service").Output()
	if err != nil {
		return 0, fmt.Errorf("systemctl show %s: %w", devService, err)
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

// hostLinks lists the links whose name starts with prefix.
func hostLinks(prefix string) ([]string, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, i := range ifs {
		if strings.HasPrefix(i.Name, prefix) {
			names = append(names, i.Name)
		}
	}
	return names, nil
}

// hostRoutes lists the destinations of the routes of one protocol as
// prefixes.
func hostRoutes(protocol int) ([]string, error) {
	out, err := exec.Command("ip", "-j", "route", "show", "proto", strconv.Itoa(protocol)).Output()
	if err != nil {
		return nil, fmt.Errorf("ip route show proto %d: %w", protocol, err)
	}
	var routes []struct {
		Dst string `json:"dst"`
	}
	if len(strings.TrimSpace(string(out))) > 0 {
		if err := json.Unmarshal(out, &routes); err != nil {
			return nil, fmt.Errorf("ip route show proto %d: %w", protocol, err)
		}
	}
	var dsts []string
	for _, r := range routes {
		d := r.Dst
		if d != "default" && !strings.Contains(d, "/") {
			d += "/32"
		}
		dsts = append(dsts, d)
	}
	return dsts, nil
}

// resolveHost resolves a name to its IPv4 addresses through the system
// resolver (nsswitch), as the programs of the host do.
func resolveHost(ctx context.Context, name string) ([]string, error) {
	out, err := exec.CommandContext(ctx, "getent", "ahostsv4", name).Output()
	if err != nil {
		return nil, fmt.Errorf("getent ahostsv4 %s: %w", name, err)
	}
	var addrs []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && !slices.Contains(addrs, f[0]) {
			addrs = append(addrs, f[0])
		}
	}
	return addrs, nil
}

// resolverLink is what systemd-resolved holds for one link.
type resolverLink struct {
	DNS          []string
	Domains      []string // "~zone" for routing-only
	DefaultRoute bool
	Exists       bool
}

func readResolverLink(link string) (resolverLink, error) {
	if _, err := net.InterfaceByName(link); err != nil {
		return resolverLink{}, nil
	}
	rl := resolverLink{Exists: true}
	query := func(what string) ([]string, error) {
		out, err := exec.Command("resolvectl", what, link).Output()
		if err != nil {
			return nil, fmt.Errorf("resolvectl %s %s: %w", what, link, err)
		}
		// "Link 5 (name): value value"
		_, rest, _ := strings.Cut(string(out), "): ")
		return strings.Fields(rest), nil
	}
	var err error
	if rl.DNS, err = query("dns"); err != nil {
		return rl, err
	}
	if rl.Domains, err = query("domain"); err != nil {
		return rl, err
	}
	dr, err := query("default-route")
	if err != nil {
		return rl, err
	}
	rl.DefaultRoute = len(dr) > 0 && dr[0] == "yes"
	return rl, nil
}

// hostSnapshot is what the cloud must leave on the host as it found it.
type hostSnapshot struct {
	Forwarding     map[string]string    // /proc/sys/net/ipv4/ip_forward and conf/*/forwarding of links present before start
	FirewallMtimes map[string]time.Time // /etc/ufw/*, /etc/nftables.conf, /etc/firewalld, /etc/iptables (those that exist)
}

func takeHostSnapshot() (hostSnapshot, error) {
	s := hostSnapshot{Forwarding: map[string]string{}, FirewallMtimes: map[string]time.Time{}}
	files, err := filepath.Glob("/proc/sys/net/ipv4/conf/*/forwarding")
	if err != nil {
		return s, err
	}
	files = append(files, "/proc/sys/net/ipv4/ip_forward")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue // the link went away meanwhile
		}
		s.Forwarding[f] = strings.TrimSpace(string(b))
	}
	roots, _ := filepath.Glob("/etc/ufw/*")
	roots = append(roots, "/etc/nftables.conf", "/etc/firewalld", "/etc/iptables")
	for _, r := range roots {
		_ = filepath.WalkDir(r, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if info, err := d.Info(); err == nil {
				s.FirewallMtimes[p] = info.ModTime()
			}
			return nil
		})
	}
	return s, nil
}

// wantDiskFormat is the format of a server disk on this host.
const wantDiskFormat = "qcow2"

func settingsPath() string { return "/etc/hlab-dev/settings.toml" }

func defaultDataFolder() string { return "/var/lib/hlab-dev/data" }

// replaceFile writes a settings or own types file through a temporary file
// and a rename, which needs only write access to the folder (the file may
// belong to another user).
func replaceFile(file string, b []byte) error {
	tmp := file + ".e2e.tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// vmDef is the part of vm.json the harness reads.
type vmDef struct {
	Disks []struct {
		Path string
		LUN  int
	}
	DVDs []struct {
		Path string
		Slot int
	}
	Boot []struct {
		Kind string
		Slot int
	}
}

func vmDir(name string) string { return filepath.Join(dataFolder(), "vms", name) }

func readVMDef(name string) (vmDef, error) {
	var d vmDef
	b, err := os.ReadFile(filepath.Join(vmDir(name), "vm.json"))
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal(b, &d)
}

func vmExists(name string) (bool, error) {
	_, err := os.Stat(filepath.Join(vmDir(name), "vm.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// vmDisks reads the disks from vm.json and their format and size from
// qemu-img info.
func vmDisks(name string) ([]diskInfo, error) {
	d, err := readVMDef(name)
	if err != nil {
		return nil, err
	}
	var disks []diskInfo
	for _, dk := range d.Disks {
		out, err := exec.Command("qemu-img", "info", "-U", "--output=json", dk.Path).Output()
		if err != nil {
			return nil, fmt.Errorf("qemu-img info %s: %w", dk.Path, err)
		}
		var info struct {
			Format      string `json:"format"`
			VirtualSize int64  `json:"virtual-size"`
			ActualSize  int64  `json:"actual-size"`
		}
		if err := json.Unmarshal(out, &info); err != nil {
			return nil, fmt.Errorf("qemu-img info %s: %w", dk.Path, err)
		}
		disks = append(disks, diskInfo{Path: dk.Path, Format: info.Format, Thin: info.ActualSize < info.VirtualSize})
	}
	return disks, nil
}

// vmState is "Running" while the QEMU process of the pid file lives,
// "Saved" with a state file and no process, else "Off".
func vmState(name string) (string, error) {
	dir := vmDir(name)
	pidFile := filepath.Join(dir, "qemu.pid")
	if b, err := os.ReadFile(pidFile); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 1 {
			if cl, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil && strings.Contains(string(cl), pidFile) {
				return "Running", nil
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "state")); err == nil {
		return "Saved", nil
	}
	return "Off", nil
}

// firstBootDevice is the first entry of the boot order in vm.json: kind
// "dvd" or "disk", its slot and the path of its medium.
func firstBootDevice(vm string) (string, int, string, error) {
	d, err := readVMDef(vm)
	if err != nil {
		return "", 0, "", err
	}
	if len(d.Boot) == 0 {
		return "", 0, "", fmt.Errorf("vm.json of %s has no boot order", vm)
	}
	b := d.Boot[0]
	switch b.Kind {
	case "dvd":
		for _, dvd := range d.DVDs {
			if dvd.Slot == b.Slot {
				return b.Kind, b.Slot, dvd.Path, nil
			}
		}
	case "disk":
		for _, dk := range d.Disks {
			if dk.LUN == b.Slot {
				return b.Kind, b.Slot, dk.Path, nil
			}
		}
	}
	return b.Kind, b.Slot, "", nil
}

// hostLookup asks the host resolver for the A records of a name or, for an
// IP address, its PTR names; only DNS answers.
func hostLookup(query string, ptr bool) ([]string, error) {
	if !ptr {
		return resolveHost(context.Background(), query)
	}
	out, err := exec.Command("getent", "-s", "dns", "hosts", query).Output()
	if err != nil {
		return nil, fmt.Errorf("getent hosts %s: %w", query, err)
	}
	var names []string
	for _, f := range strings.Fields(string(out))[1:] {
		names = append(names, strings.TrimSuffix(f, "."))
	}
	return names, nil
}

// hostWSL is the shared WSL2 distro; Linux has none.
func hostWSL(t *testing.T) *wslEnv { return nil }

// curlHost runs curl on the host with args.
func curlHost(args ...string) (result, error) {
	return command(context.Background(), time.Minute, nil, "", "curl", append([]string{"-sS", "--max-time", "20"}, args...)...)
}

// The host observations of the LIFE cycle (restore file, route, NRPT)
// exist on Windows only; LLIFE-07 covers them on Linux.
type forwardingEntry struct{}

func readRestoreFile() ([]forwardingEntry, error) { return nil, nil }
func observeStopped([]forwardingEntry) []string   { return nil }
func observeStarted(string) []string              { return nil }

// askpassScript is the askpass script of a password login: it prints the
// password from the environment of the ssh process.
func askpassScript() (name, content string, mode os.FileMode) {
	return "askpass.sh", "#!/bin/sh\nprintf '%s\\n' \"$HLAB_E2E_PASSWORD\"\n", 0o700
}

// newWSL prepares the host itself as the client machine: a login bash and
// a temporary folder in ~/.cache with a copy of the run's key.
func newWSL(e *env) (*wslEnv, error) {
	w := &wslEnv{distro: "host"}
	key, err := os.ReadFile(e.key)
	if err != nil {
		return nil, err
	}
	script := "set -e\numask 077\nmkdir -p \"$HOME/.cache\"\n" +
		"find \"$HOME/.cache\" -maxdepth 1 -name 'hlab-e2e.*' -mmin +1440 -exec rm -rf -- {} +\n" +
		"d=$(mktemp -d \"$HOME/.cache/hlab-e2e.XXXXXXXX\")\ncat > \"$d/id_ed25519\" <<'HLAB_KEY_EOF'\n" +
		strings.TrimSpace(strings.ReplaceAll(string(key), "\r", "")) +
		"\nHLAB_KEY_EOF\nchmod 600 \"$d/id_ed25519\"\nprintf '%s' \"$d\"\n"
	r, err := w.run(context.Background(), 2*time.Minute, nil, script)
	if err != nil || !strings.HasPrefix(strings.TrimSpace(r.Stdout), "/") {
		return nil, fmt.Errorf("copying the test key into %s: %v (exit %d)\nstderr: %s", w.distro, err, r.ExitCode, r.Stderr)
	}
	w.dir = strings.TrimSpace(r.Stdout)
	w.key = w.dir + "/id_ed25519"
	return w, nil
}

// run feeds script to a login bash of the host through stdin.
func (w *wslEnv) run(ctx context.Context, timeout time.Duration, environ []string, script string) (result, error) {
	return command(ctx, timeout, environ, script, "bash", "-l", "-s")
}

// storageDataDisk is the data disk of the storage VM.
func storageDataDisk() string {
	return filepath.Join(dataFolder(), "storage", "data.qcow2")
}

// diskUsage is the allocated size of a disk: a qcow2 gives trimmed space
// back as holes and keeps its length (E97).
func diskUsage(t *testing.T, path string) int64 {
	t.Helper()
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	return st.Blocks * 512
}

// guestMouse is the guest's pointer device name: the QEMU USB tablet.
const guestMouse = "QEMU QEMU USB Tablet"

// hostPing reports whether one ping from the host to ip gets an answer.
func hostPing(ip string) bool {
	r, _ := command(context.Background(), 30*time.Second, nil, "", "ping", "-c", "1", "-W", "1", ip)
	return r.ExitCode == 0
}

var hostPingSummaryRe = regexp.MustCompile(`= [\d.]+/([\d.]+)/[\d.]+/([\d.]+) ms`)

// hostPingStats is the average and mdev in ms of ten pings from the host.
func hostPingStats(t *testing.T, ip string) pingStats {
	t.Helper()
	r, err := command(context.Background(), time.Minute, nil, "", "ping", "-c", "10", "-i", "0.2", "-W", "2", "-q", ip)
	m := hostPingSummaryRe.FindStringSubmatch(r.Stdout)
	if err != nil || m == nil {
		t.Fatalf("ping %s from the host: %v\n%s", ip, err, r)
	}
	avg, _ := strconv.ParseFloat(m[1], 64)
	mdev, _ := strconv.ParseFloat(m[2], 64)
	return pingStats{avg, mdev}
}

// vmDrives reads the disks of a VM from vm.json: the LUN is the controller
// location, the limit is not readable (D9) and stays 0.
func vmDrives(name string) ([]vmDrive, error) {
	d, err := readVMDef(name)
	if err != nil {
		return nil, err
	}
	var drives []vmDrive
	for _, k := range d.Disks {
		drives = append(drives, vmDrive{Path: k.Path, ControllerLocation: k.LUN})
	}
	return drives, nil
}

// checkNoFrozenServers checks that every fixture server answers ping from
// the host and A answers SSH; a frozen server would answer neither.
func checkNoFrozenServers(t *testing.T, f *faultFixture) {
	t.Helper()
	srvs := []*server{f.srv}
	if n, err := f.net(); err == nil {
		srvs = append(srvs, n.b.server, n.c.server)
	}
	for _, s := range srvs {
		waitHostPing(t, s, 5*time.Minute, "after stop and start")
	}
	f.e.waitSSH(t, f.srv, 5*time.Minute)
}

// checkNoDiskLimits checks that the volume and the system disk read faster
// than the bound of FAULT-10, so no limit is left; the limit itself is not
// readable by a normal user (D9).
func checkNoDiskLimits(t *testing.T, f *faultFixture) {
	t.Helper()
	f.e.waitSSH(t, f.srv, 5*time.Minute)
	vol := volumeDevice(f.volID)
	f.e.waitDevice(t, f.srv, vol, true)
	for name, dev := range map[string]string{
		"volume":      vol,
		"system disk": `/dev/$(lsblk -n -o PKNAME "$(findmnt -n -o SOURCE /)")`,
	} {
		if got := f.fioIOPS(t, dev); got <= 1000 {
			t.Errorf("IOPS of the %s after stop and start: %.1f, want more than 1000", name, got)
		}
	}
}

// hostSMBReset does nothing on Linux: the host holds no SMB connection.
func hostSMBReset(t *testing.T, n *faultNetFixture) {}

// hostSMBWorks returns the host's SMB access to the fault box: it lists the share with smbclient.
func hostSMBWorks(t *testing.T, n *faultNetFixture) func() error {
	t.Helper()
	box := n.box
	return func() error {
		dir := t.TempDir()
		creds := filepath.Join(dir, "creds")
		if err := os.WriteFile(creds, []byte("username="+box.Username+"\npassword="+box.Password+"\n"), 0o600); err != nil {
			return err
		}
		var last result
		var lastErr error
		if err := waitFor(2*time.Minute, 5*time.Second, func() (bool, error) {
			last, lastErr = command(context.Background(), time.Minute, nil, "", "smbclient", "//"+box.Server+"/backup", "-A", creds, "-m", "SMB3", "-c", "ls")
			return lastErr == nil && last.ExitCode == 0 && !strings.Contains(last.Stdout+last.Stderr, "NT_STATUS_"), nil
		}); err != nil {
			return fmt.Errorf("smbclient //%s/backup: %v (last: %v, exit %d, %s)", box.Server, err, lastErr, last.ExitCode, strings.ReplaceAll(last.Stderr, box.Password, "***"))
		}
		return nil
	}
}
