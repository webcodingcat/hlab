package cloud

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/appliance"
	"github.com/webcodingcat/hlab/internal/cloudstatus"
	"github.com/webcodingcat/hlab/internal/hostnet"
	"github.com/webcodingcat/hlab/internal/platform"
	"github.com/webcodingcat/hlab/internal/platform/platformtest"
	"github.com/webcodingcat/hlab/internal/sysint"
	"github.com/webcodingcat/hlab/internal/transit"
)

// The steps of a start up to the host network, in order; the downloads of
// a first start come between creating the network and setting up the host
// network.
const (
	stepCheck   = "checking the host"
	stepState   = "opening the state"
	stepNetwork = "creating the network"
	stepStartVM = "starting the appliance"
	stepHostNet = "setting up the host network"
)

// errHostNetUp is the failure of the fake host network's Up.
var errHostNetUp = errors.New("host network up failed (test)")

func TestStart(t *testing.T) {
	t.Run("LIFE_11", func(t *testing.T) {
		fx := newStartFixture(t)
		c := fx.cloud

		// A refused start lists the step it ended in.
		fx.net.setProblems([]hostnet.Problem{{Code: hostnet.ProblemRangeCollision, Message: "range in use (test)", Fatal: true}})
		if err := fx.start(t); err == nil {
			t.Fatal("Start with a fatal host problem = nil, want the refusal")
		}
		f := fx.status(t)
		if f.State != "refused" || !slices.Equal(f.Steps, []string{stepCheck}) {
			t.Errorf("status after the refused start: state %q, steps %q; want refused with [%q]", f.State, f.Steps, stepCheck)
		}

		// A first start downloads the appliance image; the status file
		// shows the download with its progress while it runs and lists the
		// steps of this start only.
		fx.net.setProblems(nil)
		fx.net.setUpErr(errHostNetUp)
		fx.img.hold()
		result := make(chan error, 1)
		go func() { result <- c.Start(context.Background(), nil) }()

		var seen [][]string
		var during cloudstatus.File
		waitUntil(t, "the running download in the status file", func() bool {
			f, ok := cloudstatus.Read(fx.statusPath)
			if !ok {
				return false
			}
			seen = append(seen, f.Steps)
			if f.Download == nil || f.Download.Done == 0 {
				return false
			}
			during = f
			return true
		})
		if during.State != sysint.StateStarting {
			t.Errorf("state during the download = %q, want %q", during.State, sysint.StateStarting)
		}
		d := during.Download
		if d.Name == "" || d.Done <= 0 || d.Done >= d.Total || d.Total != int64(len(fx.img.image)) {
			t.Errorf("download in the status file = %+v, want a name, 0 < done < total and total %d", *d, len(fx.img.image))
		}
		want := []string{stepCheck, stepState, stepNetwork}
		if len(during.Steps) < len(want) || !slices.Equal(during.Steps[:len(want)], want) {
			t.Errorf("steps during the download = %q, want them to begin with %q (this start only)", during.Steps, want)
		}
		if n := len(during.Steps); n == 0 || !strings.HasPrefix(during.Steps[n-1], "downloading ") {
			t.Errorf("steps during the download = %q, want the last one to be a \"downloading ...\" step", during.Steps)
		}
		fx.img.release()

		select {
		case err := <-result:
			if !errors.Is(err, errHostNetUp) {
				t.Errorf("Start = %v, want the host network's error", err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("Start still running 20 s after the download was released")
		}
		f = fx.status(t)
		if f.State != sysint.StateStopped || f.Error == "" {
			t.Errorf("status after the failed start: state %q, error %q; want %q with the error", f.State, f.Error, sysint.StateStopped)
		}
		checkStartSteps(t, "failed start", f.Steps, true)
		for _, s := range seen {
			if len(s) > len(f.Steps) || !slices.Equal(s, f.Steps[:len(s)]) {
				t.Errorf("steps %q seen during the start are no beginning of the final steps %q", s, f.Steps)
				break
			}
		}

		// A start that ends running keeps its steps.
		fx.net.setUpErr(errHostNetUp)
		c.startSteps = func(ctx context.Context, params []string) error {
			if err := c.start(ctx, params); !errors.Is(err, errHostNetUp) {
				return fmt.Errorf("start = %v, want the host network's error", err)
			}
			return nil // the remaining steps of a start succeed
		}
		t.Cleanup(func() {
			if c.st != nil {
				_ = c.st.Close()
			}
		})
		if err := fx.start(t); err != nil {
			t.Fatalf("Start ending running: %v", err)
		}
		f = fx.status(t)
		if f.State != sysint.StateRunning {
			t.Errorf("status after the start: state %q, want %q", f.State, sysint.StateRunning)
		}
		checkStartSteps(t, "running start", f.Steps, false)
	})
}

// checkStartSteps checks the steps of a start that ended after setting up
// the host network: each fixed step once and in order, a download only
// between creating the network and setting up the host network, required
// when download is true.
func checkStartSteps(t *testing.T, what string, steps []string, download bool) {
	t.Helper()
	var fixed []string
	downloads := 0
	for i, s := range steps {
		if strings.HasPrefix(s, "downloading ") {
			downloads++
			if !slices.Contains(steps[:i], stepNetwork) || slices.Contains(steps[:i], stepHostNet) {
				t.Errorf("%s: steps %q: %q outside creating the network and setting up the host network", what, steps, s)
			}
			continue
		}
		fixed = append(fixed, s)
	}
	want := []string{stepCheck, stepState, stepNetwork, stepStartVM, stepHostNet}
	if !slices.Equal(fixed, want) {
		t.Errorf("%s: steps %q, want %q in this order (downloads aside)", what, steps, want)
	}
	if download && downloads == 0 {
		t.Errorf("%s: steps %q name no download, want the appliance image's", what, steps)
	}
}

// startFixture is a cloud on a fake host: fake platform, fake host network,
// a catalog whose appliance image comes from a local server and no
// appliance packages.
type startFixture struct {
	cloud      *Cloud
	net        *startNet
	img        *heldImage
	statusPath string
}

func newStartFixture(t *testing.T) *startFixture {
	t.Helper()
	img := newHeldImage(t)
	config, state, data, programs := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(config, "settings.toml"), "[logging]\nlevel = \"info\"\n[storage]\ndata_folder = '"+data+"'\n")
	writeFile(t, filepath.Join(programs, appliance.AgentFile), "agent (test)")
	cat := startCatalog(t, img)
	fnet := &startNet{}
	var lv slog.LevelVar
	c := New(Deps{
		Paths: sysint.Paths{Config: config, State: state, Logs: t.TempDir(), CA: t.TempDir(), Catalog: cat, Programs: programs},
		Level: &lv,
		Host:  &startHost{net: fnet, plat: platformtest.NewFake()},
	})
	return &startFixture{cloud: c, net: fnet, img: img, statusPath: filepath.Join(state, statusFile)}
}

// start runs Start with a deadline of its own.
func (fx *startFixture) start(t *testing.T) error {
	t.Helper()
	result := make(chan error, 1)
	go func() { result <- fx.cloud.Start(context.Background(), nil) }()
	select {
	case err := <-result:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("Start still running after 20 s")
		return nil
	}
}

func (fx *startFixture) status(t *testing.T) cloudstatus.File {
	t.Helper()
	f, ok := cloudstatus.Read(fx.statusPath)
	if !ok {
		t.Fatalf("status file %s missing or unreadable", fx.statusPath)
	}
	return f
}

// startCatalog copies the shipped catalog with debian-13 served by img and
// an empty list of appliance packages.
func startCatalog(t *testing.T, img *heldImage) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(shippedCatalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(shippedCatalog, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, e.Name()), string(data))
	}
	writeFile(t, filepath.Join(dir, "appliance-debs.json"), `{"debs": []}`)

	data, err := os.ReadFile(filepath.Join(dir, "images.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("parse images.json: %v", err)
	}
	found := false
	for _, v := range doc["images"].([]any) {
		im := v.(map[string]any)
		if im["name"] != applianceImage {
			continue
		}
		im["_hlab"].(map[string]any)["source"] = map[string]any{
			"url":          img.srv.URL + "/img/" + heldImageFile,
			"checksum_url": img.srv.URL + "/img/SHA256SUMS",
			"format":       "raw",
		}
		found = true
	}
	if !found {
		t.Fatalf("images.json has no image %q", applianceImage)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "images.json"), string(out))
	return dir
}

const heldImageFile = "appliance-test.raw"

// heldImage serves a raw image of 1 MiB with its size and SHA256SUMS. While
// held, it sends half of the image, then trickles the rest in small pieces
// and keeps the last piece until release.
type heldImage struct {
	image []byte
	srv   *httptest.Server

	mu       sync.Mutex
	held     bool
	released chan struct{}
}

func newHeldImage(t *testing.T) *heldImage {
	t.Helper()
	h := &heldImage{image: bytes.Repeat([]byte{0x5A}, 1<<20), released: make(chan struct{})}
	sum := sha256.Sum256(h.image)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /img/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%s *%s\n", hex.EncodeToString(sum[:]), heldImageFile)
	})
	mux.HandleFunc("GET /img/"+heldImageFile, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(h.image)))
		h.mu.Lock()
		held, released := h.held, h.released
		h.mu.Unlock()
		if !held {
			_, _ = w.Write(h.image)
			return
		}
		const piece = 4 << 10
		rest := h.image
		half := len(rest) / 2
		_, _ = w.Write(rest[:half])
		rest = rest[half:]
		w.(http.Flusher).Flush()
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-released:
				_, _ = w.Write(rest)
				return
			case <-r.Context().Done():
				return
			case <-tick.C:
				if len(rest) > piece {
					_, _ = w.Write(rest[:piece])
					rest = rest[piece:]
					w.(http.Flusher).Flush()
				}
			}
		}
	})
	h.srv = httptest.NewServer(mux)
	t.Cleanup(func() {
		h.release()
		h.srv.Close()
	})
	return h
}

func (h *heldImage) hold() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.held = true
}

func (h *heldImage) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held {
		h.held = false
		close(h.released)
	}
}

// startHost is the fake host of the start tests.
type startHost struct {
	net  *startNet
	plat platform.Platform
}

func (h *startHost) NewHostNet(string) hostnet.HostNet { return h.net }

func (h *startHost) NewPlatform(string, string) (platform.Platform, error) { return h.plat, nil }

func (h *startHost) Listen() (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }

func (h *startHost) FreeDisk(string) (uint64, error) { return 1 << 40, nil }

func (h *startHost) Uplink(transit.Addrs) Uplink {
	local := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), 0)
	return Uplink{APIListen: local, ConsoleListen: local, APIBackend: local, ConsoleBackend: local}
}

// startNet is the fake host network: Check reports the set problems, Up
// fails with the set error.
type startNet struct {
	mu       sync.Mutex
	problems []hostnet.Problem
	upErr    error
}

func (n *startNet) setProblems(p []hostnet.Problem) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.problems = p
}

func (n *startNet) setUpErr(err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.upErr = err
}

func (n *startNet) Check(context.Context, hostnet.Config) []hostnet.Problem {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.problems
}

func (n *startNet) Up(context.Context, hostnet.Config) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.upErr
}

func (n *startNet) SetZones(context.Context, []string) error { return nil }

func (n *startNet) Down(context.Context) error { return nil }

func (n *startNet) WatchWSL(context.Context, func(hostnet.WSLInfo)) {}

func (n *startNet) TrustCA(context.Context, []byte, bool) error { return nil }

func (n *startNet) DNSServers(context.Context) ([]netip.Addr, error) { return nil, nil }
