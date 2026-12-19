package main

import (
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/webcodingcat/hlab/internal/bridge"
)

const (
	watcherName     = "org.kde.StatusNotifierWatcher"
	trayRetryEvery  = 250 * time.Millisecond
	trayRetryWithin = 5 * time.Second
)

// trayProbe asks the session bus once; the e2e server build replaces it.
var trayProbe = probeTrayHost

var (
	trayDone   = make(chan struct{})
	trayResult string
	trayOnce   sync.Once
)

func probeTrayHost() bridge.TrayHost {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return bridge.TrayHost{}
	}
	defer func() { _ = conn.Close() }()
	h := bridge.TrayHost{SessionBus: true}
	var owner string
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, watcherName).Store(&owner); err != nil || owner == "" {
		return h
	}
	h.Watcher = true
	v, err := conn.Object(watcherName, "/StatusNotifierWatcher").
		GetProperty(watcherName + ".IsStatusNotifierHostRegistered")
	if err == nil {
		h.HostRegistered, _ = v.Value().(bool)
	}
	return h
}

func finishTrayCheck(h bridge.TrayHost) {
	trayOnce.Do(func() {
		trayResult = bridge.TrayNotice(h, os.Getenv("XDG_CURRENT_DESKTOP"))
		close(trayDone)
	})
}

// startTrayHostCheck probes the session bus and reports whether there is
// one. Without a watcher and host it retries in the background every 250 ms
// until they are present or 5 s have passed.
func startTrayHostCheck() (sessionBus bool) {
	h := trayProbe()
	if !h.SessionBus || h.Present() {
		finishTrayCheck(h)
		return h.SessionBus
	}
	go func() {
		deadline := time.Now().Add(trayRetryWithin)
		for !h.Present() && time.Now().Before(deadline) {
			time.Sleep(trayRetryEvery)
			if n := trayProbe(); n.SessionBus {
				h = n
			}
		}
		finishTrayCheck(h)
	}()
	return true
}

// trayHostNotice waits for the check and returns its notice.
func trayHostNotice() string {
	<-trayDone
	return trayResult
}
