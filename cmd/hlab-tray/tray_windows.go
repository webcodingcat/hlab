package main

import (
	"embed"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/webcodingcat/hlab/internal/bridge"
)

//go:embed icons/*.ico
var iconFiles embed.FS

// refresh shows the model's tooltip, menu and, when it changed, icon.
func (t *trayUI) refresh(m bridge.TrayModel, iconChanged bool) {
	if iconChanged {
		if icon, err := iconFiles.ReadFile("icons/" + m.Icon + ".ico"); err == nil {
			t.systray.SetIcon(icon)
		}
	}
	t.systray.SetTooltip(m.Tooltip)
	t.menu.Update()
}

// raise prepares window to come to the front; Windows needs nothing.
func raise(*application.WebviewWindow) {}
