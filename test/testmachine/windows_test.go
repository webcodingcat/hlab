//go:build testmachine && linux

// Package testmachine tests the commands of the test machine: the Windows
// VM built from the ISO (TM-06) and the Windows end-to-end run inside it
// with its report (TM-07, TM-08). The rows run one after another, because
// the VM runs alone on the machine; they are run by `task tm:test`.
package testmachine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Deadlines of the steps; every external command has one of its own.
const (
	createTimeout  = 90 * time.Minute
	tm07Timeout    = 60 * time.Minute
	tm08Timeout    = 300 * time.Minute
	refuseTimeout  = time.Minute
	vmStartTimeout = 5 * time.Minute
	vmStopTimeout  = 10 * time.Minute
	sshUpTimeout   = 15 * time.Minute
	sshCmdTimeout  = 2 * time.Minute
	wslCmdTimeout  = 5 * time.Minute
	hostCmdTimeout = time.Minute
)

// The guest of the Windows VM (PLAN interfaces of the test machine).
const (
	guestCheckout = `C:\Users\hlab\hlab`
	guestDistro   = "Ubuntu-24.04"
)

// env is the shared setup of the rows: the repository and the VM folder
// the test owns.
type env struct {
	root    string // repository root
	vmDir   string // HLAB_TM_WINDOWS_VM, $HOME/vm/windows11-test
	reports string // HLAB_TM_REPORTS, below the VM folder
	iso     string // HLAB_WINDOWS_ISO, "" when unset
}

var (
	shared     env
	createOnce sync.Once
	createErr  error
)

func TestTestMachine(t *testing.T) {
	if r, _ := command(context.Background(), hostCmdTimeout, "", nil, "systemctl", "is-active", "--quiet", "hlabd-dev"); r.code == 0 {
		t.Fatal("hlabd-dev is active on the host; the Windows VM runs alone: stop it first")
	}
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	vmDir := filepath.Join(home, "vm", "windows11-test")
	shared = env{root: root, vmDir: vmDir, reports: filepath.Join(vmDir, "reports"), iso: os.Getenv("HLAB_WINDOWS_ISO")}

	t.Run("TM-06", logged(testTM06))
	t.Run("TM-07", logged(testTM07))
	t.Run("TM-08", logged(testTM08))
}

// testTM06: with HLAB_WINDOWS_ISO set, `task tm:windows:create` alone
// builds a VM that starts, answers SSH, runs Hyper-V and WSL2 with Ansible,
// has the checkout at HEAD with the dev service on its hlabd.exe, and
// names every stage in stages.log.
func testTM06(t *testing.T) {
	e := shared
	if err := e.removeVM(); err != nil {
		t.Fatal(err)
	}
	t.Run("no_iso", logged(testTM06NoISO))

	r, err := e.create()
	if err != nil {
		t.Fatalf("task tm:windows:create: %v\n%s", err, r)
	}
	if r.code != 0 {
		t.Fatalf("task tm:windows:create exit %d, want 0\n%s", r.code, r)
	}
	if last := lastLine(r.stdout); !strings.HasPrefix(last, "ready") {
		t.Errorf("last line of stdout %q, want \"ready: <vm folder>\"", last)
	}

	e.startVM(t)

	if out, err := e.guest(sshCmdTimeout, "(Get-Service vmms).Status"); err != nil || strings.TrimSpace(out) != "Running" {
		t.Errorf("Hyper-V service vmms: %q (%v), want Running", strings.TrimSpace(out), err)
	}
	if out, err := e.guest(wslCmdTimeout, "wsl.exe -d "+guestDistro+" -- bash -lc 'ansible --version'"); err != nil || !strings.Contains(out, "ansible") {
		t.Errorf("ansible --version in WSL2 %s: %v\n%s", guestDistro, err, out)
	}

	head := e.head(t)
	if out, err := e.guest(sshCmdTimeout, "git -C "+guestCheckout+" rev-parse HEAD"); err != nil || strings.TrimSpace(out) != head {
		t.Errorf("checkout in the guest at %q (%v), want HEAD %s", strings.TrimSpace(out), err, head)
	}

	out, err := e.guest(sshCmdTimeout, "Get-CimInstance Win32_Service -Filter 'Name=''hlab-dev''' | Select-Object State,PathName | ConvertTo-Json")
	var svc struct{ State, PathName string }
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimSpace(out)), &svc)
	}
	program := guestCheckout + `\bin\hlabd.exe`
	if err != nil || !strings.Contains(strings.ToLower(svc.PathName), strings.ToLower(program)) {
		t.Errorf("service hlab-dev: %+v (%v), want it to run %s\n%s", svc, err, program, out)
	}
	if out, err := e.guest(sshCmdTimeout, "Test-Path '"+program+"'"); err != nil || strings.TrimSpace(out) != "True" {
		t.Errorf("%s in the guest: %q (%v), want it built", program, strings.TrimSpace(out), err)
	}

	stages, err := os.ReadFile(filepath.Join(e.vmDir, "stages.log"))
	if err != nil {
		t.Fatalf("stages.log: %v", err)
	}
	lower := strings.ToLower(string(stages))
	for _, stage := range []string{"media", "install", "hyper-v", "tools", "wsl", "build", "dev", "cloud"} {
		if !strings.Contains(lower, stage) {
			t.Errorf("stages.log does not name the stage %q:\n%s", stage, stages)
		}
	}
}

// testTM06NoISO: without the ISO the command refuses at once with exit 2,
// names HLAB_WINDOWS_ISO and creates no disk.
func testTM06NoISO(t *testing.T) {
	e := shared
	cases := []struct {
		name string
		iso  func(dir string) (value string, set bool)
	}{
		// Unset: the script itself, so a HLAB_WINDOWS_ISO in .env, which
		// Task's dotenv would add, cannot fill it.
		{name: "unset", iso: func(string) (string, bool) { return "", false }},
		{name: "missing file", iso: func(dir string) (string, bool) { return filepath.Join(dir, "missing.iso"), true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			vm := filepath.Join(dir, "vm")
			extra := map[string]string{"HLAB_TM_WINDOWS_VM": vm}
			name, args := "task", []string{"-x", "tm:windows:create"}
			if iso, set := tc.iso(dir); set {
				extra["HLAB_WINDOWS_ISO"] = iso
			} else {
				extra["HLAB_WINDOWS_ISO"] = unsetVar
				name, args = filepath.Join(e.root, "scripts", "testmachine", "windows", "create.sh"), nil
			}
			r, err := command(context.Background(), refuseTimeout, e.root, extra, name, args...)
			if err != nil && r.code < 0 {
				t.Fatalf("create without the ISO: %v\n%s", err, r)
			}
			if r.code != 2 {
				t.Errorf("exit %d, want 2\n%s", r.code, r)
			}
			if !strings.Contains(r.stdout+r.stderr, "HLAB_WINDOWS_ISO") {
				t.Errorf("message does not name HLAB_WINDOWS_ISO:\n%s", r)
			}
			if disks, _ := filepath.Glob(filepath.Join(vm, "*.qcow2")); len(disks) > 0 {
				t.Errorf("refused create left a disk: %v", disks)
			}
		})
	}
}

// testTM07: a filtered run of the HEAD of the checkout ends with exit 0
// and a report with API-01 passed and CAT-03 skipped with a reason, the log
// beside it and the VM shut down.
func testTM07(t *testing.T) {
	e := shared
	e.ensureVM(t)
	head := e.head(t)
	r, report := e.runE2E(t, tm07Timeout, head, "-run", "^TestE2E$/^(API-01|CAT-03)$")
	if r.code != 0 {
		t.Errorf("task tm:windows:e2e exit %d, want 0\n%s", r.code, r)
	}
	if got := report.fields["commit"]; got != head {
		t.Errorf("report commit %q, want HEAD %s", got, head)
	}
	if got := report.fields["result"]; got != "passed" {
		t.Errorf("report result %q, want passed\n%s", got, report.text)
	}
	if !containsName(report.sections["passed"], "TestE2E/API-01") {
		t.Errorf("API-01 is not among the passed:\n%s", report.text)
	}
	skip, ok := findName(report.sections["skipped"], "TestE2E/CAT-03")
	if !ok || skipReason(skip) == "" {
		t.Errorf("CAT-03 is not among the skipped with a reason (%q):\n%s", skip, report.text)
	}
	log, err := os.Stat(filepath.Join(e.reports, "windows-"+head+".log"))
	if err != nil || log.Size() == 0 {
		t.Errorf("log beside the report: %v", err)
	}
	if pid, alive := e.qemuAlive(); alive {
		t.Errorf("QEMU (pid %d) still runs after the run", pid)
	}
}

// testTM08: the full run ends with exit 0, result passed, nothing failed,
// unfinished or broken, and every skip with a reason.
func testTM08(t *testing.T) {
	e := shared
	e.ensureVM(t)
	head := e.head(t)
	r, report := e.runE2E(t, tm08Timeout, head)
	if r.code != 0 {
		t.Errorf("task tm:windows:e2e exit %d, want 0\n%s", r.code, lastLines(r.stdout+r.stderr, 60))
	}
	if got := report.fields["result"]; got != "passed" {
		t.Errorf("report result %q, want passed", got)
	}
	for _, field := range []string{"failed", "unfinished"} {
		if got := report.fields[field]; got != "0" {
			t.Errorf("report %s: %q, want 0", field, got)
		}
	}
	for _, section := range []string{"failed", "unfinished", "broken packages"} {
		if items := report.sections[section]; len(items) > 0 {
			t.Errorf("report section %s lists %v, want none", section, items)
		}
	}
	for _, skip := range report.sections["skipped"] {
		if skipReason(skip) == "" {
			t.Errorf("skip without a reason: %q", skip)
		}
	}
	if t.Failed() {
		t.Logf("report:\n%s", report.text)
	}
}

// create runs `task tm:windows:create` with the ISO and no input.
func (e env) create() (result, error) {
	if e.iso == "" {
		return result{code: -1}, errors.New("HLAB_WINDOWS_ISO is not set: it must name the Windows 11 ISO the test VM is built from")
	}
	return command(context.Background(), createTimeout, e.root, map[string]string{"HLAB_WINDOWS_ISO": e.iso},
		"task", "-x", "tm:windows:create")
}

// ensureVM builds the test VM once when it has no disk, so TM-07 and TM-08
// run also alone.
func (e env) ensureVM(t *testing.T) {
	t.Helper()
	createOnce.Do(func() {
		if disks, _ := filepath.Glob(filepath.Join(e.vmDir, "*.qcow2")); len(disks) > 0 {
			return
		}
		if createErr = e.removeVM(); createErr != nil {
			return
		}
		r, err := e.create()
		switch {
		case err != nil:
			createErr = fmt.Errorf("task tm:windows:create: %w\n%s", err, r)
		case r.code != 0:
			createErr = fmt.Errorf("task tm:windows:create exit %d\n%s", r.code, r)
		}
	})
	if createErr != nil {
		t.Fatal(createErr)
	}
}

// runE2E runs `task tm:windows:e2e -- <flags>` for head and returns the
// parsed report it names on its last line.
func (e env) runE2E(t *testing.T, timeout time.Duration, head string, flags ...string) (result, report) {
	t.Helper()
	want := filepath.Join(e.reports, "windows-"+head+".txt")
	for _, f := range []string{want, strings.TrimSuffix(want, ".txt") + ".log"} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	args := []string{"-x", "tm:windows:e2e"}
	if len(flags) > 0 {
		args = append(append(args, "--"), flags...)
	}
	r, err := command(context.Background(), timeout, e.root, nil, "task", args...)
	if err != nil && r.code < 0 {
		t.Fatalf("task tm:windows:e2e: %v\n%s", err, lastLines(r.stdout+r.stderr, 60))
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
	return r, parseReport(string(data))
}

// report is the text form of tools/tmreport: "key: value" lines, then
// sections headed "<name>:" with one entry per line.
type report struct {
	text     string
	fields   map[string]string
	sections map[string][]string
}

func parseReport(text string) report {
	r := report{text: text, fields: map[string]string{}, sections: map[string][]string{}}
	section := ""
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if name, ok := strings.CutSuffix(line, ":"); ok && !strings.Contains(name, ": ") {
			section = name
			if _, seen := r.sections[section]; !seen {
				r.sections[section] = nil
			}
			continue
		}
		if section != "" {
			if line != "none" && line != "-" {
				r.sections[section] = append(r.sections[section], line)
			}
			continue
		}
		if k, v, ok := strings.Cut(line, ": "); ok {
			r.fields[k] = strings.TrimSpace(v)
		}
	}
	return r
}

// findName returns the entry naming test (the name, then " - reason" for
// a skip). The report lists leaf tests, so a test with subtests is named
// by its subtests: "test/...".
func findName(entries []string, test string) (string, bool) {
	for _, entry := range entries {
		if entry == test || strings.HasPrefix(entry, test+" ") || strings.HasPrefix(entry, test+"/") {
			return entry, true
		}
	}
	return "", false
}

func containsName(entries []string, test string) bool {
	_, ok := findName(entries, test)
	return ok
}

// skipReason is the reason of a skipped entry "name - reason".
func skipReason(entry string) string {
	_, reason, _ := strings.Cut(entry, " - ")
	return strings.TrimSpace(reason)
}

// removeVM stops a QEMU of the VM folder and removes the folder.
func (e env) removeVM() error {
	if _, alive := e.qemuAlive(); alive {
		r, err := command(context.Background(), vmStopTimeout, e.root, nil, e.vmScript(), "stop")
		if err != nil || r.code != 0 {
			return fmt.Errorf("vm.sh stop: %v\n%s", err, r)
		}
	}
	if pid, alive := e.qemuAlive(); alive {
		return fmt.Errorf("QEMU of %s (pid %d) still runs", e.vmDir, pid)
	}
	return os.RemoveAll(e.vmDir)
}

// startVM starts the VM, waits for SSH and stops it at the end of the test.
func (e env) startVM(t *testing.T) {
	t.Helper()
	r, err := command(context.Background(), vmStartTimeout, e.root, nil, e.vmScript(), "start")
	if err != nil || r.code != 0 {
		t.Fatalf("vm.sh start: %v\n%s", err, r)
	}
	t.Cleanup(func() {
		r, err := command(context.Background(), vmStopTimeout, e.root, nil, e.vmScript(), "stop")
		if err != nil || r.code != 0 {
			t.Errorf("vm.sh stop: %v\n%s", err, r)
		}
	})
	var last error
	if err := waitFor(sshUpTimeout, 10*time.Second, func() bool {
		var out string
		out, last = e.guest(30*time.Second, "Write-Output ok")
		return last == nil && strings.TrimSpace(out) == "ok"
	}); err != nil {
		t.Fatalf("guest SSH: %v (last: %v)", err, last)
	}
}

func (e env) vmScript() string {
	return filepath.Join(e.root, "scripts", "testmachine", "windows", "vm.sh")
}

// guest runs a PowerShell command line in the guest over SSH and returns
// stdout; a non-zero exit is an error carrying stderr.
func (e env) guest(timeout time.Duration, cmd string) (string, error) {
	r, err := command(context.Background(), timeout, "", nil, "ssh",
		"-i", filepath.Join(e.vmDir, "id_ed25519"), "-p", "2222",
		"-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null", "-o", "ConnectTimeout=10", "-o", "LogLevel=ERROR",
		"hlab@127.0.0.1", cmd)
	if err == nil && r.code != 0 {
		err = fmt.Errorf("exit %d: %s", r.code, strings.TrimSpace(r.stderr))
	}
	return r.stdout, err
}

// head is the full sha of HEAD of the checkout.
func (e env) head(t *testing.T) string {
	t.Helper()
	r, err := command(context.Background(), hostCmdTimeout, e.root, nil, "git", "rev-parse", "HEAD")
	if err != nil || r.code != 0 {
		t.Fatalf("git rev-parse HEAD: %v\n%s", err, r)
	}
	return strings.TrimSpace(r.stdout)
}

// qemuAlive reports whether the QEMU named by <vm>/qemu.pid runs.
func (e env) qemuAlive() (int, bool) {
	data, err := os.ReadFile(filepath.Join(e.vmDir, "qemu.pid"))
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	cmdline, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cmdline"))
	if err != nil || !bytes.Contains(cmdline, []byte("qemu")) {
		return pid, false
	}
	return pid, true
}

// unsetVar in the extra environment of command removes the variable.
const unsetVar = "\x00unset"

// result is the outcome of one external command; code is -1 when it did
// not end by itself.
type result struct {
	stdout, stderr string
	code           int
}

func (r result) String() string {
	return fmt.Sprintf("exit %d\nstdout:\n%s\nstderr:\n%s", r.code, lastLines(r.stdout, 200), lastLines(r.stderr, 100))
}

// command runs a program on the host with no input, the environment plus
// extra and its own deadline; at the deadline its whole process group ends.
func command(ctx context.Context, timeout time.Duration, dir string, extra map[string]string, name string, args ...string) (result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 10 * time.Second
	if extra != nil {
		var envv []string
		for _, kv := range os.Environ() {
			k, _, _ := strings.Cut(kv, "=")
			if _, replaced := extra[k]; !replaced {
				envv = append(envv, kv)
			}
		}
		for k, v := range extra {
			if v != unsetVar {
				envv = append(envv, k+"="+v)
			}
		}
		cmd.Env = envv
	}
	cmd.Env = withVM(cmd.Env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	r := result{stdout: stdout.String(), stderr: stderr.String(), code: -1}
	if cmd.ProcessState != nil && ctx.Err() == nil {
		r.code = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		return r, fmt.Errorf("%s did not finish within %s", filepath.Base(name), timeout)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		err = nil // the exit code is in r
	}
	return r, err
}

// withVM sets the VM folder and the reports folder of the test unless the
// caller set them.
func withVM(envv []string) []string {
	if envv == nil {
		envv = os.Environ()
	}
	set := map[string]bool{}
	for _, kv := range envv {
		k, _, _ := strings.Cut(kv, "=")
		set[k] = true
	}
	if !set["HLAB_TM_WINDOWS_VM"] {
		envv = append(envv, "HLAB_TM_WINDOWS_VM="+shared.vmDir)
	}
	if !set["HLAB_TM_REPORTS"] {
		envv = append(envv, "HLAB_TM_REPORTS="+shared.reports)
	}
	return envv
}

// waitFor polls cond until it is true or the deadline passes.
func waitFor(timeout, interval time.Duration, cond func() bool) error {
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("condition not met within %s", timeout)
		}
		time.Sleep(interval)
	}
}

// logged logs a row's start, end and elapsed time.
func logged(f func(t *testing.T)) func(t *testing.T) {
	return func(t *testing.T) {
		start := time.Now()
		t.Logf("%s start %s", t.Name(), start.Format(time.RFC3339))
		t.Cleanup(func() {
			end := time.Now()
			t.Logf("%s end %s after %s", t.Name(), end.Format(time.RFC3339), end.Sub(start).Round(time.Second))
		})
		f(t)
	}
}

// repoRoot is the folder holding go.mod, searched upwards.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repository root (go.mod) not found")
		}
		dir = parent
	}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
