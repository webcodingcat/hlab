//go:build testmachine && linux

package testmachine

// The Linux development VMs of the test machine: `task tm:linux:create`
// builds one per checked system (TM-01), `task tm:linux:e2e` runs the
// end-to-end tests in all of them with one combined report (TM-02, DEB-10)
// and the package tests run once on the test machine itself (DEB-10). The
// VMs live in their own folders $HOME/vm/linux-test/<system>; TM-01
// rebuilds them, the other rows build a missing one first.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Deadlines of the Linux rows; the shared ones are in windows_test.go.
const (
	linuxCreateTimeout  = 150 * time.Minute // one system, about 110 minutes
	tm02Timeout         = 180 * time.Minute
	deb10FullTimeout    = 840 * time.Minute
	packageTestsTimeout = 140 * time.Minute // archpkg 35m plus debpkg 90m
	sessionTimeout      = 10 * time.Minute
)

// linuxParallel development VMs run at a time.
const linuxParallel = 2

// linuxSystem is one checked system with the fixed values of the plan's
// systems table: SSH port, the desktop XDG_CURRENT_DESKTOP names and the
// session type of its autologin session.
type linuxSystem struct {
	name    string
	port    string
	desktop string
	session string
}

var linuxSystems = []linuxSystem{
	{name: "cachyos", port: "2241", desktop: "KDE", session: "wayland"},
	{name: "kubuntu-26.04", port: "2242", desktop: "KDE", session: "wayland"},
	{name: "ubuntu-26.04", port: "2243", desktop: "GNOME", session: "wayland"},
	{name: "debian-13", port: "2244", desktop: "XFCE", session: "x11"},
	{name: "mint-27", port: "2245", desktop: "Cinnamon", session: "x11"},
}

// lui01Systems run KDE Plasma, where LUI-01 runs; elsewhere it skips.
var lui01Systems = map[string]bool{"cachyos": true, "kubuntu-26.04": true}

const guestHome = "/home/tester/hlab"

// linuxEnv is the shared setup of the Linux rows.
type linuxEnv struct {
	root    string // repository root
	vms     string // HLAB_TM_LINUX_VMS, $HOME/vm/linux-test
	reports string // HLAB_TM_REPORTS, below the VM folders
}

var (
	linuxShared     linuxEnv
	linuxSlots      = make(chan struct{}, linuxParallel)
	linuxCreateOnce sync.Once
	linuxCreateErr  error
)

func TestTestMachineLinux(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	vms := filepath.Join(home, "vm", "linux-test")
	linuxShared = linuxEnv{root: root, vms: vms, reports: filepath.Join(vms, "reports")}

	t.Run("TM-01", testLinuxTM01)
	t.Run("TM-02", logged(testLinuxTM02))
	t.Run("DEB-10", func(t *testing.T) {
		t.Run("full_run", logged(testDEB10FullRun))
		t.Run("package_tests", logged(testDEB10PackageTests))
	})
}

// testLinuxTM01: the refusal of an unknown system first, then one subtest
// per system, two at a time.
func testLinuxTM01(t *testing.T) {
	t.Run("unknown_system", logged(testLinuxUnknownSystem))
	for _, s := range linuxSystems {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			linuxShared.slot(t)
			logged(func(t *testing.T) { testLinuxTM01System(t, s) })(t)
		})
	}
}

// testLinuxTM01System: `task -x tm:linux:create -- <system>` alone builds
// a VM that starts, answers SSH as tester, runs the desktop's session with
// autologin, has the checkout at HEAD with bin/hlabd built and the dev
// service on it, tester in hlab-dev, and names every stage in stages.log.
func testLinuxTM01System(t *testing.T, s linuxSystem) {
	e := linuxShared
	if err := e.removeVM(s); err != nil {
		t.Fatal(err)
	}
	r, err := e.create(s)
	if err != nil {
		t.Fatalf("task tm:linux:create -- %s: %v\n%s", s.name, err, r)
	}
	if r.code != 0 {
		t.Fatalf("task tm:linux:create -- %s exit %d, want 0\n%s", s.name, r.code, r)
	}
	last := lastLine(r.stdout)
	if folder, ok := strings.CutPrefix(last, "ready: "); !ok || filepath.Clean(strings.TrimSpace(folder)) != e.vmDir(s) {
		t.Errorf("last line of stdout %q, want \"ready: %s\"", last, e.vmDir(s))
	}

	e.startVM(t, s)

	var types, desktops string
	if err := waitFor(sessionTimeout, 10*time.Second, func() bool {
		types, _ = e.guest(s, sshCmdTimeout,
			`loginctl list-sessions --no-legend | awk '$3=="tester"{print $1}' | while read -r id; do loginctl show-session "$id" -p Type --value; done`)
		desktops, _ = e.guest(s, sshCmdTimeout,
			`for p in $(pgrep -u tester); do tr '\0' '\n' < /proc/$p/environ 2>/dev/null | sed -n 's/^XDG_CURRENT_DESKTOP=//p'; done | sort -u`)
		return hasLine(types, s.session) && strings.Contains(strings.ToLower(desktops), strings.ToLower(s.desktop))
	}); err != nil {
		t.Errorf("autologin session of tester: types %q, XDG_CURRENT_DESKTOP %q; want a %s session of %s: %v",
			strings.TrimSpace(types), strings.TrimSpace(desktops), s.session, s.desktop, err)
	}

	head := env{root: e.root}.head(t)
	if out, err := e.guest(s, sshCmdTimeout, "git -C "+guestHome+" rev-parse HEAD"); err != nil || strings.TrimSpace(out) != head {
		t.Errorf("checkout in the guest at %q (%v), want HEAD %s", strings.TrimSpace(out), err, head)
	}
	program := guestHome + "/bin/hlabd"
	if _, err := e.guest(s, sshCmdTimeout, "test -x "+program); err != nil {
		t.Errorf("%s in the guest: %v, want it built", program, err)
	}
	if out, err := e.guest(s, sshCmdTimeout, "systemctl show -p ExecStart --value hlabd-dev.service"); err != nil || !strings.Contains(out, program) {
		t.Errorf("hlabd-dev.service ExecStart %q (%v), want it to run %s", strings.TrimSpace(out), err, program)
	}
	if out, err := e.guest(s, sshCmdTimeout, "id -nG tester"); err != nil || !containsWord(out, "hlab-dev") {
		t.Errorf("groups of tester %q (%v), want hlab-dev among them", strings.TrimSpace(out), err)
	}

	stages, err := os.ReadFile(filepath.Join(e.vmDir(s), "stages.log"))
	if err != nil {
		t.Fatalf("stages.log: %v", err)
	}
	lower := strings.ToLower(string(stages))
	for _, stage := range []string{"media", "install", "setup", "build", "seed", "cloud"} {
		if !strings.Contains(lower, stage) {
			t.Errorf("stages.log does not name the stage %q:\n%s", stage, stages)
		}
	}
}

// testLinuxUnknownSystem: an unknown system is refused with exit 2, the
// message names the five systems and no VM folder is written.
func testLinuxUnknownSystem(t *testing.T) {
	e := linuxShared
	vms := filepath.Join(t.TempDir(), "vms")
	extra := e.extra()
	extra["HLAB_TM_LINUX_VMS"] = vms
	r, err := command(context.Background(), refuseTimeout, e.root, extra, "task", "-x", "tm:linux:create", "--", "no-such-system")
	if err != nil && r.code < 0 {
		t.Fatalf("create of an unknown system: %v\n%s", err, r)
	}
	if r.code != 2 {
		t.Errorf("exit %d, want 2\n%s", r.code, r)
	}
	for _, s := range linuxSystems {
		if !strings.Contains(r.stdout+r.stderr, s.name) {
			t.Errorf("message does not name the system %s:\n%s", s.name, r)
		}
	}
	entries, err := os.ReadDir(vms)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) > 0 {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("refused create wrote %v below %s", names, vms)
	}
}

// testLinuxTM02: a filtered run over all five systems ends with exit 0
// and one combined report with API-01 passed and CAT-03 skipped with a
// reason per system, the system reports and logs beside it, two systems
// at a time and every VM stopped afterwards.
func testLinuxTM02(t *testing.T) {
	e := linuxShared
	e.ensureVMs(t)
	head := env{root: e.root}.head(t)
	r, header, systems := e.runE2E(t, tm02Timeout, head, "-run", "^TestE2E$/^(API-01|CAT-03)$")
	if r.code != 0 {
		t.Errorf("task tm:linux:e2e exit %d, want 0\n%s", r.code, r)
	}
	if got := header.fields["commit"]; got != head {
		t.Errorf("report commit %q, want HEAD %s", got, head)
	}
	if got := header.fields["result"]; got != "passed" {
		t.Errorf("report result %q, want passed\n%s", got, header.text)
	}
	for _, s := range linuxSystems {
		if got := header.fields[s.name]; got != "passed" {
			t.Errorf("report names %s with %q, want passed", s.name, got)
		}
		rep, ok := systems[s.name]
		if !ok {
			t.Errorf("combined report has no report of %s", s.name)
			continue
		}
		if !containsName(rep.sections["passed"], "TestE2E/API-01") {
			t.Errorf("%s: API-01 is not among the passed:\n%s", s.name, rep.text)
		}
		skip, ok := findName(rep.sections["skipped"], "TestE2E/CAT-03")
		if !ok || skipReason(skip) == "" {
			t.Errorf("%s: CAT-03 is not among the skipped with a reason (%q):\n%s", s.name, skip, rep.text)
		}
		for _, ext := range []string{".txt", ".log"} {
			f := filepath.Join(e.reports, s.name+"-"+head+ext)
			if info, err := os.Stat(f); err != nil || info.Size() == 0 {
				t.Errorf("%s: %v", f, err)
			}
		}
	}
	if most, err := mostRunning(r.stdout); err != nil {
		t.Errorf("start and end lines: %v\n%s", err, r)
	} else if most != linuxParallel {
		t.Errorf("at most %d systems ran at the same time, want %d\n%s", most, linuxParallel, r)
	}
	e.checkStopped(t)
}

// testDEB10FullRun: the full run passes on all five systems: nothing
// failed, unfinished or broken, every skip with a reason, and LUI-01 ran
// where the desktop is KDE Plasma and skipped naming it elsewhere.
func testDEB10FullRun(t *testing.T) {
	e := linuxShared
	e.ensureVMs(t)
	head := env{root: e.root}.head(t)
	r, header, systems := e.runE2E(t, deb10FullTimeout, head)
	if r.code != 0 {
		t.Errorf("task tm:linux:e2e exit %d, want 0\n%s", r.code, lastLines(r.stdout+r.stderr, 60))
	}
	if got := header.fields["result"]; got != "passed" {
		t.Errorf("report result %q, want passed", got)
	}
	for _, s := range linuxSystems {
		if got := header.fields[s.name]; got != "passed" {
			t.Errorf("report names %s with %q, want passed", s.name, got)
		}
		rep, ok := systems[s.name]
		if !ok {
			t.Errorf("combined report has no report of %s", s.name)
			continue
		}
		for _, field := range []string{"failed", "unfinished"} {
			if got := rep.fields[field]; got != "0" {
				t.Errorf("%s: report %s: %q, want 0", s.name, field, got)
			}
		}
		for _, section := range []string{"failed", "unfinished", "broken packages"} {
			if items := rep.sections[section]; len(items) > 0 {
				t.Errorf("%s: report section %s lists %v, want none", s.name, section, items)
			}
		}
		for _, skip := range rep.sections["skipped"] {
			if skipReason(skip) == "" {
				t.Errorf("%s: skip without a reason: %q", s.name, skip)
			}
		}
		if lui01Systems[s.name] {
			if !containsName(rep.sections["passed"], "TestE2E/LUI-01") {
				t.Errorf("%s: LUI-01 is not among the passed", s.name)
			}
		} else {
			skip, ok := findName(rep.sections["skipped"], "TestE2E/LUI-01")
			if !ok || !strings.Contains(skipReason(skip), "KDE Plasma") {
				t.Errorf("%s: LUI-01 is not among the skipped with a reason naming KDE Plasma (%q)", s.name, skip)
			}
		}
	}
	if t.Failed() {
		t.Logf("report:\n%s", header.text)
	}
}

// testDEB10PackageTests: the package tests run once directly on the test
// machine.
func testDEB10PackageTests(t *testing.T) {
	e := linuxShared
	r, err := command(context.Background(), packageTestsTimeout, e.root, e.extra(), "task", "-x", "e2e:package")
	if err != nil && r.code < 0 {
		t.Fatalf("task e2e:package: %v\n%s", err, r)
	}
	if r.code != 0 {
		t.Errorf("task e2e:package exit %d, want 0\n%s", r.code, lastLines(r.stdout+r.stderr, 60))
	}
}

// extra is the environment of the Linux commands: the test's VM folders
// and reports, all five systems.
func (e linuxEnv) extra() map[string]string {
	return map[string]string{
		"HLAB_TM_LINUX_VMS":     e.vms,
		"HLAB_TM_REPORTS":       e.reports,
		"HLAB_TM_LINUX_SYSTEMS": unsetVar,
	}
}

func (e linuxEnv) vmDir(s linuxSystem) string { return filepath.Join(e.vms, s.name) }

// slot takes one of the linuxParallel VM slots until the test ends.
func (e linuxEnv) slot(t *testing.T) {
	t.Helper()
	linuxSlots <- struct{}{}
	t.Cleanup(func() { <-linuxSlots })
}

// create runs `task tm:linux:create -- <system>` with no input.
func (e linuxEnv) create(s linuxSystem) (result, error) {
	return command(context.Background(), linuxCreateTimeout, e.root, e.extra(), "task", "-x", "tm:linux:create", "--", s.name)
}

// ensureVMs builds every system's VM that has no disk, two at a time, so
// TM-02 and DEB-10 run also alone.
func (e linuxEnv) ensureVMs(t *testing.T) {
	t.Helper()
	linuxCreateOnce.Do(func() {
		var (
			wg   sync.WaitGroup
			mu   sync.Mutex
			errs []error
		)
		for _, s := range linuxSystems {
			if _, err := os.Stat(filepath.Join(e.vmDir(s), "disk.qcow2")); err == nil {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				linuxSlots <- struct{}{}
				defer func() { <-linuxSlots }()
				err := e.removeVM(s)
				if err == nil {
					var r result
					r, err = e.create(s)
					switch {
					case err != nil:
						err = fmt.Errorf("task tm:linux:create -- %s: %w\n%s", s.name, err, r)
					case r.code != 0:
						err = fmt.Errorf("task tm:linux:create -- %s exit %d\n%s", s.name, r.code, r)
					}
				}
				if err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		linuxCreateErr = errors.Join(errs...)
	})
	if linuxCreateErr != nil {
		t.Fatal(linuxCreateErr)
	}
}

// runE2E runs `task tm:linux:e2e -- <flags>` for head and returns the
// combined report it names on its last line, split into its header and
// the report of each system.
func (e linuxEnv) runE2E(t *testing.T, timeout time.Duration, head string, flags ...string) (result, report, map[string]report) {
	t.Helper()
	want := filepath.Join(e.reports, "linux-"+head+".txt")
	old := []string{want}
	for _, s := range linuxSystems {
		old = append(old, filepath.Join(e.reports, s.name+"-"+head+".txt"), filepath.Join(e.reports, s.name+"-"+head+".log"))
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	args := []string{"-x", "tm:linux:e2e"}
	if len(flags) > 0 {
		args = append(append(args, "--"), flags...)
	}
	r, err := command(context.Background(), timeout, e.root, e.extra(), "task", args...)
	if err != nil && r.code < 0 {
		t.Fatalf("task tm:linux:e2e: %v\n%s", err, lastLines(r.stdout+r.stderr, 60))
	}
	last := lastLine(r.stdout)
	path, ok := strings.CutPrefix(last, "report: ")
	if !ok {
		t.Fatalf("last line of stdout %q, want \"report: <path>\"\n%s", last, lastLines(r.stdout+r.stderr, 60))
	}
	if path != want {
		t.Errorf("report path %s, want %s", path, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	header, systems := splitCombined(string(data))
	return r, header, systems
}

// splitCombined splits a combined report: its own header ("commit:",
// "result:", "<system>: <result>") and then each system's whole report,
// each starting with the title line, keyed by its "system:" field.
func splitCombined(text string) (report, map[string]report) {
	const title = "hlab end-to-end report"
	var chunks []string
	var cur strings.Builder
	started := false
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == title {
			if started {
				chunks = append(chunks, cur.String())
			}
			cur.Reset()
			started = true
		}
		cur.WriteString(line + "\n")
	}
	chunks = append(chunks, cur.String())
	header := parseReport(chunks[0])
	header.text = text
	systems := map[string]report{}
	for _, chunk := range chunks[1:] {
		rep := parseReport(chunk)
		systems[rep.fields["system"]] = rep
	}
	return header, systems
}

// mostRunning reads the lines "<time> start <system>" and "<time> end
// <system> <result>" and returns the most systems running at once; every
// system must start and end once.
func mostRunning(stdout string) (int, error) {
	known := map[string]bool{}
	for _, s := range linuxSystems {
		known[s.name] = true
	}
	running, started, ended := map[string]bool{}, map[string]bool{}, map[string]bool{}
	most := 0
	for _, line := range strings.Split(stdout, "\n") {
		f := strings.Fields(line)
		for i := 0; i+1 < len(f); i++ {
			if !known[f[i+1]] || (f[i] != "start" && f[i] != "end") {
				continue
			}
			if f[i] == "start" {
				started[f[i+1]] = true
				running[f[i+1]] = true
				most = max(most, len(running))
			} else {
				ended[f[i+1]] = true
				delete(running, f[i+1])
			}
			break
		}
	}
	for _, s := range linuxSystems {
		if !started[s.name] || !ended[s.name] {
			return most, fmt.Errorf("%s: start line %v, end line %v, want both", s.name, started[s.name], ended[s.name])
		}
	}
	return most, nil
}

// checkStopped fails when a QEMU of one of the five VMs still runs.
func (e linuxEnv) checkStopped(t *testing.T) {
	t.Helper()
	for _, s := range linuxSystems {
		if pid, alive := (env{vmDir: e.vmDir(s)}).qemuAlive(); alive {
			t.Errorf("QEMU of %s (pid %d) still runs after the run", s.name, pid)
		}
	}
}

// removeVM stops a QEMU of the system's VM folder and removes the folder.
func (e linuxEnv) removeVM(s linuxSystem) error {
	vm := env{vmDir: e.vmDir(s)}
	if _, alive := vm.qemuAlive(); alive {
		r, err := command(context.Background(), vmStopTimeout, e.root, e.extra(), e.vmScript(), s.name, "stop")
		if err != nil || r.code != 0 {
			return fmt.Errorf("vm.sh %s stop: %v\n%s", s.name, err, r)
		}
	}
	if pid, alive := vm.qemuAlive(); alive {
		return fmt.Errorf("QEMU of %s (pid %d) still runs", vm.vmDir, pid)
	}
	return os.RemoveAll(vm.vmDir)
}

// startVM starts the system's VM, waits for SSH as tester and stops it at
// the end of the test.
func (e linuxEnv) startVM(t *testing.T, s linuxSystem) {
	t.Helper()
	r, err := command(context.Background(), vmStartTimeout, e.root, e.extra(), e.vmScript(), s.name, "start")
	if err != nil || r.code != 0 {
		t.Fatalf("vm.sh %s start: %v\n%s", s.name, err, r)
	}
	t.Cleanup(func() {
		r, err := command(context.Background(), vmStopTimeout, e.root, e.extra(), e.vmScript(), s.name, "stop")
		if err != nil || r.code != 0 {
			t.Errorf("vm.sh %s stop: %v\n%s", s.name, err, r)
		}
	})
	var last error
	if err := waitFor(sshUpTimeout, 10*time.Second, func() bool {
		var out string
		out, last = e.guest(s, 30*time.Second, "echo ok")
		return last == nil && strings.TrimSpace(out) == "ok"
	}); err != nil {
		t.Fatalf("guest SSH as tester: %v (last: %v)", err, last)
	}
}

func (e linuxEnv) vmScript() string {
	return filepath.Join(e.root, "scripts", "testmachine", "linux", "vm.sh")
}

// guest runs a shell command line in the guest as tester over SSH and
// returns stdout; a non-zero exit is an error carrying stderr.
func (e linuxEnv) guest(s linuxSystem, timeout time.Duration, cmd string) (string, error) {
	r, err := command(context.Background(), timeout, "", nil, "ssh",
		"-i", filepath.Join(e.vmDir(s), "id_ed25519"), "-p", s.port,
		"-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null", "-o", "ConnectTimeout=10", "-o", "LogLevel=ERROR",
		"tester@127.0.0.1", cmd)
	if err == nil && r.code != 0 {
		err = fmt.Errorf("exit %d: %s", r.code, strings.TrimSpace(r.stderr))
	}
	return r.stdout, err
}

// hasLine reports whether one line of s is want.
func hasLine(s, want string) bool {
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// containsWord reports whether one of the blank separated words of s is
// want.
func containsWord(s, want string) bool {
	for _, w := range strings.Fields(s) {
		if w == want {
			return true
		}
	}
	return false
}
