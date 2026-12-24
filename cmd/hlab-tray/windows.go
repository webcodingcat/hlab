package main

import (
	"net/url"
	"strconv"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// consoleKey names the console window of one server.
type consoleKey struct {
	project string
	id      int64
}

// Windows opens the tray's further windows: the server consoles. It keeps
// its own window map, because Close is asynchronous and GetByName returns
// the first match (E24).
type Windows struct {
	mu      sync.Mutex
	app     *application.App
	windows map[consoleKey]*application.WebviewWindow
	opened  map[consoleKey]openWindow
}

// openWindow is what the tray knows of an open console window.
type openWindow struct{ title, url string }

// consoleWindows is the window service of this process.
var consoleWindows = &Windows{}

// clipboardText reads the clipboard's text. The e2e server build replaces
// it, because Wails' clipboard does nothing in server mode.
var clipboardText = func() (string, bool) {
	consoleWindows.mu.Lock()
	app := consoleWindows.app
	consoleWindows.mu.Unlock()
	return app.Clipboard.Text()
}

// ClipboardText returns the text on the clipboard, "" when it holds none
// (on Linux also when the read fails). The console window reads it here
// because the web view's own clipboard read is denied on Linux and asks on
// Windows.
func (w *Windows) ClipboardText() (string, error) {
	text, _ := clipboardText()
	return text, nil
}

// TrayNotice returns the notice for the main window, "" when the desktop
// shows the tray icon. It waits until the check at start has ended (at most
// about 5 s after start); always "" on Windows and in the e2e server build.
func (w *Windows) TrayNotice() string {
	return trayHostNotice()
}

// setApp gives the service the application it creates windows in.
func (w *Windows) setApp(app *application.App) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.app = app
}

// OpenConsole creates the window "Console: <name>" at
// /#/server-console/<project>/<id>, or shows, restores and focuses the
// open one of that server.
func (w *Windows) OpenConsole(project string, id int64, name string) error {
	key := consoleKey{project, id}
	w.mu.Lock()
	win := w.windows[key]
	if win == nil {
		ids := strconv.FormatInt(id, 10)
		info := openWindow{
			title: "Console: " + name,
			url:   "/#/server-console/" + url.PathEscape(project) + "/" + ids,
		}
		win = w.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:   "console-" + project + "-" + ids,
			Title:  info.title,
			URL:    info.url,
			Width:  1100,
			Height: 800,
		})
		created := win
		win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.windows[key] == created {
				delete(w.windows, key)
				delete(w.opened, key)
			}
		})
		if w.windows == nil {
			w.windows = map[consoleKey]*application.WebviewWindow{}
			w.opened = map[consoleKey]openWindow{}
		}
		w.windows[key] = win
		w.opened[key] = info
	}
	w.mu.Unlock()
	win.Show()
	win.Restore()
	win.Focus()
	return nil
}

// closeAll closes every open console window.
func (w *Windows) closeAll() {
	w.mu.Lock()
	open := make([]*application.WebviewWindow, 0, len(w.windows))
	for k, win := range w.windows {
		open = append(open, win)
		delete(w.windows, k)
		delete(w.opened, k)
	}
	w.mu.Unlock()
	for _, win := range open {
		win.Close()
	}
}
