package main

// startTrayHostCheck: Windows always has a place for the tray icon.
func startTrayHostCheck() (sessionBus bool) { return true }

// trayHostNotice is always empty on Windows.
func trayHostNotice() string { return "" }
