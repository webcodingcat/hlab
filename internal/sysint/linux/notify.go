//go:build linux

package linux

import (
	"net"
	"os"
)

// notify sends one sd_notify message to $NOTIFY_SOCKET; without the
// variable it does nothing.
func notify(msg string) error {
	addr := os.Getenv("NOTIFY_SOCKET")
	if addr == "" {
		return nil
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: addr, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	_, err = c.Write([]byte(msg))
	return err
}

const (
	notifyReady    = "READY=1"
	notifyStopping = "STOPPING=1"
	notifyExtend   = "EXTEND_TIMEOUT_USEC=60000000"
)
