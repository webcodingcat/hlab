package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"github.com/webcodingcat/hlab/tools/tmscreen/screen"
)

// tray runs the steps icon, menu, window and console in order; the first failed step is recorded and ends the
// run (the later steps need its result).
type tray struct {
	q       *qmp
	desktop string
	out     string
	last    image.Image // the last screenshot taken
	before  image.Image // the screen before the menu opened
}

// wait polls until ok is true within d and keeps the last screenshot.
func (t *tray) wait(d time.Duration, what string, ok func(image.Image) bool) (image.Image, error) {
	img, found, err := t.q.waitFor(d, ok)
	if err != nil {
		return nil, err
	}
	t.last = img
	if !found {
		return img, fmt.Errorf("%s not seen within %s", what, d)
	}
	return img, nil
}

// step runs fn, saves its picture as <name>.png and records the line of the step.
func (t *tray) step(name string, fn func() (image.Image, error)) (bool, error) {
	img, err := fn()
	if img != nil {
		if e := writePNG(filepath.Join(t.out, name+".png"), img); e != nil {
			return false, e
		}
	}
	if e := record(t.out, name, err); e != nil {
		return false, e
	}
	return err == nil, nil
}

// crop is the part r of img.
func crop(img image.Image, r image.Rectangle) image.Image {
	return img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(r)
}

func (t *tray) icon() (image.Image, error) {
	if t.desktop == "cinnamon" {
		// Cinnamon's notice "Check your video drivers" (software rendering) shows at every login (E203)
		if err := t.q.click(1237, 35, "left"); err != nil {
			return nil, err
		}
	}
	// The tray opens its window a few seconds after its start. alt-f4 closes the window that has the focus,
	// which after a reboot none has (Xfce would ask to log out), so the window is clicked first.
	img, found, err := t.q.waitFor(30*time.Second, func(img image.Image) bool { _, ok := screen.FindLogo(img); return ok })
	if err != nil {
		return nil, err
	}
	if logo, ok := screen.FindLogo(img); found && ok {
		if err := t.q.click(logo.X+300, logo.Y+12, "left"); err != nil {
			return nil, err
		}
		if err := t.q.key("alt-f4"); err != nil {
			return nil, err
		}
		if _, err := t.wait(20*time.Second, "window closed", func(img image.Image) bool { _, ok := screen.FindLogo(img); return !ok }); err != nil {
			return nil, err
		}
	}
	reason := "no tray icon"
	img, err = t.wait(60*time.Second, "tray icon", func(img image.Image) bool {
		r, err := screen.FindIcon(img)
		if err != nil {
			reason = err.Error()
			return false
		}
		s, err := screen.ReadIconState(img, r)
		if err != nil {
			reason = err.Error()
			return false
		}
		reason = "tray icon is " + string(s)
		return s == screen.IconRunning
	})
	if err != nil && img != nil {
		err = fmt.Errorf("%s (%w)", reason, err)
	}
	return img, err
}

func (t *tray) menu() (image.Image, error) {
	before, err := t.q.screenshot()
	if err != nil {
		return nil, err
	}
	t.before = before
	r, err := screen.FindIcon(before)
	if err != nil {
		return nil, err
	}
	x, y := r.Center()
	button := "right"
	if t.desktop == "gnome" {
		button = "left"
	}
	if err := t.q.click(x, y, button); err != nil {
		return nil, err
	}
	return t.wait(20*time.Second, "menu (more than 3000 changed pixels)", func(img image.Image) bool {
		return screen.Changed(before, img) > 3000
	})
}

// window opens the main window by activating the icon, not by the menu: the item a menu highlights when it
// opens is not stable (GNOME once highlighted "Stop cloud", so down and return chose "Quit"). The menu is closed
// first; then a click on the icon (a double click on GNOME, where a single click opens the menu) asks the tray
// to show its window, and neither "Stop cloud" nor "Quit" can be reached.
func (t *tray) window() (image.Image, error) {
	if err := t.q.key("esc"); err != nil {
		return nil, err
	}
	closed, err := t.wait(10*time.Second, "menu closed", func(img image.Image) bool {
		return screen.Changed(t.before, img) < 3000
	})
	if err != nil {
		return closed, err
	}
	r, err := screen.FindIcon(closed)
	if err != nil {
		return closed, err
	}
	x, y := r.Center()
	if t.desktop == "gnome" {
		err = t.q.doubleClick(x, y)
	} else {
		err = t.q.click(x, y, "left")
	}
	if err != nil {
		return nil, err
	}
	return t.wait(30*time.Second, "main window", func(img image.Image) bool {
		_, ok := screen.FindLogo(img)
		return ok
	})
}

func (t *tray) console() (image.Image, error) {
	logo, ok := screen.FindLogo(t.last)
	if !ok {
		return nil, fmt.Errorf("no main window")
	}
	// the right edge is read on the project page; with the sidebar of the project page its component ends at the sidebar
	right, ok := screen.WindowRight(t.last, logo)
	if !ok {
		return nil, fmt.Errorf("right edge of the window not found")
	}
	// the row menu closes when the pointer leaves it: no pointer move for the screenshots of this step
	t.q.still = true
	defer func() { t.q.still = false }()
	if err := t.q.click(logo.X+71, logo.Y+185, "left"); err != nil {
		return nil, err
	}
	list, err := t.wait(30*time.Second, "Create server button", screen.HasCreateButton)
	if err != nil {
		return list, err
	}
	if err := t.q.click(right-52, logo.Y+268, "left"); err != nil {
		return list, err
	}
	// the menu is the change right of the row actions; a tooltip elsewhere is not
	area := image.Rect(right-220, logo.Y+275, right-10, logo.Y+520)
	menu, err := t.wait(10*time.Second, "row actions", func(i image.Image) bool {
		return screen.Changed(crop(list, area), crop(i, area)) > 800
	})
	if err != nil {
		return menu, err
	}
	if err := t.q.click(right-197, logo.Y+487, "left"); err != nil {
		return menu, err
	}
	var state screen.ConsoleState
	img, err := t.wait(60*time.Second, "connected or disconnected console", func(i image.Image) bool {
		state, _ = screen.ReadConsole(i)
		return state == screen.ConsoleConnected || state == screen.ConsoleDisconnected
	})
	if err == nil && state == screen.ConsoleDisconnected {
		err = fmt.Errorf("the console shows Disconnected")
	}
	return img, err
}

// runTray runs the tray steps of one desktop. A failed step is recorded and returned as ok false; err is for
// problems of the run itself.
func runTray(sock, desktop, out string) (bool, error) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return false, err
	}
	q, err := dial(sock)
	if err != nil {
		return false, record(out, "icon", err)
	}
	defer q.close()
	t := &tray{q: q, desktop: desktop, out: out}
	for _, s := range []struct {
		name string
		fn   func() (image.Image, error)
	}{{"icon", t.icon}, {"menu", t.menu}, {"window", t.window}, {"console", t.console}} {
		if ok, err := t.step(s.name, s.fn); !ok {
			return false, err
		}
	}
	return true, nil
}
