//go:build e2e && linux

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/webcodingcat/hlab/test/traylaunch"
)

// LUI-01 drives the real tray in the user's Plasma Wayland session: the e2e
// GUI build of hlab-tray (own single-instance ID, so the user's tray may
// keep running), its StatusNotifierItem and D-Bus menu read and clicked
// with godbus, its window found and changed through KWin scripts.

const (
	sniWatcher      = "org.kde.StatusNotifierWatcher"
	sniWatcherPath  = dbus.ObjectPath("/StatusNotifierWatcher")
	sniItemIface    = "org.kde.StatusNotifierItem"
	dbusmenuIface   = "com.canonical.dbusmenu"
	kwinService     = "org.kde.KWin"
	kwinReportIface = "dev.hlab.e2e.KWinReport"
)

// sniPixmap is one entry of the item's IconPixmap (ARGB32, big-endian).
type sniPixmap struct {
	W, H int32
	Pix  []byte
}

// sniTooltip is the item's ToolTip: icon name, icons, title, text.
type sniTooltip struct {
	Icon  string
	Icons []sniPixmap
	Title string
	Text  string
}

// menuEntry is one top-level entry of the item's D-Bus menu.
type menuEntry struct {
	ID        int32
	Label     string
	Separator bool
	Enabled   bool
	Visible   bool
}

// sniItem is the tray's StatusNotifierItem on the session bus.
type sniItem struct {
	conn *dbus.Conn
	svc  string // unique bus name of the tray
	path dbus.ObjectPath
}

// sessionBus connects to the session bus; without a StatusNotifierWatcher
// on it the test fails, naming the Plasma session it needs.
func sessionBus(t *testing.T) *dbus.Conn {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("LUI-01 needs a running KDE Plasma Wayland session of this user: no session D-Bus (%v)", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	var has bool
	if err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, sniWatcher).Store(&has); err != nil || !has {
		t.Fatalf("LUI-01 needs a running KDE Plasma Wayland session of this user: no %s on the session bus (%v)", sniWatcher, err)
	}
	return conn
}

// registeredItems is the watcher's list of items, "<bus name>/<path>".
func registeredItems(conn *dbus.Conn) ([]string, error) {
	v, err := conn.Object(sniWatcher, sniWatcherPath).GetProperty(sniWatcher + ".RegisteredStatusNotifierItems")
	if err != nil {
		return nil, fmt.Errorf("read RegisteredStatusNotifierItems: %w", err)
	}
	items, ok := v.Value().([]string)
	if !ok {
		return nil, fmt.Errorf("RegisteredStatusNotifierItems has signature %s", v.Signature())
	}
	return items, nil
}

// busPID is the process ID owning a bus name.
func busPID(conn *dbus.Conn, name string) (int, error) {
	var pid uint32
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixProcessID", 0, name).Store(&pid); err != nil {
		return 0, err
	}
	return int(pid), nil
}

// findItem returns the registered item whose bus name belongs to pid, or
// nil when there is none yet.
func findItem(conn *dbus.Conn, pid int) (*sniItem, error) {
	items, err := registeredItems(conn)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		svc, path, found := strings.Cut(it, "/")
		if !found {
			path = "StatusNotifierItem"
		}
		if p, err := busPID(conn, svc); err == nil && p == pid {
			return &sniItem{conn: conn, svc: svc, path: dbus.ObjectPath("/" + path)}, nil
		}
	}
	return nil, nil
}

// listed reports whether the watcher still lists the item.
func (it *sniItem) listed() (bool, error) {
	items, err := registeredItems(it.conn)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(items, func(s string) bool {
		svc, _, _ := strings.Cut(s, "/")
		return svc == it.svc
	}), nil
}

func (it *sniItem) prop(name string, out any) error {
	v, err := it.conn.Object(it.svc, it.path).GetProperty(sniItemIface + "." + name)
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if err := dbus.Store([]any{v.Value()}, out); err != nil {
		return fmt.Errorf("read %s (signature %s): %w", name, v.Signature(), err)
	}
	return nil
}

func (it *sniItem) id() (string, error) {
	var s string
	err := it.prop("Id", &s)
	return s, err
}

func (it *sniItem) tooltip() (sniTooltip, error) {
	var tt sniTooltip
	err := it.prop("ToolTip", &tt)
	return tt, err
}

func (it *sniItem) iconPixmap() ([]sniPixmap, error) {
	var px []sniPixmap
	err := it.prop("IconPixmap", &px)
	return px, err
}

// menuPath is the object path of the item's D-Bus menu.
func (it *sniItem) menuPath() (dbus.ObjectPath, error) {
	var p dbus.ObjectPath
	err := it.prop("Menu", &p)
	return p, err
}

// menu reads the top-level entries of the item's D-Bus menu.
func (it *sniItem) menu() ([]menuEntry, error) {
	path, err := it.menuPath()
	if err != nil {
		return nil, err
	}
	var rev uint32
	var root struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}
	if err := it.conn.Object(it.svc, path).Call(dbusmenuIface+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&rev, &root); err != nil {
		return nil, fmt.Errorf("GetLayout: %w", err)
	}
	var out []menuEntry
	for _, c := range root.Children {
		var child struct {
			ID       int32
			Props    map[string]dbus.Variant
			Children []dbus.Variant
		}
		if err := dbus.Store([]any{c.Value()}, &child); err != nil {
			return nil, fmt.Errorf("menu entry (signature %s): %w", c.Signature(), err)
		}
		e := menuEntry{ID: child.ID, Enabled: true, Visible: true}
		if v, ok := child.Props["label"]; ok {
			e.Label, _ = v.Value().(string)
		}
		if v, ok := child.Props["type"]; ok {
			s, _ := v.Value().(string)
			e.Separator = s == "separator"
		}
		if v, ok := child.Props["enabled"]; ok {
			e.Enabled, _ = v.Value().(bool)
		}
		if v, ok := child.Props["visible"]; ok {
			e.Visible, _ = v.Value().(bool)
		}
		out = append(out, e)
	}
	return out, nil
}

// visibleLabels are the labels of the visible menu entries that are not
// separators, in order; the first is the status line.
func visibleLabels(menu []menuEntry) []string {
	var labels []string
	for _, e := range menu {
		if e.Visible && !e.Separator {
			labels = append(labels, e.Label)
		}
	}
	return labels
}

// click sends "clicked" to the enabled, visible menu entry with this label.
func (it *sniItem) click(label string) error {
	menu, err := it.menu()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(menu, func(e menuEntry) bool { return e.Label == label && e.Visible && !e.Separator })
	if i < 0 {
		return fmt.Errorf("no menu entry %q in %q", label, visibleLabels(menu))
	}
	if !menu[i].Enabled {
		return fmt.Errorf("menu entry %q is disabled", label)
	}
	path, err := it.menuPath()
	if err != nil {
		return err
	}
	return it.conn.Object(it.svc, path).Call(dbusmenuIface+".Event", 0,
		menu[i].ID, "clicked", dbus.MakeVariant(""), uint32(time.Now().Unix())).Err
}

// activate is a primary click on the item.
func (it *sniItem) activate() error {
	return it.conn.Object(it.svc, it.path).Call(sniItemIface+".Activate", 0, int32(0), int32(0)).Err
}

// kwinWindow is a window as KWin's workspace lists it.
type kwinWindow struct {
	Caption   string `json:"caption"`
	PID       int    `json:"pid"`
	Minimized bool   `json:"minimized"`
	Active    bool   `json:"active"`
}

// kwinReport receives what a KWin script sends back with callDBus.
type kwinReport struct{ ch chan string }

func (r *kwinReport) Report(s string) *dbus.Error {
	select {
	case r.ch <- s:
	default:
	}
	return nil
}

var kwinScripts atomic.Int64

// runKWin loads and runs a KWin script whose body ends by calling
// report(<string>) and returns that string. The script file (an absolute
// path, as KWin needs) and the plugin name are unique per call; both go
// afterwards.
func runKWin(conn *dbus.Conn, body string) (string, error) {
	n := kwinScripts.Add(1)
	plugin := fmt.Sprintf("hlab-e2e-%d-%d", os.Getpid(), n)
	path := dbus.ObjectPath(fmt.Sprintf("/dev/hlab/e2e/kwin%d", n))
	r := &kwinReport{ch: make(chan string, 1)}
	if err := conn.Export(r, path, kwinReportIface); err != nil {
		return "", fmt.Errorf("export %s: %w", path, err)
	}
	defer func() { _ = conn.Export(nil, path, kwinReportIface) }()

	names := conn.Names()
	if len(names) == 0 {
		return "", errors.New("the test's bus connection has no unique name")
	}
	js := fmt.Sprintf("function report(s) { callDBus(%q, %q, %q, \"Report\", s); }\n%s\n",
		names[0], string(path), kwinReportIface, body)
	file, err := filepath.Abs(filepath.Join(harness.tmp, plugin+".js"))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(file, []byte(js), 0o644); err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(file) }()

	sc := conn.Object(kwinService, "/Scripting")
	var id int32
	if err := sc.Call("org.kde.kwin.Scripting.loadScript", 0, file, plugin).Store(&id); err != nil {
		return "", fmt.Errorf("KWin loadScript: %w", err)
	}
	defer sc.Call("org.kde.kwin.Scripting.unloadScript", 0, plugin)
	if id < 0 {
		return "", fmt.Errorf("KWin loadScript %s answered %d", file, id)
	}
	if err := conn.Object(kwinService, dbus.ObjectPath(fmt.Sprintf("/Scripting/Script%d", id))).Call("org.kde.kwin.Script.run", 0).Err; err != nil {
		return "", fmt.Errorf("KWin run script %d: %w", id, err)
	}
	select {
	case s := <-r.ch:
		return s, nil
	case <-time.After(20 * time.Second):
		return "", errors.New("the KWin script reported nothing within 20s")
	}
}

// kwinWindows lists KWin's windows with caption, pid, minimized and active.
func kwinWindows(conn *dbus.Conn) ([]kwinWindow, error) {
	out, err := runKWin(conn, `var out = []; var ws = workspace.windowList();
for (var i = 0; i < ws.length; i++) { var w = ws[i];
  out.push({caption: String(w.caption), pid: w.pid, minimized: w.minimized, active: w.active}); }
report(JSON.stringify(out));`)
	if err != nil {
		return nil, err
	}
	var ws []kwinWindow
	if err := json.Unmarshal([]byte(out), &ws); err != nil {
		return nil, fmt.Errorf("window list %q: %w", out, err)
	}
	return ws, nil
}

// kwinWindowOf returns the window with this caption of process pid, or nil
// when KWin does not list it.
func kwinWindowOf(conn *dbus.Conn, caption string, pid int) (*kwinWindow, error) {
	ws, err := kwinWindows(conn)
	if err != nil {
		return nil, err
	}
	for i := range ws {
		if ws[i].Caption == caption && ws[i].PID == pid {
			return &ws[i], nil
		}
	}
	return nil, nil
}

// kwinChange runs action ("minimize" or "close") on the window with this
// caption of process pid.
func kwinChange(conn *dbus.Conn, caption string, pid int, action string) error {
	var do string
	switch action {
	case "minimize":
		do = "w.minimized = true;"
	case "close":
		do = "w.closeWindow();"
	default:
		return fmt.Errorf("unknown window action %q", action)
	}
	out, err := runKWin(conn, fmt.Sprintf(`var done = "missing"; var ws = workspace.windowList();
for (var i = 0; i < ws.length; i++) { var w = ws[i];
  if (String(w.caption) === %q && w.pid === %d) { %s done = "ok"; } }
report(done);`, caption, pid, do))
	if err != nil {
		return err
	}
	if out != "ok" {
		return fmt.Errorf("%s: KWin lists no window %q of pid %d", action, caption, pid)
	}
	return nil
}

// kwinDesktopFileName returns the desktopFileName KWin reads for the window
// with this caption of process pid; it is how Plasma finds the .desktop
// file and with it the window's icon.
func kwinDesktopFileName(conn *dbus.Conn, caption string, pid int) (string, error) {
	out, err := runKWin(conn, fmt.Sprintf(`var out = {found: false, name: ""}; var ws = workspace.windowList();
for (var i = 0; i < ws.length; i++) { var w = ws[i];
  if (String(w.caption) === %q && w.pid === %d) { out = {found: true, name: String(w.desktopFileName)}; } }
report(JSON.stringify(out));`, caption, pid))
	if err != nil {
		return "", err
	}
	var r struct {
		Found bool   `json:"found"`
		Name  string `json:"name"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return "", fmt.Errorf("desktopFileName %q: %w", out, err)
	}
	if !r.Found {
		return "", fmt.Errorf("KWin lists no window %q of pid %d", caption, pid)
	}
	return r.Name, nil
}

// shippedDesktopName is the base name (without .desktop) of the one
// .desktop file the Arch package ships from packaging/arch.
func shippedDesktopName(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(harness.root, "packaging", "arch", "*.desktop"))
	if err != nil || len(files) != 1 {
		t.Fatalf("want exactly one .desktop file in packaging/arch, found %v (%v)", files, err)
	}
	return strings.TrimSuffix(filepath.Base(files[0]), ".desktop")
}

// trayView is what the item shows at one moment.
type trayView struct {
	tooltip sniTooltip
	labels  []string
	pixmap  []sniPixmap
}

func (it *sniItem) view() (trayView, error) {
	var v trayView
	var err error
	if v.tooltip, err = it.tooltip(); err != nil {
		return v, err
	}
	menu, err := it.menu()
	if err != nil {
		return v, err
	}
	v.labels = visibleLabels(menu)
	v.pixmap, err = it.iconPixmap()
	return v, err
}

func (v trayView) status() string {
	if len(v.labels) == 0 {
		return ""
	}
	return v.labels[0]
}

func (v trayView) String() string {
	return fmt.Sprintf("tooltip %q, menu %q, %d icon pixmaps", v.tooltip.Text, v.labels, len(v.pixmap))
}

func samePixmaps(a, b []sniPixmap) bool {
	return slices.EqualFunc(a, b, func(x, y sniPixmap) bool {
		return x.W == y.W && x.H == y.H && bytes.Equal(x.Pix, y.Pix)
	})
}

var (
	runningRe = regexp.MustCompile(`(?i)running`)
	stoppedRe = regexp.MustCompile(`(?i)stopped`)
	tipRunRe  = regexp.MustCompile(`(?i)^HLab: .*running`)
	tipStopRe = regexp.MustCompile(`(?i)^HLab: .*stopped`)
)

// waitView polls the item's view until cond holds.
func waitView(t *testing.T, it *sniItem, timeout time.Duration, what string, cond func(trayView) bool) trayView {
	t.Helper()
	var last trayView
	var lastErr error
	err := waitFor(timeout, time.Second, func() (bool, error) {
		v, err := it.view()
		if err != nil {
			lastErr = err
			return false, nil
		}
		last, lastErr = v, nil
		return cond(v), nil
	})
	if err != nil {
		t.Fatalf("tray item: %s: %v; last seen: %v (read error %v)", what, err, last, lastErr)
	}
	return last
}

// waitWindow polls KWin until the tray's window "HLab" meets cond (nil:
// not listed).
func waitWindow(t *testing.T, conn *dbus.Conn, pid int, timeout time.Duration, what string, cond func(*kwinWindow) bool) {
	t.Helper()
	var last *kwinWindow
	var lastErr error
	err := waitFor(timeout, time.Second, func() (bool, error) {
		w, err := kwinWindowOf(conn, "HLab", pid)
		if err != nil {
			lastErr = err
			return false, nil
		}
		last, lastErr = w, nil
		return cond(w), nil
	})
	if err != nil {
		t.Fatalf("window HLab of pid %d: %s: %v; last seen %+v (read error %v)", pid, what, err, last, lastErr)
	}
}

func shownActive(w *kwinWindow) bool { return w != nil && w.Active && !w.Minimized }

// testLUI01: the e2e GUI build of the tray, started in the Plasma Wayland
// session with the cloud running, shows its item, menu and window; the
// menu and Activate raise the window, stop and start the cloud and quit
// the tray.
func testLUI01(t *testing.T) {
	if d := os.Getenv("XDG_CURRENT_DESKTOP"); d != "" && !strings.Contains(strings.ToUpper(d), "KDE") {
		t.Skipf("desktop is %s; LUI-01 needs KDE Plasma", d)
	}
	conn := sessionBus(t)

	// A failed run must not leave the cloud stopped for the rows after it.
	t.Cleanup(func() {
		if s, err := cloudState(); err == nil && s == "running" {
			return
		}
		if r, err := runHlab(context.Background(), 10*time.Minute, "cloud", "start"); err != nil {
			t.Errorf("hlab cloud start after LUI-01: %v\n%s", err, r)
			return
		}
		if err := waitCloudState("running", 15*time.Minute); err != nil {
			t.Errorf("after LUI-01: %v", err)
		}
	})
	if err := waitCloudState("running", 2*time.Minute); err != nil {
		t.Fatalf("before LUI-01: %v", err)
	}

	exe := filepath.Join(harness.root, "bin", "hlab-tray-gui-e2e")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := traylaunch.Build(ctx, harness.root, exe); err != nil {
		t.Fatalf("build the e2e GUI tray: %v", err)
	}
	tr, err := traylaunch.Launch(exe, harness.tmp)
	if err != nil {
		t.Fatalf("start the e2e GUI tray: %v", err)
	}
	t.Cleanup(tr.Stop)
	pid := tr.PID()

	// The item registers with the watcher under the tray's PID.
	var it *sniItem
	err = waitFor(time.Minute, time.Second, func() (bool, error) {
		select {
		case <-tr.Done():
			return false, fmt.Errorf("the tray ended (%v); its log: %s", tr.Err(), tr.Log)
		default:
		}
		found, err := findItem(conn, pid)
		if err != nil {
			return false, nil
		}
		it = found
		return it != nil, nil
	})
	if err != nil {
		t.Fatalf("a StatusNotifierItem of pid %d: %v", pid, err)
	}
	if id, err := it.id(); err != nil || id != "HLab" {
		t.Errorf("item Id = %q (%v), want HLab", id, err)
	}

	running := waitView(t, it, 2*time.Minute, "tooltip HLab: …running, status line running, Open HLab, Stop cloud and Quit", func(v trayView) bool {
		return tipRunRe.MatchString(v.tooltip.Text) && runningRe.MatchString(v.status()) &&
			slices.Contains(v.labels, "Open HLab") && slices.Contains(v.labels, "Stop cloud") &&
			slices.Contains(v.labels, "Quit") && len(v.pixmap) > 0
	})
	if len(running.pixmap[0].Pix) == 0 || running.pixmap[0].W <= 0 || running.pixmap[0].H <= 0 {
		t.Errorf("icon pixmap is empty: %dx%d, %d bytes", running.pixmap[0].W, running.pixmap[0].H, len(running.pixmap[0].Pix))
	}

	// KWin lists the window; minimized, Activate brings it back active.
	waitWindow(t, conn, pid, time.Minute, "listed", func(w *kwinWindow) bool { return w != nil })

	// KWin maps the window to the shipped .desktop file (its icon and menu
	// entry): desktopFileName is that file's base name.
	if got, err := kwinDesktopFileName(conn, "HLab", pid); err != nil {
		t.Errorf("desktopFileName of the window: %v", err)
	} else if want := shippedDesktopName(t); got != want {
		t.Errorf("window desktopFileName = %q, want %q (the .desktop file in packaging/arch)", got, want)
	}
	if err := kwinChange(conn, "HLab", pid, "minimize"); err != nil {
		t.Fatal(err)
	}
	waitWindow(t, conn, pid, 20*time.Second, "minimized", func(w *kwinWindow) bool { return w != nil && w.Minimized })
	if err := it.activate(); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	waitWindow(t, conn, pid, 20*time.Second, "active and not minimized after Activate", shownActive)

	// Closed, the window is hidden; "Open HLab" brings it back active.
	if err := kwinChange(conn, "HLab", pid, "close"); err != nil {
		t.Fatal(err)
	}
	waitWindow(t, conn, pid, 20*time.Second, "no longer listed after close", func(w *kwinWindow) bool { return w == nil })
	if err := it.click("Open HLab"); err != nil {
		t.Fatalf("Open HLab: %v", err)
	}
	waitWindow(t, conn, pid, 20*time.Second, "listed and active after Open HLab", shownActive)

	// "Stop cloud" stops the cloud; tooltip, status line and icon follow.
	if err := it.click("Stop cloud"); err != nil {
		t.Fatalf("Stop cloud: %v", err)
	}
	if err := waitCloudState("stopped", 10*time.Minute); err != nil {
		t.Fatalf("after Stop cloud in the menu: %v", err)
	}
	waitView(t, it, time.Minute, "tooltip HLab: …stopped, status line stopped, a new icon and Start cloud", func(v trayView) bool {
		return tipStopRe.MatchString(v.tooltip.Text) && stoppedRe.MatchString(v.status()) &&
			len(v.pixmap) > 0 && !samePixmaps(v.pixmap, running.pixmap) &&
			slices.Contains(v.labels, "Start cloud")
	})

	// "Start cloud" starts it again.
	if err := it.click("Start cloud"); err != nil {
		t.Fatalf("Start cloud: %v", err)
	}
	if err := waitCloudState("running", 15*time.Minute); err != nil {
		t.Fatalf("after Start cloud in the menu: %v", err)
	}
	waitView(t, it, time.Minute, "Stop cloud", func(v trayView) bool {
		return slices.Contains(v.labels, "Stop cloud")
	})

	// "Quit" ends the process and the item leaves the watcher's list.
	if err := it.click("Quit"); err != nil {
		t.Fatalf("Quit: %v", err)
	}
	select {
	case <-tr.Done():
	case <-time.After(time.Minute):
		t.Fatalf("the tray did not end within a minute after Quit; its log: %s", tr.Log)
	}
	if err := waitFor(30*time.Second, time.Second, func() (bool, error) {
		on, err := it.listed()
		return err == nil && !on, nil
	}); err != nil {
		t.Errorf("the watcher still lists the item %s after Quit: %v", it.svc, err)
	}
}
