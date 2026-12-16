package cloud

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"

	"github.com/webcodingcat/hlab/internal/console"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/resources/servers"
)

// consoleHost is the name in the console URLs; the agent's DNS answers it
// with the appliance's forward to the console listener.
const consoleHost = "console.hetzner.internal"

// newConsole issues the console's certificate from the hlab CA, kept in
// memory only, and builds the console service on the platform's console.
func (c *Cloud) newConsole() error {
	certPEM, keyPEM, err := c.ca.Issue([]string{consoleHost})
	if err != nil {
		return fmt.Errorf("console certificate: %w", err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return fmt.Errorf("console certificate: %w", err)
	}
	cfg := console.Config{Host: consoleHost, Cert: cert}
	if pd, ok := c.plat.(platform.ConsoleDialer); ok {
		cfg.Dial = pd.DialConsole
	} else if pc, ok := c.plat.(platform.Console); ok {
		cfg.Open = pc.OpenConsole
	} else {
		slog.Warn("the platform has no console; request_console is not available")
		return nil
	}
	c.console = console.New(cfg)
	return nil
}

// serveConsole serves the console on its transit address.
func (c *Cloud) serveConsole() error {
	if c.console == nil {
		return nil
	}
	ln, err := net.Listen("tcp4", c.uplink.ConsoleListen.String())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", c.uplink.ConsoleListen, err)
	}
	go func(s *console.Service) {
		if err := s.Serve(ln); err != nil {
			slog.Error("server ended", "server", "console", "err", err)
		}
	}(c.console)
	slog.Info("console listening", "addr", c.uplink.ConsoleListen.String())
	return nil
}

// closeConsole ends the console listener and every open console.
func (c *Cloud) closeConsole() {
	if c.console == nil {
		return
	}
	if err := c.console.Close(); err != nil {
		slog.Warn("close the console", "err", err)
	}
	c.console = nil
}

// consoleOf returns s as the servers' Console, a nil interface without one.
func consoleOf(s *console.Service) servers.Console {
	if s == nil {
		return nil
	}
	return s
}
