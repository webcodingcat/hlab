package console

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/webcodingcat/hlab/internal/ca"
	"github.com/webcodingcat/hlab/internal/platform"
)

const consoleHost = "console.hetzner.internal"

// serviceEnv runs a Service on a loopback listener with a certificate of a
// test CA and fake consoles per VM.
type serviceEnv struct {
	svc   *Service
	clk   *fakeClock
	addr  string
	roots *x509.CertPool

	mu      sync.Mutex
	screens map[string]platform.Frame
	opened  map[string][]*fakeConn
}

func newServiceEnv(t *testing.T, opts ...func(*Config)) *serviceEnv {
	t.Helper()
	authority, err := ca.Open(t.TempDir(), "hlab test CA", nil)
	if err != nil {
		t.Fatalf("open CA: %v", err)
	}
	certPEM, keyPEM, err := authority.Issue([]string{consoleHost})
	if err != nil {
		t.Fatalf("issue certificate: %v", err)
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatalf("key pair: %v", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(authority.Certificate()) {
		t.Fatalf("CA certificate not loaded")
	}

	e := &serviceEnv{
		clk:   newFakeClock(),
		roots: roots,
		screens: map[string]platform.Frame{
			"vm-1": solidFrame(16, 8, red565),
			"vm-2": solidFrame(16, 8, green565),
			"vm-7": patternFrame(16, 8),
		},
		opened: map[string][]*fakeConn{},
	}
	cfg := Config{
		Host: consoleHost,
		Cert: cert,
		Open: func(_ context.Context, vm string) (platform.ConsoleConn, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			f, ok := e.screens[vm]
			if !ok {
				f = solidFrame(16, 8, gray565)
			}
			c := newFakeConn(f)
			e.opened[vm] = append(e.opened[vm], c)
			return c, nil
		},
		Clock:   e.clk,
		Session: SessionOptions{Interval: 10 * time.Millisecond},
	}
	for _, o := range opts {
		o(&cfg)
	}
	e.svc = New(cfg)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	e.addr = ln.Addr().String()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = e.svc.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = e.svc.Close()
		select {
		case <-done:
		case <-time.After(stepTimeout):
			t.Errorf("Serve did not return after Close")
		}
	})
	return e
}

// conn returns the last console opened for vm.
func (e *serviceEnv) conn(t *testing.T, vm string) *fakeConn {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.opened[vm]) == 0 {
		t.Fatalf("no console opened for %s", vm)
	}
	return e.opened[vm][len(e.opened[vm])-1]
}

func (e *serviceEnv) openCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, cs := range e.opened {
		n += len(cs)
	}
	return n
}

// dial opens the WebSocket of wssURL over TLS that trusts only the test CA;
// the host name of the URL is kept for TLS, the TCP connection goes to the
// listener.
func (e *serviceEnv) dial(t *testing.T, wssURL string) (net.Conn, *http.Response, error) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: e.roots},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, e.addr)
		},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), stepTimeout)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, wssURL, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return nil, resp, err
	}
	conn := websocket.NetConn(context.Background(), ws, websocket.MessageBinary)
	t.Cleanup(func() { _ = conn.Close() })
	return conn, resp, nil
}

// login dials wssURL and logs in to the RFB session.
func (e *serviceEnv) login(t *testing.T, wssURL, password string) *rfbClient {
	t.Helper()
	conn, _, err := e.dial(t, wssURL)
	if err != nil {
		t.Fatalf("dial %s: %v", wssURL, err)
	}
	c := newRFBClient(t, conn)
	c.login(password)
	c.setPixelFormat(noVNCFormat)
	c.setEncodings(encRaw, encDesktopSize)
	return c
}

func (e *serviceEnv) issue(t *testing.T, serverID int64, vm string) (string, string) {
	t.Helper()
	wssURL, password, err := e.svc.Issue(serverID, vm)
	if err != nil {
		t.Fatalf("Issue(%d, %s): %v", serverID, vm, err)
	}
	return wssURL, password
}

// dialedPeer is the hypervisor's side of a dialed console connection: it
// records what arrives and notices when the service closes its end.
type dialedPeer struct {
	conn   net.Conn
	mu     sync.Mutex
	got    []byte
	closed chan struct{}
}

func newDialedPeer(t *testing.T, conn net.Conn) *dialedPeer {
	p := &dialedPeer{conn: conn, closed: make(chan struct{})}
	go func() {
		defer close(p.closed)
		buf := make([]byte, 4096)
		for {
			n, err := conn.Read(buf)
			p.mu.Lock()
			p.got = append(p.got, buf[:n]...)
			p.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return p
}

func (p *dialedPeer) received() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]byte(nil), p.got...)
}

func (p *dialedPeer) isClosed() bool {
	select {
	case <-p.closed:
		return true
	default:
		return false
	}
}

// send writes b in the background, as the hypervisor does whether or not
// anyone reads yet; the error arrives on the channel.
func (p *dialedPeer) send(b []byte) <-chan error {
	errc := make(chan error, 1)
	go func() {
		_ = p.conn.SetWriteDeadline(time.Now().Add(stepTimeout))
		_, err := p.conn.Write(b)
		errc <- err
	}()
	return errc
}

func waitSent(t *testing.T, errc <-chan error) {
	t.Helper()
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("dialed side write: %v", err)
		}
	case <-time.After(stepTimeout):
		t.Fatalf("dialed side write did not finish")
	}
}

// rfbGreeting is the ProtocolVersion an RFB server sends first.
var rfbGreeting = []byte("RFB 003.008\n")

// dialFake is a Config.Dial on net.Pipe: every dial of a VM in down fails
// with InvalidState; any other dial gives one end of a pipe whose other
// end writes the RFB greeting at once, and the password "Ab3dEf7h".
type dialFake struct {
	t      *testing.T
	mu     sync.Mutex
	down   map[string]bool
	peers  map[string][]*dialedPeer
	greets []<-chan error
}

func newDialFake(t *testing.T, down ...string) *dialFake {
	d := &dialFake{t: t, down: map[string]bool{}, peers: map[string][]*dialedPeer{}}
	for _, vm := range down {
		d.down[vm] = true
	}
	return d
}

func (d *dialFake) dial(_ context.Context, vm string) (net.Conn, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down[vm] {
		return nil, "", &platform.Error{Kind: platform.InvalidState, Op: "DialConsole"}
	}
	ours, theirs := net.Pipe()
	p := newDialedPeer(d.t, theirs)
	d.peers[vm] = append(d.peers[vm], p)
	d.greets = append(d.greets, p.send(rfbGreeting))
	return ours, "Ab3dEf7h", nil
}

func (d *dialFake) withDial(c *Config) { c.Dial = d.dial }

// peer returns the last dialed connection of vm.
func (d *dialFake) peer(t *testing.T, vm string) *dialedPeer {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.peers[vm]) == 0 {
		t.Fatalf("no console dialed for %s", vm)
	}
	return d.peers[vm][len(d.peers[vm])-1]
}

func waitPeerClosed(t *testing.T, p *dialedPeer, what string) {
	t.Helper()
	select {
	case <-p.closed:
	case <-time.After(stepTimeout):
		t.Fatalf("%s: dialed connection still open", what)
	}
}

func TestService(t *testing.T) {
	t.Run("CON-01/connect", func(t *testing.T) {
		e := newServiceEnv(t)
		wssURL, password := e.issue(t, 7, "vm-7")
		urlRE := regexp.MustCompile(`^wss://console\.hetzner\.internal/\?server_id=7&token=[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
		if !urlRE.MatchString(wssURL) {
			t.Errorf("wss_url %q, want wss://console.hetzner.internal/?server_id=7&token=<uuid>", wssURL)
		}
		if !regexp.MustCompile(`^[A-Za-z0-9]{32}$`).MatchString(password) {
			t.Errorf("password %q, want 32 letters and digits", password)
		}

		c := e.login(t, wssURL, password)
		c.waitScreen(e.screens["vm-7"], false, nil)

		// The token's minute passes; the open connection keeps working.
		e.clk.Advance(2 * time.Minute)
		src := e.conn(t, "vm-7")
		c.key(true, 'a')
		eventually(t, "the key at the server's console", func() bool {
			return string(src.scancodes()) == string([]byte{0x1E})
		})
		next := solidFrame(16, 8, white565)
		src.setScreen(next, true)
		c.waitScreen(next, true, nil)
	})

	t.Run("CON-01/close_server", func(t *testing.T) {
		e := newServiceEnv(t)
		url1, pw1 := e.issue(t, 1, "vm-1")
		url2, pw2 := e.issue(t, 2, "vm-2")
		c1 := e.login(t, url1, pw1)
		c2 := e.login(t, url2, pw2)
		c1.waitScreen(e.screens["vm-1"], false, nil)
		c2.waitScreen(e.screens["vm-2"], false, nil)

		e.svc.CloseServer(1)
		c1.expectClosed()

		next := solidFrame(16, 8, white565)
		e.conn(t, "vm-2").setScreen(next, true)
		c2.waitScreen(next, true, nil)
	})

	t.Run("CON-02/token", func(t *testing.T) {
		withQuery := func(t *testing.T, raw, key, value string) string {
			t.Helper()
			u, err := url.Parse(raw)
			if err != nil {
				t.Fatalf("parse %q: %v", raw, err)
			}
			q := u.Query()
			q.Set(key, value)
			u.RawQuery = q.Encode()
			return u.String()
		}
		cases := []struct {
			name string
			url  func(t *testing.T, e *serviceEnv) string
		}{
			{name: "unknown", url: func(t *testing.T, e *serviceEnv) string {
				u, _ := e.issue(t, 3, "vm-3")
				return withQuery(t, u, "token", "0b5c7e2a-3f41-4d8e-9a6b-1c2d3e4f5a6b")
			}},
			{name: "expired", url: func(t *testing.T, e *serviceEnv) string {
				u, _ := e.issue(t, 4, "vm-4")
				e.clk.Advance(61 * time.Second)
				return u
			}},
			{name: "other_server", url: func(t *testing.T, e *serviceEnv) string {
				u, _ := e.issue(t, 5, "vm-5")
				e.issue(t, 6, "vm-6")
				return withQuery(t, u, "server_id", strconv.Itoa(6))
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				e := newServiceEnv(t)
				_, resp, err := e.dial(t, tc.url(t, e))
				if err == nil {
					t.Fatalf("WebSocket opened, want 403 before the upgrade")
				}
				if resp == nil {
					t.Fatalf("no HTTP response: %v", err)
				}
				if resp.StatusCode != http.StatusForbidden {
					t.Errorf("status %d, want 403", resp.StatusCode)
				}
				if n := e.openCount(); n != 0 {
					t.Errorf("%d consoles opened for a refused token", n)
				}
			})
		}
	})

	t.Run("LHOST_08_Relay", func(t *testing.T) {
		d := newDialFake(t)
		e := newServiceEnv(t, d.withDial)
		wssURL, password := e.issue(t, 8, "vm-8")
		if password != "Ab3dEf7h" {
			t.Errorf("password %q, want the dial's %q", password, "Ab3dEf7h")
		}
		peer := d.peer(t, "vm-8")

		conn, _, err := e.dial(t, wssURL)
		if err != nil {
			t.Fatalf("dial %s: %v", wssURL, err)
		}
		c := newRFBClient(t, conn)
		if got := c.read(len(rfbGreeting)); !bytes.Equal(got, rfbGreeting) {
			t.Fatalf("first bytes %q, want the greeting written before the connection %q", got, rfbGreeting)
		}
		for _, errc := range d.greets {
			waitSent(t, errc)
		}

		after := []byte{0x01, 0x00, 0xff, 0x7f, 'a', 'b'}
		waitSent(t, peer.send(after))
		if got := c.read(len(after)); !bytes.Equal(got, after) {
			t.Errorf("client got %x, want %x", got, after)
		}
		fromClient := []byte{0x00, 0x01, 0x02, 0xfe, 0xff, 0x10}
		c.write(fromClient)
		eventually(t, "the client's bytes at the dialed side", func() bool {
			return bytes.Equal(peer.received(), fromClient)
		})

		// The token's minute passes; the open relay keeps working.
		e.clk.Advance(2 * time.Minute)
		e.clk.fire()
		later := []byte("later")
		waitSent(t, peer.send(later))
		if got := c.read(len(later)); !bytes.Equal(got, later) {
			t.Errorf("client got %q after the token's minute, want %q", got, later)
		}
		c.write([]byte{0x42})
		want := append(append([]byte(nil), fromClient...), 0x42)
		eventually(t, "the client's byte after the token's minute", func() bool {
			return bytes.Equal(peer.received(), want)
		})
		if peer.isClosed() {
			t.Fatalf("dialed connection closed after the token's minute")
		}

		e.svc.CloseServer(8)
		c.expectClosed()
		waitPeerClosed(t, peer, "CloseServer")
	})

	t.Run("LHOST_08_Unused", func(t *testing.T) {
		cases := []struct {
			name  string
			check func(t *testing.T, e *serviceEnv, d *dialFake)
		}{
			{name: "expired", check: func(t *testing.T, e *serviceEnv, d *dialFake) {
				e.issue(t, 9, "vm-9")
				peer := d.peer(t, "vm-9")
				e.clk.Advance(61 * time.Second)
				eventually(t, "the unused dialed connection closed at token expiry", func() bool {
					e.clk.fire()
					return peer.isClosed()
				})
			}},
			{name: "close_server", check: func(t *testing.T, e *serviceEnv, d *dialFake) {
				e.issue(t, 10, "vm-10")
				peer := d.peer(t, "vm-10")
				e.svc.CloseServer(10)
				waitPeerClosed(t, peer, "CloseServer")
			}},
			{name: "invalid_state", check: func(t *testing.T, e *serviceEnv, _ *dialFake) {
				wssURL, password := e.issue(t, 11, "vm-off")
				if !regexp.MustCompile(`^wss://console\.hetzner\.internal/\?server_id=11&token=`).MatchString(wssURL) {
					t.Errorf("wss_url %q, want a console URL of server 11", wssURL)
				}
				if !regexp.MustCompile(`^[A-Za-z0-9]{8}$`).MatchString(password) {
					t.Errorf("password %q, want 8 letters and digits", password)
				}
				conn, _, err := e.dial(t, wssURL)
				if err != nil {
					t.Fatalf("dial %s: %v", wssURL, err)
				}
				if err := conn.SetReadDeadline(time.Now().Add(stepTimeout)); err != nil {
					t.Fatalf("set read deadline: %v", err)
				}
				_, err = io.Copy(io.Discard, conn)
				var ce websocket.CloseError
				if !errors.As(err, &ce) {
					t.Fatalf("connection ended with %v, want a close with \"console unavailable\"", err)
				}
				if ce.Reason != "console unavailable" {
					t.Errorf("close reason %q, want %q", ce.Reason, "console unavailable")
				}
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				d := newDialFake(t, "vm-off")
				e := newServiceEnv(t, d.withDial)
				tc.check(t, e, d)
			})
		}
	})
}
