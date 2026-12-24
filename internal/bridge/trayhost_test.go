package bridge_test

import (
	"testing"

	"github.com/webcodingcat/hlab/internal/bridge"
)

func TestTrayHost(t *testing.T) {
	t.Run("DUI_05", func(t *testing.T) {
		full := bridge.TrayHost{SessionBus: true, Watcher: true, HostRegistered: true}
		noWatcher := bridge.TrayHost{SessionBus: true}
		noHost := bridge.TrayHost{SessionBus: true, Watcher: true}
		noBus := bridge.TrayHost{}

		cases := []struct {
			name    string
			host    bridge.TrayHost
			desktop string
			want    string
		}{
			{"kde_present", full, "KDE", ""},
			{"gnome_no_watcher", noWatcher, "GNOME", bridge.NoticeGNOME},
			{"ubuntu_gnome_no_watcher", noWatcher, "ubuntu:GNOME", bridge.NoticeGNOME},
			{"mate_no_watcher", noWatcher, "MATE", bridge.NoticeMATE},
			{"mate_gnome_no_watcher", noWatcher, "MATE:GNOME", bridge.NoticeMATE},
			{"xfce_no_watcher", noWatcher, "XFCE", bridge.NoticeOther},
			{"cinnamon_no_watcher", noWatcher, "X-Cinnamon", bridge.NoticeOther},
			{"empty_desktop_no_watcher", noWatcher, "", bridge.NoticeOther},
			{"cinnamon_watcher_without_host", noHost, "X-Cinnamon", bridge.NoticeOther},
			{"gnome_no_session_bus", noBus, "GNOME", bridge.NoticeGNOME},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				if got := bridge.TrayNotice(c.host, c.desktop); got != c.want {
					t.Errorf("TrayNotice(%+v, %q) = %q, want %q", c.host, c.desktop, got, c.want)
				}
				if got, want := c.host.Present(), c.want == ""; got != want {
					t.Errorf("%+v.Present() = %v, want %v", c.host, got, want)
				}
			})
		}
	})
}
