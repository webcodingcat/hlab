//go:build linux

// Package qmp is a small client of the QEMU Machine Protocol on a Unix socket.
//
// One reader goroutine demultiplexes the stream: replies go to the Execute
// call with the same id, events go to the waiters registered with Watch.
//
// Event order pitfalls, seen with QEMU 11.1:
//   - RESUME arrives before the reply of cont, so Watch before Execute.
//   - SHUTDOWN arrives before the reply of quit, and the socket may end
//     (EOF or ECONNRESET) right after; both end the connection with ErrClosed.
//   - There is no RUNNING event; query-status gives the state.
package qmp
