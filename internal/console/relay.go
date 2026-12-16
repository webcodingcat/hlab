package console

import (
	"context"
	"io"
	"net"
)

// relay copies bytes between the client's WebSocket and the hypervisor's
// RFB connection in both directions, without parsing them, until either
// side ends or ctx is done; it closes both.
func relay(ctx context.Context, client, dialed net.Conn) {
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(dialed, client); done <- struct{}{} }()
	go func() { _, _ = io.Copy(client, dialed); done <- struct{}{} }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	_ = client.Close()
	_ = dialed.Close()
	<-done
	<-done
}
