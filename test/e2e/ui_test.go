//go:build e2e

package e2e

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/webcodingcat/hlab/test/traylaunch"
)

// The UI rows share one tray process of the e2e build (tag e2e) and its
// window. Each row runs the Playwright test of its ID in ui/frontend, which
// connects to the window over CDP (ui/frontend/tests/e2e/fixtures.ts).

var tray struct {
	once sync.Once
	mu   sync.Mutex
	proc *traylaunch.Tray
	err  error
}

// sharedTray builds and starts the e2e tray once, for all UI rows.
func sharedTray(t *testing.T) *traylaunch.Tray {
	t.Helper()
	tray.once.Do(func() {
		p, err := startTray()
		tray.mu.Lock()
		tray.proc, tray.err = p, err
		tray.mu.Unlock()
	})
	if tray.err != nil {
		t.Fatalf("e2e tray: %v", tray.err)
	}
	select {
	case <-tray.proc.Done():
		t.Fatalf("the e2e tray has ended (%v); its log: %s", tray.proc.Err(), tray.proc.Log)
	default:
	}
	return tray.proc
}

// releaseTray ends the e2e tray if a UI row started it.
func releaseTray(t *testing.T) {
	t.Helper()
	tray.mu.Lock()
	p := tray.proc
	tray.proc = nil
	tray.mu.Unlock()
	if p != nil {
		p.Stop()
	}
}

// runSpec runs the Playwright tests named id against the shared tray and
// logs each spec's result (list reporter). A skipped spec fails the row. The
// values in secrets are given to the test through env and never logged.
func runSpec(t *testing.T, id string, timeout time.Duration, env []string, secrets ...string) {
	t.Helper()
	p := sharedTray(t)
	frontend := filepath.Join(harness.root, "ui", "frontend")
	environ := append(os.Environ(), specEnv(p)...)
	environ = append(environ, "HLAB_E2E_HLAB="+harness.hlab)
	environ = append(environ, env...)

	start := time.Now()
	t.Logf("%s: start %s (deadline %s)", id, start.Format(time.TimeOnly), timeout)
	r, err := command(context.Background(), timeout, environ, "", "node",
		filepath.Join(frontend, "node_modules", "@playwright", "test", "cli.js"), "test",
		"--config", filepath.Join(frontend, "playwright.config.ts"),
		"--project", "e2e", "--grep", `\b`+regexp.QuoteMeta(id)+`\b`, "--reporter", "list")
	t.Logf("%s: end after %s", id, time.Since(start).Round(time.Second))
	for _, s := range secrets {
		if s != "" {
			r = redact(r, s)
		}
	}
	if err != nil || r.ExitCode != 0 {
		t.Fatalf("playwright test --grep %s: %v\n%s", id, err, r)
	}
	t.Logf("%s: playwright output:\n%s", id, r.Stdout)
	if skipped.MatchString(r.Stdout) {
		t.Fatalf("playwright test --grep %s skipped specs", id)
	}
}

// skipped matches the skipped count in Playwright's summary.
var skipped = regexp.MustCompile(`(?m)^\s*\d+ skipped`)

// testUI01: through the tray menu handlers the cloud stops and starts
// again; the tray state and the top bar pill follow, and hlab cloud status
// agrees.
func testUI01(t *testing.T) {
	// A failed run must not leave the cloud stopped for the rows after it.
	t.Cleanup(func() {
		if s, err := cloudState(); err == nil && s == "running" {
			return
		}
		if r, err := runHlab(context.Background(), 10*time.Minute, "cloud", "start"); err != nil {
			t.Errorf("hlab cloud start after UI-01: %v\n%s", err, r)
			return
		}
		if err := waitCloudState("running", 15*time.Minute); err != nil {
			t.Errorf("after UI-01: %v", err)
		}
	})
	runSpec(t, "UI-01", 40*time.Minute, nil)
}

// testUI03: the settings view changes every key of settings.toml; the
// original file is restored afterwards.
func testUI03(t *testing.T) {
	path := settingsPath()
	orig, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read %s: %v", path, err)
	}
	t.Cleanup(func() {
		var err error
		if existed {
			err = replaceFile(path, orig)
		} else {
			err = os.Remove(path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("restore %s: %v", path, err)
		}
	})
	runSpec(t, "UI-03", 10*time.Minute, []string{"HLAB_E2E_SETTINGS=" + path})
}

// testUI04: the server types view lists the catalog, adds and removes an
// own type that the project's API serves, and starts the catalog update
// with the token of a usable hcloud context or, without one, an invalid
// token.
func testUI04(t *testing.T) {
	e := sharedEnv(t)
	env := []string{"HLAB_E2E_API_TOKEN=" + e.token}
	acc, why := usableHetzner(context.Background())
	if why != "" {
		t.Logf("no usable hcloud context (%s); UI-04 checks Hetzner's refusal of an invalid token", why)
	} else {
		env = append(env, tokenVar+"="+acc.token)
	}
	runSpec(t, "UI-04", 20*time.Minute, env, e.token, acc.token)
}

// testUI05: the projects view creates a project and a token, revokes the
// token and deletes the project.
func testUI05(t *testing.T) {
	runSpec(t, "UI-05", 10*time.Minute, nil)
}

// testUI11: the project list as cards: grid and list, sorting, the
// resource counts and their menu, and "+ New project" with the derived name.
// The limit is about twice the first full run (17s).
func testUI11(t *testing.T) {
	runSpec(t, "UI-11", 40*time.Second, nil)
}

// testUI02: the project console's sections, one spec each. SSH Keys and
// Servers run in a project of their own: an SSH key is created, labelled and
// deleted; a server is created through the form, renamed, powered off and
// deleted, with the type, location and image of the other server rows.
// Volumes, Load Balancers, Networks, Firewalls, Floating IPs, Primary IPs,
// DNS, Certificates and Placement Groups share one project: each creates a
// resource through its form, labels and deletes it. The limit is about twice the last full run (2m7s).
func testUI02(t *testing.T) {
	runSpec(t, "UI-02", 4*time.Minute+30*time.Second, []string{
		"HLAB_E2E_SERVER_TYPE=" + serverType,
		"HLAB_E2E_SERVER_LOCATION=" + serverLocation,
		"HLAB_E2E_SERVER_IMAGE=" + serverImage,
	})
}

// testUI10: the Administration ISOs view lists the catalog and adds an own
// ISO by URL and one by a local .iso file (a small file of this run), edits
// and removes them; a project of its own checks /isos. The spec removes
// every own ISO it added. The limit is about twice the last full run (4s),
// rounded up for the start of node and Playwright.
func testUI10(t *testing.T) {
	file := filepath.Join(harness.tmp, "ui10-own.iso")
	if err := os.WriteFile(file, []byte("hlab e2e UI-10: not a real ISO image\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", file, err)
	}
	t.Cleanup(func() { _ = os.Remove(file) })
	runSpec(t, "UI-10", 45*time.Second, []string{"HLAB_E2E_ISO_FILE=" + file})
}

// testUI14: the Storage Box Types view lists the catalog, adds an own type
// of 64 MiB in all locations but one, which the run's project serves, edits
// and removes it. The own types file is restored afterwards if the spec
// left it changed.
func testUI14(t *testing.T) {
	e := sharedEnv(t)
	file := ownStorageBoxTypes()
	orig, err := os.ReadFile(file)
	existed := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read %s: %v", file, err)
	}
	t.Cleanup(func() {
		now, err := os.ReadFile(file)
		if (err == nil) == existed && string(now) == string(orig) {
			return
		}
		if existed {
			err = os.WriteFile(file, orig, 0o644)
		} else {
			err = os.Remove(file)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("restore %s: %v", file, err)
			return
		}
		if err := reloadSettings(); err != nil {
			t.Errorf("reload after restoring %s: %v", file, err)
		}
	})
	runSpec(t, "UI-14", 5*time.Minute, []string{"HLAB_E2E_API_TOKEN=" + e.token}, e.token)
}

// testUI12: the Storage Boxes section in a project of its own creates a box
// with the run's SSH key through the form, shows it, changes its settings,
// labels, renames and deletes it. It takes the shared box first, so the
// storage VM stays up between the storage box rows.
func testUI12(t *testing.T) {
	e, _ := sharedBox(t)
	runSpec(t, "UI-12", 20*time.Minute, []string{
		"HLAB_E2E_SERVER_LOCATION=" + serverLocation,
		"HLAB_E2E_SSH_KEY=" + e.key,
		"HLAB_E2E_SSH_PUBKEY_FILE=" + e.pubKey,
	})
}

// testUI13: the Subaccounts and Snapshots tabs of a box made through the
// API in a project of its own; like UI-12 it takes the shared box first.
func testUI13(t *testing.T) {
	sharedBox(t)
	runSpec(t, "UI-13", 20*time.Minute, []string{"HLAB_E2E_SERVER_LOCATION=" + serverLocation})
}

// testUI06: the logs view shows the service log and follows it.
func testUI06(t *testing.T) {
	runSpec(t, "UI-06", 10*time.Minute, nil)
}

// testUI15: with "Trust CA" off, "Console" in the actions menu of the
// shared server opens the window "Console: <name>", whose screen shows a
// picture that typed keys change. If "Trust CA" is on, it is switched off
// for the row and on again afterwards.
func testUI15(t *testing.T) {
	e, srv := sharedServer(t)
	trustCAOff(t)
	runSpec(t, "UI-15", 5*time.Minute, []string{
		"HLAB_E2E_PROJECT=" + e.project,
		"HLAB_E2E_API_TOKEN=" + e.token,
		"HLAB_E2E_SERVER_ID=" + strconv.FormatInt(srv.ID, 10),
		"HLAB_E2E_SERVER_NAME=" + srv.Name,
	}, e.token)
}

// testUI19: in the console window of the shared server "Paste text" types
// the clipboard, a random 20-character password and every printable
// US-ASCII character followed by a newline, and the guest reads exactly
// that text from tty1; the window says that the server expects a US
// keyboard. If "Trust CA" is on, it is switched off for the row and on
// again afterwards.
func testUI19(t *testing.T) {
	e, srv := sharedServer(t)
	trustCAOff(t)
	text := pasteText(t)
	tty := startTTYReader(t, e, srv)
	runSpec(t, "UI-19", 5*time.Minute, []string{
		"HLAB_E2E_PROJECT=" + e.project,
		"HLAB_E2E_API_TOKEN=" + e.token,
		"HLAB_E2E_SERVER_ID=" + strconv.FormatInt(srv.ID, 10),
		"HLAB_E2E_SERVER_NAME=" + srv.Name,
		"HLAB_E2E_PASTE_TEXT=" + text,
	}, e.token)
	got := tty.waitLine(t, 2*time.Minute)
	if got != text {
		t.Errorf("the guest read from tty1\n%q\nwant the pasted text\n%q", got, text)
	}
}

// pasteText is a random 20-character password, every printable US-ASCII
// character and a newline.
func pasteText(t *testing.T) string {
	t.Helper()
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random password: %v", err)
	}
	var sb strings.Builder
	for _, c := range b {
		sb.WriteByte(alphabet[int(c)%len(alphabet)])
	}
	for c := byte(0x20); c <= 0x7e; c++ {
		sb.WriteByte(c)
	}
	sb.WriteByte('\n')
	return sb.String()
}

// ttyReader is a unit on the server that reads tty1 into a file in place
// of its login prompt.
type ttyReader struct {
	e    *env
	s    *server
	file string
}

// ttyReaderUnit takes tty1 from its getty and copies what is typed there
// into the file.
const ttyReaderUnit = `[Unit]
Description=hlab e2e reader of tty1
Conflicts=getty@tty1.service
After=getty@tty1.service

[Service]
ExecStart=/bin/sh -c 'exec cat > /root/hlab-e2e-ui19.txt'
StandardInput=tty-force
StandardOutput=null
TTYPath=/dev/tty1
TTYReset=yes
TTYVHangup=yes
`

// startTTYReader starts the reader of tty1 on the server and waits until it
// runs; when the test ends it stops and tty1 gets its login prompt back.
func startTTYReader(t *testing.T, e *env, s *server) *ttyReader {
	t.Helper()
	const unit = "hlab-e2e-ui19.service"
	r := &ttyReader{e: e, s: s, file: "/root/hlab-e2e-ui19.txt"}
	stop := "systemctl stop " + unit + "; rm -f /run/systemd/system/" + unit + " " + r.file +
		"; systemctl daemon-reload; systemctl start getty@tty1.service"
	if out, err := e.ssh(s, time.Minute, ttyReaderUnit, "systemctl stop "+unit+" 2>/dev/null; rm -f "+r.file+
		" && cat > /run/systemd/system/"+unit+" && systemctl daemon-reload && systemctl start "+unit); err != nil || out.ExitCode != 0 {
		t.Fatalf("start the reader of tty1 on %s: %v\n%s", s.Name, err, out)
	}
	t.Cleanup(func() {
		if out, err := e.ssh(s, time.Minute, "", stop); err != nil || out.ExitCode != 0 {
			t.Errorf("stop the reader of tty1 on %s: %v\n%s", s.Name, err, out)
		}
	})
	var state string
	err := waitFor(time.Minute, time.Second, func() (bool, error) {
		out, err := e.ssh(s, 30*time.Second, "", "systemctl is-active "+unit+"; true")
		if err != nil {
			return false, nil
		}
		state = strings.TrimSpace(out.Stdout)
		return state == "active", nil
	})
	if err != nil {
		t.Fatalf("reader of tty1 on %s (state %q): %v", s.Name, state, err)
	}
	return r
}

// waitLine waits until the reader has a whole line and returns what it
// read, newline included.
func (r *ttyReader) waitLine(t *testing.T, timeout time.Duration) string {
	t.Helper()
	var got string
	err := waitFor(timeout, time.Second, func() (bool, error) {
		out, err := r.e.ssh(r.s, 30*time.Second, "", "cat "+r.file+" 2>/dev/null; true")
		if err != nil {
			return false, nil
		}
		got = out.Stdout
		return strings.Contains(got, "\n"), nil
	})
	if err != nil {
		t.Fatalf("a line read from tty1 on %s (read so far %q): %v", r.s.Name, got, err)
	}
	return got
}

// trustCAOff switches "Trust CA" off for the row if it is on and on again
// when the row ends.
func trustCAOff(t *testing.T) {
	t.Helper()
	trusted, err := caTrusted()
	if err != nil {
		t.Fatal(err)
	}
	if !trusted {
		return
	}
	t.Cleanup(func() {
		if r, err := runHlab(context.Background(), 5*time.Minute, "ca", "trust", "on"); err != nil {
			t.Errorf("restore: hlab ca trust on: %v\n%s", err, r)
		}
	})
	if r, err := runHlab(context.Background(), 5*time.Minute, "ca", "trust", "off"); err != nil {
		t.Fatalf("hlab ca trust off: %v\n%s", err, r)
	}
}

// caTrusted reports whether [certificates] trust_ca of the dev settings is
// on; a missing file means off.
func caTrusted() (bool, error) {
	var s struct {
		Certificates struct {
			TrustCA bool `toml:"trust_ca"`
		} `toml:"certificates"`
	}
	if _, err := toml.DecodeFile(settingsPath(), &s); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("read trust_ca from %s: %w", settingsPath(), err)
	}
	return s.Certificates.TrustCA, nil
}

// hetznerAccount is what a usable hcloud context gives: its token and the
// names of the real server types.
type hetznerAccount struct {
	token string
	types map[string]bool
}

// usableHetzner checks for a usable hcloud context (SPEC "Accounts and
// secrets"): named by HLAB_HCLOUD_CONTEXT (default HLab), listed by
// `hcloud context list`, pointing at the real API, listing server types and
// holding a token. It returns why the context is not usable, or "". The
// token is taken through hcloud itself and never printed or written.
func usableHetzner(ctx context.Context) (hetznerAccount, string) {
	name := os.Getenv("HLAB_HCLOUD_CONTEXT")
	if name == "" {
		name = "HLab"
	}
	// hcloud never sees HCLOUD_TOKEN, HCLOUD_ENDPOINT or HCLOUD_CONTEXT; the
	// context is always selected by name.
	var real []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "HCLOUD_TOKEN", "HCLOUD_ENDPOINT", "HCLOUD_CONTEXT":
			continue
		}
		real = append(real, kv)
	}
	hcloud := func(timeout time.Duration, args ...string) (result, error) {
		return command(ctx, timeout, real, "", harness.hcloud, append([]string{"--context", name}, args...)...)
	}

	r, err := command(ctx, time.Minute, real, "", harness.hcloud, "context", "list", "-o", "noheader", "-o", "columns=name")
	if err != nil {
		return hetznerAccount{}, fmt.Sprintf("hcloud context list: %v; stderr: %s", err, r.Stderr)
	}
	listed := false
	for _, line := range strings.Split(r.Stdout, "\n") {
		if strings.TrimSpace(line) == name {
			listed = true
		}
	}
	if !listed {
		return hetznerAccount{}, fmt.Sprintf("%q is not listed by hcloud context list (set HLAB_HCLOUD_CONTEXT)", name)
	}
	r, err = hcloud(time.Minute, "config", "get", "endpoint")
	if err != nil || strings.TrimSpace(r.Stdout) != realEndpoint {
		return hetznerAccount{}, fmt.Sprintf("endpoint of %q is %q, want %s (%v)", name, strings.TrimSpace(r.Stdout), realEndpoint, err)
	}
	r, err = hcloud(2*time.Minute, "server-type", "list", "-o", "json")
	if err != nil {
		return hetznerAccount{}, fmt.Sprintf("%q: hcloud server-type list: %v; stderr: %s", name, err, r.Stderr)
	}
	types, err := typeNames(r.Stdout)
	if err != nil || len(types) == 0 {
		return hetznerAccount{}, fmt.Sprintf("%q: the real API listed no server types (%v)", name, err)
	}
	r, err = hcloud(time.Minute, "config", "get", "token", "--allow-sensitive")
	token := strings.TrimSpace(r.Stdout)
	if err != nil || token == "" {
		// Never show stdout here: it may hold the token.
		return hetznerAccount{}, fmt.Sprintf("%q: hcloud config get token gave no token (%v; stderr: %s)", name, err, r.Stderr)
	}
	return hetznerAccount{token: token, types: types}, ""
}

// testUI16: the project's Faults in the tray on the fault fixture's
// resources (server A with its mounted volume, servers B and C, the storage
// box): every kind is created through the form, one is ended through its
// row menu and the rest through "End all". It runs in the FAULT block before
// releaseFaultFixture; a failed run leaves no fault behind.
func testUI16(t *testing.T) {
	f, n := sharedFaultNet(t)
	e := f.e
	t.Cleanup(func() {
		if r, err := runHlab(context.Background(), 2*time.Minute, "fault", "delete", "--project", e.project, "--all"); err != nil || r.ExitCode != 0 {
			t.Errorf("hlab fault delete --all after UI-16: %v\n%s", err, r)
		}
	})
	id := func(v int64) string { return strconv.FormatInt(v, 10) }
	runSpec(t, "UI-16", 15*time.Minute, []string{
		"HLAB_E2E_PROJECT=" + e.project,
		"HLAB_E2E_API_TOKEN=" + e.token,
		"HLAB_E2E_SERVER_A_ID=" + id(n.a.ID),
		"HLAB_E2E_SERVER_A_NAME=" + n.a.Name,
		"HLAB_E2E_SERVER_B_ID=" + id(n.b.ID),
		"HLAB_E2E_SERVER_B_NAME=" + n.b.Name,
		"HLAB_E2E_SERVER_C_ID=" + id(n.c.ID),
		"HLAB_E2E_SERVER_C_NAME=" + n.c.Name,
		"HLAB_E2E_VOLUME_ID=" + id(f.volID),
		// The fixture names its volume like server A.
		"HLAB_E2E_VOLUME_NAME=" + harness.runID + "-fault",
		"HLAB_E2E_STORAGE_BOX_ID=" + id(n.box.ID),
		"HLAB_E2E_STORAGE_BOX_NAME=" + harness.runID + "-faultbox",
		"HLAB_E2E_SERVER_LOCATION=" + serverLocation,
		"HLAB_E2E_OTHER_LOCATION=" + faultOtherLocation,
	}, e.token)
}

// testUI17: Active faults and the top bar pill over two projects of their
// own with api_error and rate_limit faults made through `hlab fault create`;
// the projects are deleted afterwards, which ends what the spec left.
func testUI17(t *testing.T) {
	ctx := context.Background()
	var names []string
	for _, suffix := range []string{"ui17-a", "ui17-b"} {
		// The name is given as the display name; lower case, digits and "-"
		// derive to themselves, so the Project column, which shows the
		// display name, shows the name the spec looks for.
		name := harness.runID + "-" + suffix
		if r, err := runHlab(ctx, 2*time.Minute, "project", "create", name); err != nil || r.ExitCode != 0 {
			t.Fatalf("hlab project create %s: %v\n%s", name, err, r)
		}
		t.Cleanup(func() {
			if r, err := runHlab(context.Background(), 5*time.Minute, "project", "delete", name); err != nil || r.ExitCode != 0 {
				t.Errorf("hlab project delete %s: %v\n%s", name, err, r)
			}
		})
		names = append(names, name)
	}
	for _, args := range [][]string{
		{"api_error", "--project", names[0], "--code", "server_error", "--percent", "20"},
		{"rate_limit", "--project", names[0], "--per-hour", "3600"},
		{"api_error", "--project", names[1], "--code", "conflict", "--percent", "10", "--only", "read"},
	} {
		full := append([]string{"fault", "create"}, args...)
		if r, err := runHlab(ctx, 2*time.Minute, full...); err != nil || r.ExitCode != 0 {
			t.Fatalf("hlab %s: %v\n%s", strings.Join(full, " "), err, r)
		}
	}
	runSpec(t, "UI-17", 5*time.Minute, []string{
		"HLAB_E2E_PROJECT_A=" + names[0],
		"HLAB_E2E_PROJECT_B=" + names[1],
	})
}
