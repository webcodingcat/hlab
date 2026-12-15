//go:build linux

package linux

import (
	"context"
	"net"

	"github.com/webcodingcat/hlab/internal/profile"
)

// DialManagement connects to the management socket of the current profile.
func DialManagement(ctx context.Context) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", profile.Current().Socket)
}
