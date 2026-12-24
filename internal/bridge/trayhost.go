package bridge

import "strings"

// TrayHost is what the session bus says about a place for tray icons.
type TrayHost struct {
	SessionBus     bool // a session bus answered
	Watcher        bool // org.kde.StatusNotifierWatcher has an owner
	HostRegistered bool // the watcher's IsStatusNotifierHostRegistered is true
}

// Present reports whether the desktop shows tray icons: all three are true.
func (h TrayHost) Present() bool {
	return h.SessionBus && h.Watcher && h.HostRegistered
}

// Notices of a desktop without a place for tray icons.
const (
	NoticeGNOME = "Your desktop shows no tray icon. Install the AppIndicator extension (package gnome-shell-extension-appindicator) to get one, log in again and turn it on in Extensions."
	NoticeMATE  = "Your desktop shows no tray icon. Install the XApp status applet (packages xapp-sn-watcher and mate-xapp-status-applet) to get one and add it to the panel."
	NoticeOther = "Your desktop shows no tray icon. Install a tray that shows StatusNotifierItem icons to get one."
)

// TrayNotice returns the notice the window shows on top, "" when h is
// present. currentDesktop is XDG_CURRENT_DESKTOP: a colon-separated list,
// compared by element, case-insensitive; MATE wins over GNOME ("MATE:GNOME"),
// GNOME also matches "ubuntu:GNOME".
func TrayNotice(h TrayHost, currentDesktop string) string {
	if h.Present() {
		return ""
	}
	var gnome bool
	for _, d := range strings.Split(currentDesktop, ":") {
		switch {
		case strings.EqualFold(d, "MATE"):
			return NoticeMATE
		case strings.EqualFold(d, "GNOME"):
			gnome = true
		}
	}
	if gnome {
		return NoticeGNOME
	}
	return NoticeOther
}
