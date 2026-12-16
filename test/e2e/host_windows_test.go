//go:build e2e && windows

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

// The harness runs against the dev profile: service hlab-dev, data folder
// %ProgramData%\hlab-dev, binaries in bin\ of this working copy.
const (
	devService     = "hlab-dev"
	releaseService = "hlab"
	vmPrefix       = "hlab-dev"
	hlabExe        = "hlab.exe"
	sshExe         = "ssh.exe"
	sshKeygenExe   = "ssh-keygen.exe"
	sftpExe        = "sftp.exe"
	scpExe         = "scp.exe"
	// managementPipe is the management API of the dev profile.
	managementPipe = `\\.\pipe\hlab-dev`
)

// hostSnapshot is only taken on Linux.
type hostSnapshot struct{}

func takeHostSnapshot() (hostSnapshot, error) { return hostSnapshot{}, nil }

// rowSkipped: every row runs on Windows.
func rowSkipped(string) (string, bool) { return "", false }

// The Linux rows do not exist on Windows.
func linuxSerialRows(*testing.T)   {}
func linuxParallelRows(*testing.T) {}

// hostCheckUser refuses elevated rights.
func hostCheckUser() error {
	elevated, err := isElevated()
	if err != nil {
		return err
	}
	if elevated {
		return errors.New("the end-to-end tests must run without elevated rights; start the terminal normally")
	}
	return nil
}

// systemTool prefers the Windows OpenSSH tools over others on PATH.
func systemTool(name string) string {
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

func guardProfiles() error {
	svcs, err := services(releaseService, devService)
	if err != nil {
		return err
	}
	if rel, ok := svcs[releaseService]; ok && rel.State != "Stopped" {
		return fmt.Errorf("the release cloud (service %q) is %s; stop it before running the end-to-end tests", releaseService, rel.State)
	}
	dev, ok := svcs[devService]
	if !ok {
		return fmt.Errorf("service %q is not installed; run scripts\\dev-setup.ps1 once in an administrator terminal", devService)
	}
	want := filepath.Join(harness.root, "bin", "hlabd.exe")
	got := serviceExe(dev.PathName)
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(want)) {
		return fmt.Errorf("service %q runs %q, not %q of this working copy; run scripts\\dev-setup.ps1 from this working copy", devService, got, want)
	}
	return nil
}

// serviceExe extracts the program from a service command line.
func serviceExe(pathName string) string {
	p := strings.TrimSpace(pathName)
	if strings.HasPrefix(p, `"`) {
		if i := strings.Index(p[1:], `"`); i >= 0 {
			return p[1 : i+1]
		}
	}
	if i := strings.Index(strings.ToLower(p), ".exe"); i >= 0 {
		return p[:i+4]
	}
	return p
}

// reloadSettings sends POST /mgmt/v1/settings/reload through the pipe.
func reloadSettings() error {
	client := &http.Client{
		Timeout: time.Minute,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return winio.DialPipeContext(ctx, managementPipe)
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

// wantDiskFormat is the format of a server disk on this host.
const wantDiskFormat = "vhdx"

func vmDisks(name string) ([]diskInfo, error) {
	var raw []struct {
		Path    string
		VhdType string
	}
	script := fmt.Sprintf(`ConvertTo-Json -Compress -InputObject @(Get-VMHardDiskDrive -VMName '%s' | ForEach-Object { $v = Get-VHD -Path $_.Path; [pscustomobject]@{ Path = [string]$v.Path; VhdType = [string]$v.VhdType } })`, name)
	if err := powershellJSON(context.Background(), script, &raw); err != nil {
		return nil, err
	}
	var disks []diskInfo
	for _, d := range raw {
		format := strings.ToLower(strings.TrimPrefix(filepath.Ext(d.Path), "."))
		disks = append(disks, diskInfo{Path: d.Path, Format: format, Thin: d.VhdType == "Dynamic"})
	}
	return disks, nil
}

func vmExists(name string) (bool, error) {
	var n int
	err := powershellJSON(context.Background(),
		fmt.Sprintf(`ConvertTo-Json -InputObject @(Get-VM -Name '%s' -ErrorAction SilentlyContinue).Count`, name), &n)
	return n > 0, err
}

// vmState is the Get-VM state: "Off", "Running", "Saved" or another.
func vmState(name string) (string, error) {
	var state string
	err := powershellJSON(context.Background(),
		fmt.Sprintf(`ConvertTo-Json -InputObject ([string](Get-VM -Name '%s').State)`, name), &state)
	return state, err
}

// firstBootDevice is the first entry of the firmware boot order: kind "dvd"
// or "disk", its slot and the path of its medium.
func firstBootDevice(vm string) (string, int, string, error) {
	var fw struct {
		Kind string
		Slot int
		Path string
	}
	script := fmt.Sprintf(`$d = (Get-VMFirmware -VMName '%s').BootOrder[0].Device; ConvertTo-Json -Compress -InputObject ([pscustomobject]@{ Kind = [string]$d.GetType().Name; Slot = [int]$d.ControllerLocation; Path = [string]$d.Path })`, vm)
	if err := powershellJSON(context.Background(), script, &fw); err != nil {
		return "", 0, "", err
	}
	kind := "disk"
	if strings.Contains(fw.Kind, "DvdDrive") {
		kind = "dvd"
	}
	return kind, fw.Slot, fw.Path, nil
}

func defaultDataFolder() string {
	return filepath.Join(os.Getenv("ProgramData"), "hlab-dev", "data")
}

func settingsPath() string {
	return filepath.Join(os.Getenv("ProgramData"), "hlab-dev", "settings.toml")
}

// hostLookup asks the host resolver (through NRPT) for the A records of a
// name or, for an IP address, its PTR names.
func hostLookup(query string, ptr bool) ([]string, error) {
	q := strings.ReplaceAll(query, "'", "''")
	script := "ConvertTo-Json -Compress -InputObject @(Resolve-DnsName -Name '" + q + "' -Type A -DnsOnly -ErrorAction Stop |" +
		" ForEach-Object { $_.IP4Address } | Where-Object { $_ })"
	if ptr {
		script = "ConvertTo-Json -Compress -InputObject @(Resolve-DnsName -Name '" + q + "' -Type PTR -DnsOnly -ErrorAction Stop |" +
			" ForEach-Object { $_.NameHost } | Where-Object { $_ })"
	}
	var got []string
	err := powershellJSON(context.Background(), script, &got)
	return got, err
}

// hostWSL is the shared WSL2 distro.
func hostWSL(t *testing.T) *wslEnv {
	_, w := sharedWSL(t)
	return w
}

// curlHost runs curl.exe on the host with args.
func curlHost(args ...string) (result, error) {
	return command(context.Background(), time.Minute, nil, "", "curl.exe", append([]string{"-sS", "--max-time", "20"}, args...)...)
}

// forwardingEntry is an adapter's IPv4 forwarding as hostnet-restore.json
// records it and Get-NetIPInterface reports it.
type forwardingEntry struct {
	Alias      string `json:"alias"`
	Forwarding string `json:"forwarding"`
}

// readRestoreFile reads the forwarding values the running cloud recorded
// before changing them.
func readRestoreFile() ([]forwardingEntry, error) {
	path := filepath.Join(os.Getenv("ProgramData"), "hlab-dev", "hostnet-restore.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s while the cloud runs: %w", path, err)
	}
	var st struct {
		Forwarding []forwardingEntry `json:"forwarding"`
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return st.Forwarding, nil
}

// publicRoutes lists the next hops of routes of the public range via the
// hlab adapter.
func publicRoutes() ([]string, error) {
	var hops []string
	err := powershellJSON(context.Background(), `ConvertTo-Json -Compress -InputObject @(Get-NetRoute -AddressFamily IPv4 -ErrorAction SilentlyContinue |`+
		` Where-Object { $_.InterfaceAlias -eq '`+hostAdapter+`' -and $_.DestinationPrefix -eq '`+publicRange+`' } |`+
		` ForEach-Object { [string]$_.NextHop })`, &hops)
	return hops, err
}

func observeStopped(recorded []forwardingEntry) []string {
	var msgs []string
	fail := func(format string, a ...any) { msgs = append(msgs, fmt.Sprintf(format, a...)) }

	if hops, err := publicRoutes(); err != nil {
		fail("read routes: %v", err)
	} else if len(hops) != 0 {
		fail("routes of %s via %s exist: next hops %v", publicRange, hostAdapter, hops)
	}
	if rules, err := taggedNRPTRules(); err != nil {
		fail("read NRPT rules: %v", err)
	} else if len(rules) != 0 {
		fail("%d NRPT rules tagged %s exist: %+v", len(rules), nrptTag, rules)
	}

	if !slices.ContainsFunc(recorded, func(r forwardingEntry) bool { return r.Alias == hostAdapter }) {
		fail("hostnet-restore.json of the running cloud does not record %s: %+v", hostAdapter, recorded)
	}
	var now []forwardingEntry
	if err := powershellJSON(context.Background(), `ConvertTo-Json -Compress -InputObject @(Get-NetIPInterface -AddressFamily IPv4 -ErrorAction SilentlyContinue |`+
		` ForEach-Object { [pscustomobject]@{ alias = [string]$_.InterfaceAlias; forwarding = [string]$_.Forwarding } })`, &now); err != nil {
		fail("read forwarding: %v", err)
		return msgs
	}
	for _, r := range recorded {
		i := slices.IndexFunc(now, func(n forwardingEntry) bool { return n.Alias == r.Alias })
		if i < 0 {
			continue // the adapter is gone (WSL stopped), nothing to restore
		}
		if now[i].Forwarding != r.Forwarding {
			fail("forwarding on %s is %s, hostnet-restore.json recorded %s", r.Alias, now[i].Forwarding, r.Forwarding)
		}
	}
	return msgs
}

func observeStarted(zone string) []string {
	var msgs []string
	fail := func(format string, a ...any) { msgs = append(msgs, fmt.Sprintf(format, a...)) }

	var hops []string
	if err := waitFor(2*time.Minute, 3*time.Second, func() (bool, error) {
		var err error
		hops, err = publicRoutes()
		return err == nil && slices.Contains(hops, applianceDNS), nil
	}); err != nil {
		fail("no route of %s via %s to %s (next hops %v): %v", publicRange, hostAdapter, applianceDNS, hops, err)
	}

	want := append(slices.Clone(baseNamespaces), "."+zone)
	var rules []nrptRule
	if err := waitFor(2*time.Minute, 3*time.Second, func() (bool, error) {
		var err error
		rules, err = taggedNRPTRules()
		if err != nil {
			return false, nil
		}
		for _, ns := range want {
			if len(rulesFor(rules, ns)) != 1 {
				return false, nil
			}
		}
		return true, nil
	}); err != nil {
		fail("NRPT rules tagged %s do not hold exactly one rule each for %v: %+v: %v", nrptTag, want, rules, err)
	}
	return msgs
}

// askpassScript is the askpass script of a password login: it prints the
// password from the environment of the ssh process.
func askpassScript() (name, content string, mode os.FileMode) {
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	return "askpass.cmd", "@echo off\r\n\"" + ps + "\" -NoProfile -NonInteractive -Command \"[Console]::Out.WriteLine($env:HLAB_E2E_PASSWORD)\"\r\n", 0o600
}

func newWSL(e *env) (*wslEnv, error) {
	distro, err := selectDistro()
	if err != nil {
		return nil, err
	}
	w := &wslEnv{distro: distro}

	r, err := w.run(context.Background(), 2*time.Minute, nil, `. /etc/os-release; printf '%s %s' "$ID" "$VERSION_ID"`)
	if err != nil {
		return nil, fmt.Errorf("os-release of distro %s: %v\n%s", distro, err, r)
	}
	if id, ver, _ := strings.Cut(strings.TrimSpace(r.Stdout), " "); id != "ubuntu" || !atLeast(ver, 24, 4) {
		return nil, fmt.Errorf("distro %s is %q, want Ubuntu 24.04 or newer (set %s)", distro, r.Stdout, distroEnv)
	}

	key, err := os.ReadFile(e.key)
	if err != nil {
		return nil, err
	}
	// The directory lives in the home directory, not in /tmp: /tmp is a
	// tmpfs under systemd and WSL2 stops an idle distro, which empties it
	// between two steps of the run. Copies older than a day are left over
	// from runs that ended without teardown.
	script := "set -e\numask 077\nmkdir -p \"$HOME/.cache\"\n" +
		"find \"$HOME/.cache\" -maxdepth 1 -name 'hlab-e2e.*' -mmin +1440 -exec rm -rf -- {} +\n" +
		"d=$(mktemp -d \"$HOME/.cache/hlab-e2e.XXXXXXXX\")\ncat > \"$d/id_ed25519\" <<'HLAB_KEY_EOF'\n" +
		strings.TrimSpace(strings.ReplaceAll(string(key), "\r", "")) +
		"\nHLAB_KEY_EOF\nchmod 600 \"$d/id_ed25519\"\nprintf '%s' \"$d\"\n"
	r, err = w.run(context.Background(), 2*time.Minute, nil, script)
	if err != nil || !strings.HasPrefix(strings.TrimSpace(r.Stdout), "/") {
		return nil, fmt.Errorf("copying the test key into distro %s: %v (exit %d)\nstderr: %s", distro, err, r.ExitCode, r.Stderr)
	}
	w.dir = strings.TrimSpace(r.Stdout)
	w.key = w.dir + "/id_ed25519"
	return w, nil
}

// selectDistro returns HLAB_E2E_WSL_DISTRO or the one registered distro
// whose name starts with Ubuntu; never the default distro implicitly.
func selectDistro() (string, error) {
	if d := strings.TrimSpace(os.Getenv(distroEnv)); d != "" {
		return d, nil
	}
	environ := append(os.Environ(), "WSL_UTF8=1")
	r, err := command(context.Background(), time.Minute, environ, "", "wsl.exe", "--list", "--quiet")
	if err != nil {
		return "", fmt.Errorf("wsl.exe --list --quiet: %v\n%s", err, r)
	}
	// Without WSL_UTF8 support the list comes as UTF-16; dropping the zero
	// bytes leaves the ASCII names.
	out := strings.NewReplacer("\x00", "", "\uFEFF", "", "\r", "").Replace(r.Stdout)
	var found []string
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); strings.HasPrefix(name, "Ubuntu") {
			found = append(found, name)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("found %d WSL2 distros starting with Ubuntu (%v); set %s to the one to use", len(found), found, distroEnv)
	}
	return found[0], nil
}

// run feeds script to a login bash in the selected distro through stdin, so
// nothing needs quoting for wsl.exe and the user's PATH (uv tools) applies.
func (w *wslEnv) run(ctx context.Context, timeout time.Duration, environ []string, script string) (result, error) {
	return command(ctx, timeout, environ, script, "wsl.exe", "-d", w.distro, "-e", "bash", "-l", "-s")
}

// atLeast compares a VERSION_ID like 24.04 with major.minor.
func atLeast(ver string, major, minor int) bool {
	maj, mnr, _ := strings.Cut(ver, ".")
	a, err1 := strconv.Atoi(maj)
	b, err2 := strconv.Atoi(mnr)
	if err1 != nil || err2 != nil {
		return false
	}
	return a > major || a == major && b >= minor
}

// storageDataDisk is the data disk of the storage VM.
func storageDataDisk() string {
	return filepath.Join(dataFolder(), "storage", "data.vhdx")
}

// diskUsage is the size of a dynamic disk: the file length.
func diskUsage(t *testing.T, path string) int64 {
	t.Helper()
	return fileSize(t, path)
}
