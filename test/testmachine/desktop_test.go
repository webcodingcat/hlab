//go:build testmachine && linux

package testmachine

// The desktop VMs of the test machine: `task tm:linux:tray` boots a fresh
// VM of each checked desktop on its installed base, installs the package,
// photographs the tray (TM-03), writes one sheet (TM-04) and checks hlab's
// names on Debian 13 with NetworkManager (TM-05). The rows share one run,
// made once in the test's own folders $HOME/vm/linux-desktop-test; missing
// bases are installed first, two at a time.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/tools/tmscreen/screen"
)

// Deadlines of the desktop rows; the whole test stays below 150 minutes.
const (
	desktopBaseTimeout = 60 * time.Minute // one base, Ubuntu about 30 minutes
	trayRunTimeout     = 40 * time.Minute // the run on existing bases, about 10 minutes
)

// The desktop VMs use port offset 10 and their own QEMU names.
const (
	desktopPortOffset  = 10
	desktopQEMUPrefix  = "hlab-desktop"
	desktopPicSteps    = 5
	desktopNamesSystem = "debian-13"
)

// desktopPictures are the steps with a picture, in sheet order.
var desktopPictures = []string{"notice", "icon", "menu", "window", "console"}

// diskStamp identifies a disk file's content state without reading it.
type diskStamp struct {
	ino   uint64
	size  int64
	mtime time.Time
}

// trayRun is the outcome of the shared `task tm:linux:tray`.
type trayRun struct {
	r      result
	start  time.Time
	head   string
	sheet  string               // path named by the last line, "" when none
	runDir string               // the sheet path without ".html"
	bases  map[string]diskStamp // base disks before the run
	runs   map[string]diskStamp // run disks before the run (absent: none)
	err    error                // the run could not be made
}

var (
	desktopEnv  linuxEnv // vms: HLAB_TM_DESKTOP_VMS
	trayOnce    sync.Once
	trayOutcome trayRun
)

func TestTestMachineDesktop(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	vms := filepath.Join(home, "vm", "linux-desktop-test")
	desktopEnv = linuxEnv{root: root, vms: vms, reports: filepath.Join(vms, "reports")}
	// vm.sh and desktop.sh started by the test address the desktop VMs.
	t.Setenv("HLAB_TM_LINUX_PORT_OFFSET", strconv.Itoa(desktopPortOffset))
	t.Setenv("HLAB_TM_QEMU_PREFIX", desktopQEMUPrefix)

	t.Run("TM-03", func(t *testing.T) {
		t.Run("fresh_vm", logged(testTM03FreshVM))
		t.Run("screenshots", logged(testTM03Screenshots))
	})
	t.Run("TM-04", logged(testTM04))
	t.Run("TM-05", logged(testTM05))
}

// testTM03FreshVM: every desktop's run VM is a new overlay on its base,
// the base disks did not change, and in the run VM the package is
// installed with apt or pacman while go, node and task are absent.
func testTM03FreshVM(t *testing.T) {
	run := desktopRun(t)
	for _, s := range linuxSystems {
		base := filepath.Join(desktopEnv.vms, s.name, "disk.qcow2")
		disk := filepath.Join(desktopEnv.vms, "run", s.name, "disk.qcow2")
		if got, err := stampOf(base); err != nil {
			t.Errorf("%s: base disk: %v", s.name, err)
		} else if got != run.bases[s.name] {
			t.Errorf("%s: base disk changed by the run: before %+v, after %+v", s.name, run.bases[s.name], got)
		}
		got, err := stampOf(disk)
		if err != nil {
			t.Errorf("%s: run disk: %v", s.name, err)
			continue
		}
		if old, ok := run.runs[s.name]; ok && old.ino == got.ino {
			t.Errorf("%s: run disk %s is the one of before the run (inode %d), want a new overlay", s.name, disk, got.ino)
		}
		if got.mtime.Before(run.start) {
			t.Errorf("%s: run disk last written %s, before the run started %s", s.name, got.mtime, run.start)
		}
		if backing, err := backingFile(disk); err != nil {
			t.Errorf("%s: %v", s.name, err)
		} else if backing != base {
			t.Errorf("%s: run disk backed by %q, want the base %s", s.name, backing, base)
		}
	}
	if t.Failed() {
		return
	}
	for _, s := range linuxSystems {
		checkRunVM(t, s)
	}
}

// checkRunVM boots the run VM of one desktop and checks its package and
// the absence of the development tools; it is shut down again.
func checkRunVM(t *testing.T, s linuxSystem) {
	t.Helper()
	e := linuxEnv{root: desktopEnv.root, vms: filepath.Join(desktopEnv.vms, "run"), reports: desktopEnv.reports}
	port, err := strconv.Atoi(s.port)
	if err != nil {
		t.Fatal(err)
	}
	s.port = strconv.Itoa(port + desktopPortOffset)
	r, err := command(context.Background(), vmStartTimeout, e.root, e.extra(), e.vmScript(), s.name, "start")
	if err != nil || r.code != 0 {
		t.Errorf("vm.sh %s start (run VM): %v\n%s", s.name, err, r)
		return
	}
	defer func() {
		r, err := command(context.Background(), vmStopTimeout, e.root, e.extra(), e.vmScript(), s.name, "stop")
		if err != nil || r.code != 0 {
			t.Errorf("vm.sh %s stop (run VM): %v\n%s", s.name, err, r)
		}
	}()
	var last error
	if err := waitFor(sshUpTimeout, 10*time.Second, func() bool {
		var out string
		out, last = e.guest(s, 30*time.Second, "echo ok")
		return last == nil && strings.TrimSpace(out) == "ok"
	}); err != nil {
		t.Errorf("%s: run VM SSH as tester: %v (last: %v)", s.name, err, last)
		return
	}
	out, err := e.guest(s, sshCmdTimeout, `bash -lc 'for c in go node task; do command -v "$c" >/dev/null && echo "found $c"; done; true'`)
	if err != nil {
		t.Errorf("%s: look for go, node and task: %v", s.name, err)
	} else if strings.TrimSpace(out) != "" {
		t.Errorf("%s: the run VM has development tools: %s", s.name, strings.TrimSpace(out))
	}
	const pkg = `if command -v pacman >/dev/null; then
  pacman -Q hlab && grep -q '\[ALPM\] installed hlab ' /var/log/pacman.log && echo "pacman"
else
  dpkg-query -W -f='${Status}\n' hlab | grep -qx 'install ok installed' && grep -Eq '^Install: .*\bhlab:' /var/log/apt/history.log && echo "apt"
fi`
	out, err = e.guest(s, sshCmdTimeout, pkg)
	if err != nil || (!hasLine(out, "pacman") && !hasLine(out, "apt")) {
		t.Errorf("%s: hlab is not installed with apt or pacman: %v\n%s", s.name, err, out)
	}
}

// testTM03Screenshots: the run exits 0 and each desktop has the five
// 1280x800 pictures, each showing what its step promises.
func testTM03Screenshots(t *testing.T) {
	run := desktopRun(t)
	if run.r.code != 0 {
		t.Errorf("task tm:linux:tray exit %d, want 0\n%s", run.r.code, run.r)
	}
	if run.runDir == "" {
		t.Fatalf("no sheet named on the last line\n%s", run.r)
	}
	for _, s := range linuxSystems {
		dir := filepath.Join(run.runDir, s.name)
		pics := map[string]image.Image{}
		for _, step := range desktopPictures {
			img, err := readPNG(filepath.Join(dir, step+".png"))
			if err != nil {
				t.Errorf("%s: %v", s.name, err)
				continue
			}
			if err := screen.CheckSize(img); err != nil {
				t.Errorf("%s: %s.png: %v", s.name, step, err)
				continue
			}
			pics[step] = img
		}
		if img, ok := pics["notice"]; ok {
			if logo, found := screen.FindLogo(img); !found || !screen.HasNotice(img, logo) {
				t.Errorf("%s: notice.png shows no window with the group notice (logo found %v)", s.name, found)
			}
		}
		if img, ok := pics["icon"]; ok {
			if icon, err := screen.FindIcon(img); err != nil {
				t.Errorf("%s: icon.png: %v", s.name, err)
			} else if state, err := screen.ReadIconState(img, icon); err != nil || state != screen.IconRunning {
				t.Errorf("%s: icon.png: icon state %q (%v), want %q", s.name, state, err, screen.IconRunning)
			}
		}
		if img, ok := pics["menu"]; ok && pics["icon"] != nil {
			if n := screen.Changed(pics["icon"], img); n <= 3000 {
				t.Errorf("%s: menu.png differs from icon.png in %d pixels, want a menu (more than 3000)", s.name, n)
			}
		}
		if img, ok := pics["window"]; ok {
			if _, found := screen.FindLogo(img); !found {
				t.Errorf("%s: window.png shows no open main window", s.name)
			}
		}
		if img, ok := pics["console"]; ok {
			if state, _ := screen.ReadConsole(img); state != screen.ConsoleConnected {
				t.Errorf("%s: console.png: console state %d, want connected (%d)", s.name, state, screen.ConsoleConnected)
			}
		}
	}
}

// testTM04: the last line names one sheet of the commit with the 25
// pictures embedded, each labelled "<desktop> / <step>", and Debian's names.
func testTM04(t *testing.T) {
	run := desktopRun(t)
	if run.sheet == "" {
		t.Fatalf("last line of stdout %q, want \"sheet: <path>\"\n%s", lastLine(run.r.stdout), run.r)
	}
	if dir := filepath.Dir(run.sheet); dir != desktopEnv.reports {
		t.Errorf("sheet %s is not in the reports folder %s", run.sheet, desktopEnv.reports)
	}
	sha := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(run.sheet), "tray-"), ".html")
	if len(sha) < 7 || !strings.HasPrefix(run.head, sha) || filepath.Base(run.sheet) != "tray-"+sha+".html" {
		t.Errorf("sheet file %s, want tray-<sha of HEAD %s>.html", filepath.Base(run.sheet), run.head)
	}
	data, err := os.ReadFile(run.sheet)
	if err != nil {
		t.Fatalf("sheet: %v", err)
	}
	html := string(data)
	if n, want := strings.Count(html, "data:image/png;base64,"), len(linuxSystems)*desktopPicSteps; n != want {
		t.Errorf("sheet embeds %d pictures, want %d", n, want)
	}
	for _, s := range linuxSystems {
		for _, step := range desktopPictures {
			if label := s.name + " / " + step; !strings.Contains(html, label) {
				t.Errorf("sheet has no label %q", label)
			}
		}
	}
	if label := desktopNamesSystem + " / names"; !strings.Contains(html, label) {
		t.Errorf("sheet has no label %q", label)
	}
}

// testTM05: Debian's names.txt of the run: NetworkManager active and
// systemd-resolved not; while the cloud runs resolv.conf names hlab and
// api.hetzner.internal, web.lab.test and debian.org resolve as promised.
func testTM05(t *testing.T) {
	run := desktopRun(t)
	if run.runDir == "" {
		t.Fatalf("no sheet named on the last line\n%s", run.r)
	}
	data, err := os.ReadFile(filepath.Join(run.runDir, desktopNamesSystem, "names.txt"))
	if err != nil {
		t.Fatalf("names.txt: %v", err)
	}
	text := string(data)
	if got := unitState(text, "NetworkManager", 0); got != "active" {
		t.Errorf("NetworkManager %q, want active\n%s", got, text)
	}
	if got := unitState(text, "systemd-resolved", 1); got == "active" || got == "" {
		t.Errorf("systemd-resolved %q, want not active\n%s", got, text)
	}
	if !namesHlab(text) {
		t.Errorf("no /etc/resolv.conf line naming hlab while the cloud runs\n%s", text)
	}
	hosts := getentHosts(text)
	if got := hosts["api.hetzner.internal"]; got != "198.19.0.1" {
		t.Errorf("api.hetzner.internal resolves to %q, want 198.19.0.1\n%s", got, text)
	}
	server := serverIPv4(text)
	if server == "" {
		t.Errorf("names.txt names no IPv4 of the server web1\n%s", text)
	} else if got := hosts["web.lab.test"]; got != server {
		t.Errorf("web.lab.test resolves to %q, want the server's IPv4 %s\n%s", got, server, text)
	}
	if hosts["debian.org"] == "" {
		t.Errorf("debian.org does not resolve\n%s", text)
	}
}

// desktopRun makes the shared run once: missing bases first, then the
// stamps of the disks, then `task tm:linux:tray` with no input.
func desktopRun(t *testing.T) trayRun {
	t.Helper()
	head := env{root: desktopEnv.root}.head(t)
	trayOnce.Do(func() {
		e := desktopEnv
		run := trayRun{head: head, bases: map[string]diskStamp{}, runs: map[string]diskStamp{}}
		if err := ensureBases(e); err != nil {
			run.err = err
			trayOutcome = run
			return
		}
		for _, s := range linuxSystems {
			stamp, err := stampOf(filepath.Join(e.vms, s.name, "disk.qcow2"))
			if err != nil {
				run.err = fmt.Errorf("%s: base disk after its install: %w", s.name, err)
				trayOutcome = run
				return
			}
			run.bases[s.name] = stamp
			if stamp, err := stampOf(filepath.Join(e.vms, "run", s.name, "disk.qcow2")); err == nil {
				run.runs[s.name] = stamp
			}
		}
		if err := os.RemoveAll(e.reports); err != nil {
			run.err = err
			trayOutcome = run
			return
		}
		run.start = time.Now()
		r, err := command(context.Background(), trayRunTimeout, e.root, desktopExtra(e), "task", "-x", "tm:linux:tray")
		run.r = r
		if err != nil && r.code < 0 {
			run.err = fmt.Errorf("task tm:linux:tray: %w\n%s", err, r)
		}
		if path, ok := strings.CutPrefix(lastLine(r.stdout), "sheet: "); ok {
			run.sheet = filepath.Clean(strings.TrimSpace(path))
			run.runDir = strings.TrimSuffix(run.sheet, ".html")
		}
		trayOutcome = run
	})
	if trayOutcome.err != nil {
		t.Fatal(trayOutcome.err)
	}
	return trayOutcome
}

// ensureBases installs each missing base with desktop.sh, two at a time.
func ensureBases(e linuxEnv) error {
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	script := filepath.Join(e.root, "scripts", "testmachine", "linux", "desktop.sh")
	for _, s := range linuxSystems {
		if _, err := os.Stat(filepath.Join(e.vms, s.name, "disk.qcow2")); err == nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			linuxSlots <- struct{}{}
			defer func() { <-linuxSlots }()
			r, err := command(context.Background(), desktopBaseTimeout, e.root, desktopExtra(e), script, s.name)
			if err == nil && r.code != 0 {
				err = fmt.Errorf("exit %d", r.code)
			}
			if err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("desktop.sh %s: %w\n%s", s.name, err, r))
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// desktopExtra is the environment of the desktop commands: the test's
// folders and all five desktops.
func desktopExtra(e linuxEnv) map[string]string {
	return map[string]string{
		"HLAB_TM_DESKTOP_VMS":   e.vms,
		"HLAB_TM_REPORTS":       e.reports,
		"HLAB_TM_LINUX_SYSTEMS": unsetVar,
	}
}

func stampOf(path string) (diskStamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return diskStamp{}, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return diskStamp{}, fmt.Errorf("%s: no inode", path)
	}
	return diskStamp{ino: st.Ino, size: info.Size(), mtime: info.ModTime()}, nil
}

// backingFile is the absolute backing file of a qcow2 overlay.
func backingFile(disk string) (string, error) {
	r, err := command(context.Background(), hostCmdTimeout, "", nil, "qemu-img", "info", "-U", "--output=json", disk)
	if err != nil || r.code != 0 {
		return "", fmt.Errorf("qemu-img info %s: %v\n%s", disk, err, r)
	}
	var info struct {
		Backing     string `json:"backing-filename"`
		FullBacking string `json:"full-backing-filename"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &info); err != nil {
		return "", fmt.Errorf("qemu-img info %s: %w", disk, err)
	}
	if info.FullBacking != "" {
		return filepath.Clean(info.FullBacking), nil
	}
	if info.Backing == "" || filepath.IsAbs(info.Backing) {
		return filepath.Clean(info.Backing), nil
	}
	return filepath.Join(filepath.Dir(disk), info.Backing), nil
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

// unitState is the state `systemctl is-active` gives for unit: the last
// word of a line naming the unit, otherwise the index-th bare state line.
func unitState(text, unit string, index int) string {
	var bare []string
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(strings.ReplaceAll(line, ":", " "))
		if len(f) == 0 {
			continue
		}
		if len(f) > 1 && containsWord(strings.Join(f, " "), unit) {
			return f[len(f)-1]
		}
		if len(f) == 1 {
			switch f[0] {
			case "active", "inactive", "failed", "unknown", "activating", "deactivating":
				bare = append(bare, f[0])
			}
		}
	}
	if index < len(bare) {
		return bare[index]
	}
	return ""
}

// namesHlab reports whether a resolv.conf line names hlab: a comment
// naming it or hlab's resolver 198.19.0.1.
func namesHlab(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "#"); i >= 0 && strings.Contains(strings.ToLower(line[i:]), "hlab") {
			return true
		}
		if strings.Join(strings.Fields(line), " ") == "nameserver 198.19.0.1" {
			return true
		}
	}
	return false
}

// getentHosts maps each name of a `getent hosts` line to the first
// address given for it.
func getentHosts(text string) map[string]string {
	hosts := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || net.ParseIP(f[0]) == nil {
			continue
		}
		for _, name := range f[1:] {
			if _, seen := hosts[name]; !seen {
				hosts[name] = f[0]
			}
		}
	}
	return hosts
}

// serverIPv4 is the IPv4 on a line naming the server web1 that is not a
// getent line.
func serverIPv4(text string) string {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || net.ParseIP(f[0]) != nil || !containsWord(strings.NewReplacer(":", " ", ",", " ", "=", " ").Replace(line), "web1") {
			continue
		}
		for _, w := range f {
			if ip := net.ParseIP(strings.Trim(w, ",;()")); ip != nil && ip.To4() != nil {
				return ip.String()
			}
		}
	}
	return ""
}
