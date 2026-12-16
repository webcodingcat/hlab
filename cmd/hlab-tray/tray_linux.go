package main

import (
	"embed"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/webcodingcat/hlab/internal/bridge"
)

//go:embed icons/*.png
var iconFiles embed.FS

// refresh shows the model's tooltip, menu and icon. Plasma re-reads the
// tooltip with the icon, and the menu only when it is handed over again,
// so all three are set on every change, the tooltip first.
func (t *trayUI) refresh(m bridge.TrayModel, _ bool) {
	t.systray.SetTooltip(m.Tooltip)
	t.systray.SetMenu(t.menu)
	if icon, err := iconFiles.ReadFile("icons/" + m.Icon + ".png"); err == nil {
		t.systray.SetIcon(icon)
	}
}

// raise hides a window that is visible but not focused, so that KWin's
// focus stealing prevention lets the following Show bring it to the front.
func raise(w *application.WebviewWindow) {
	if w.IsVisible() && !w.IsFocused() {
		w.Hide()
	}
}
