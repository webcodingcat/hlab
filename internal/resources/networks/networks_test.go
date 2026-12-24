package networks_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/actions"
	"github.com/webcodingcat/hlab/internal/agentapi"
	"github.com/webcodingcat/hlab/internal/api"
	"github.com/webcodingcat/hlab/internal/apitest"
	"github.com/webcodingcat/hlab/internal/catalog"
	"github.com/webcodingcat/hlab/internal/platform/platformtest"
	resactions "github.com/webcodingcat/hlab/internal/resources/actions"
	"github.com/webcodingcat/hlab/internal/resources/networks"
	"github.com/webcodingcat/hlab/internal/resource"
	"github.com/webcodingcat/hlab/internal/resources/servers"
	"github.com/webcodingcat/hlab/internal/resources/volumes"
	"github.com/webcodingcat/hlab/internal/store"
)

// netEnv is the servers and networks modules wired like the cloud does on
// the shipped catalog and the fake platform; every agent push records the
// document both modules contribute.
type netEnv struct {
	*apitest.Env
	fake *platformtest.Fake
	srv  *servers.Module
	nw   *networks.Module

	gate *apitest.PushGate
	// failPush makes every agent push fail.
	failPush atomic.Bool

	mu     sync.Mutex
	pushed *agentapi.Config
}

func newNetEnv(t *testing.T) *netEnv {
	t.Helper()
	return newNetEnvWith(t, false)
}

// newNetEnvWith is newNetEnv that also mounts the volumes module, wired
// like the cloud does, when withVolumes is set; volume pushes pass the
// gate untouched.
func newNetEnvWith(t *testing.T, withVolumes bool) *netEnv {
	t.Helper()
	cat, err := catalog.Load("../../../catalog")
	if err != nil {
		t.Fatalf("load shipped catalog: %v", err)
	}
	e := &netEnv{fake: platformtest.NewFake(), gate: apitest.NewPushGate(t)}
	d := apitest.ServersDeps(t, cat, e.fake)
	d.PushAgent = e.push
	e.srv = servers.New(d)
	e.nw = networks.New(networks.Deps{Store: d.Store, Catalog: cat, Servers: e.srv, PushAgent: e.push})
	e.srv.SetNetworks(e.nw)
	mods := []resource.Module{e.srv, e.nw, resactions.New()}
	if withVolumes {
		vol := volumes.New(volumes.Deps{
			Catalog:    cat,
			Store:      d.Store,
			Platform:   e.fake,
			DataFolder: d.Settings.DataFolder,
			VMPrefix:   d.Settings.VMPrefix,
			CheckDisk:  e.srv.CheckDisk,
			PushAgent:  func(context.Context) error { return nil },
		})
		e.srv.SetVolumes(vol)
		mods = append(mods, vol)
	}
	e.Env = apitest.New(t, mods...)
	return e
}

// contribute builds the agent document in the cloud's module order.
func (e *netEnv) contribute() (agentapi.Config, error) {
	var doc agentapi.Config
	err := e.Store.Tx(func(tx store.Tx) error {
		if err := e.srv.Contribute(tx, &doc); err != nil {
			return err
		}
		return e.nw.Contribute(tx, &doc)
	})
	return doc, err
}

func (e *netEnv) push(ctx context.Context) error {
	if err := e.gate.Wait(ctx); err != nil {
		return err
	}
	if e.failPush.Load() {
		return errors.New("agent unreachable")
	}
	doc, err := e.contribute()
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.pushed = &doc
	e.mu.Unlock()
	return nil
}

// waitPushed waits until the last pushed document satisfies ok.
func (e *netEnv) waitPushed(t *testing.T, what string, ok func(doc *agentapi.Config) bool) {
	t.Helper()
	deadline := time.Now().Add(apitest.ActionTimeout)
	for {
		e.mu.Lock()
		doc := e.pushed
		e.mu.Unlock()
		if doc != nil && ok(doc) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no pushed agent document with %s after %s", what, apitest.ActionTimeout)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type subnetView struct {
	Type        string `json:"type"`
	IPRange     string `json:"ip_range"`
	NetworkZone string `json:"network_zone"`
	Gateway     string `json:"gateway"`
}

type routeView struct {
	Destination string `json:"destination"`
	Gateway     string `json:"gateway"`
}

type networkView struct {
	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	IPRange    string            `json:"ip_range"`
	Subnets    []subnetView      `json:"subnets"`
	Routes     []routeView       `json:"routes"`
	Servers    []int64           `json:"servers"`
	Labels     map[string]string `json:"labels"`
	Protection struct {
		Delete bool `json:"delete"`
	} `json:"protection"`
}

func (n networkView) subnetRanges() []string {
	var out []string
	for _, s := range n.Subnets {
		out = append(out, s.IPRange)
	}
	return out
}

func subnet(typ, ipRange, zone string) map[string]any {
	s := map[string]any{"type": typ, "network_zone": zone}
	if ipRange != "" {
		s["ip_range"] = ipRange
	}
	return s
}

func route(destination, gateway string) map[string]any {
	return map[string]any{"destination": destination, "gateway": gateway}
}

// netBody is a create body with cloud subnets in eu-central.
func netBody(name, ipRange string, subnets ...string) map[string]any {
	b := map[string]any{"name": name, "ip_range": ipRange}
	var s []any
	for _, r := range subnets {
		s = append(s, subnet("cloud", r, "eu-central"))
	}
	if s != nil {
		b["subnets"] = s
	}
	return b
}

// createNetwork posts body and expects 201.
func createNetwork(t *testing.T, e *netEnv, body map[string]any) networkView {
	t.Helper()
	resp := e.Do(http.MethodPost, "/networks", body)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /networks %v: status %d (%s), want 201", body, resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	var b struct {
		Network networkView `json:"network"`
	}
	apitest.Decode(t, resp, &b)
	return b.Network
}

func getNetwork(t *testing.T, e *netEnv, id int64) networkView {
	t.Helper()
	resp := e.Do(http.MethodGet, fmt.Sprintf("/networks/%d", id), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /networks/%d: status %d, want 200", id, resp.StatusCode)
	}
	var b struct {
		Network networkView `json:"network"`
	}
	apitest.Decode(t, resp, &b)
	return b.Network
}

func listNetworks(t *testing.T, e *netEnv) []networkView {
	t.Helper()
	resp := e.Do(http.MethodGet, "/networks", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /networks: status %d, want 200", resp.StatusCode)
	}
	var b struct {
		Networks []networkView `json:"networks"`
	}
	apitest.Decode(t, resp, &b)
	return b.Networks
}

func networkAction(e *netEnv, id int64, name string, body any) *http.Response {
	return e.Do(http.MethodPost, fmt.Sprintf("/networks/%d/actions/%s", id, name), body)
}

func serverAction(e *netEnv, id int64, name string, body any) *http.Response {
	return e.Do(http.MethodPost, fmt.Sprintf("/servers/%d/actions/%s", id, name), body)
}

// runAction expects 201 for the action request and waits for its success.
func runAction(t *testing.T, e *netEnv, resp *http.Response, what string) {
	t.Helper()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%s: status %d (%s), want 201", what, resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	var b struct {
		Action apitest.Action `json:"action"`
	}
	apitest.Decode(t, resp, &b)
	if a := e.WaitAction(b.Action.ID); a.Status != "success" {
		t.Fatalf("%s: action %q %+v, want success", what, a.Status, a.Error)
	}
}

func runNetworkAction(t *testing.T, e *netEnv, id int64, name string, body any) {
	t.Helper()
	runAction(t, e, networkAction(e, id, name, body), fmt.Sprintf("%s network %d %v", name, id, body))
}

func runServerAction(t *testing.T, e *netEnv, id int64, name string, body any) {
	t.Helper()
	runAction(t, e, serverAction(e, id, name, body), fmt.Sprintf("%s server %d %v", name, id, body))
}

// attach attaches server to network with the fields of extra.
func attach(t *testing.T, e *netEnv, server, network int64, extra map[string]any) {
	t.Helper()
	body := map[string]any{"network": network}
	for k, v := range extra {
		body[k] = v
	}
	runServerAction(t, e, server, "attach_to_network", body)
}

// postServer posts a cx23 server create in location with extra fields.
func postServer(e *netEnv, name, location string, extra map[string]any) *http.Response {
	req := map[string]any{"name": name, "server_type": "cx23", "image": "ubuntu-24.04", "location": location}
	for k, v := range extra {
		req[k] = v
	}
	return e.Do(http.MethodPost, "/servers", req)
}

// createServer creates a running cx23 server and waits for it.
func createServer(t *testing.T, e *netEnv, name, location string, extra map[string]any) int64 {
	t.Helper()
	resp := postServer(e, name, location, extra)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /servers %s: status %d (%s), want 201", name, resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	var b struct {
		Server struct {
			ID int64 `json:"id"`
		} `json:"server"`
		Action apitest.Action `json:"action"`
	}
	apitest.Decode(t, resp, &b)
	if a := e.WaitAction(b.Action.ID); a.Status != "success" {
		t.Fatalf("create server %s: action %q %+v, want success", name, a.Status, a.Error)
	}
	return b.Server.ID
}

type privateNetView struct {
	Network    int64    `json:"network"`
	IP         string   `json:"ip"`
	AliasIPs   []string `json:"alias_ips"`
	MACAddress string   `json:"mac_address"`
}

func privateNets(t *testing.T, e *netEnv, server int64) []privateNetView {
	t.Helper()
	resp := e.Do(http.MethodGet, fmt.Sprintf("/servers/%d", server), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /servers/%d: status %d, want 200", server, resp.StatusCode)
	}
	var b struct {
		Server struct {
			PrivateNet []privateNetView `json:"private_net"`
		} `json:"server"`
	}
	apitest.Decode(t, resp, &b)
	return b.Server.PrivateNet
}

// privateNet is the server's private_net entry of network, if any.
func privateNet(t *testing.T, e *netEnv, server, network int64) (privateNetView, bool) {
	t.Helper()
	for _, p := range privateNets(t, e, server) {
		if p.Network == network {
			return p, true
		}
	}
	return privateNetView{}, false
}

func mustPrivateNet(t *testing.T, e *netEnv, server, network int64) privateNetView {
	t.Helper()
	p, ok := privateNet(t, e, server, network)
	if !ok {
		t.Fatalf("server %d: no private_net entry for network %d", server, network)
	}
	return p
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details struct {
		Fields []struct {
			Name     string   `json:"name"`
			Messages []string `json:"messages"`
		} `json:"fields"`
	} `json:"details"`
}

func decodeError(t *testing.T, resp *http.Response) apiError {
	t.Helper()
	var b struct {
		Error apiError `json:"error"`
	}
	apitest.Decode(t, resp, &b)
	return b.Error
}

// wantError checks status and error.code of resp.
func wantError(t *testing.T, resp *http.Response, status int, code, what string) {
	t.Helper()
	if resp.StatusCode != status {
		t.Errorf("%s: status %d, want %d", what, resp.StatusCode, status)
	}
	if got := apitest.ErrorCode(t, resp); got != code {
		t.Errorf("%s: error.code %q, want %s", what, got, code)
	}
}

// fieldIs reports whether an error field name denotes field: the name
// itself or a nested name ending in it ("subnets[0].type").
func fieldIs(name, field string) bool {
	return name == field || strings.HasSuffix(name, "."+field)
}

// wantFieldError checks a 422 invalid_input naming field and returns the
// error.
func wantFieldError(t *testing.T, resp *http.Response, field, what string) apiError {
	t.Helper()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("%s: status %d, want 422", what, resp.StatusCode)
	}
	e := decodeError(t, resp)
	var names []string
	found := false
	for _, f := range e.Details.Fields {
		names = append(names, f.Name)
		found = found || fieldIs(f.Name, field)
	}
	if e.Code != "invalid_input" || !found {
		t.Errorf("%s: error %q on fields %v, want invalid_input on %s", what, e.Code, names, field)
	}
	return e
}

func TestNetworks(t *testing.T) {
	t.Run("NET-01/create", func(t *testing.T) {
		e := newNetEnv(t)
		n := createNetwork(t, e, map[string]any{
			"name":     "net-a",
			"ip_range": "10.0.0.0/16",
			"subnets": []any{
				subnet("cloud", "10.0.1.0/24", "eu-central"),
				subnet("server", "10.0.2.0/24", "eu-central"),
			},
			"routes": []any{route("10.100.0.0/24", "10.0.1.5")},
			"labels": map[string]string{"env": "test"},
		})
		if n.ID == 0 || n.Name != "net-a" || n.IPRange != "10.0.0.0/16" {
			t.Errorf("created network id %d name %q ip_range %q, want an ID, net-a, 10.0.0.0/16", n.ID, n.Name, n.IPRange)
		}
		if got := n.subnetRanges(); !slices.Equal(got, []string{"10.0.1.0/24", "10.0.2.0/24"}) {
			t.Errorf("subnets %v, want 10.0.1.0/24 and 10.0.2.0/24", got)
		}
		for _, s := range n.Subnets {
			if s.Gateway != "10.0.0.1" || s.NetworkZone != "eu-central" {
				t.Errorf("subnet %s: gateway %q zone %q, want 10.0.0.1 (first host of the network range), eu-central", s.IPRange, s.Gateway, s.NetworkZone)
			}
		}
		if want := []routeView{{"10.100.0.0/24", "10.0.1.5"}}; !slices.Equal(n.Routes, want) {
			t.Errorf("routes %v, want %v", n.Routes, want)
		}
		if n.Labels["env"] != "test" || n.Protection.Delete {
			t.Errorf("labels %v protection %+v, want env=test, delete false", n.Labels, n.Protection)
		}

		valid := func(name string) map[string]any {
			return map[string]any{
				"name": name, "ip_range": "10.0.0.0/16",
				"subnets": []any{subnet("cloud", "10.0.1.0/24", "eu-central")},
				"routes":  []any{route("10.100.0.0/24", "10.0.1.5")},
			}
		}
		for _, c := range []struct {
			name, field string
			change      func(b map[string]any)
		}{
			{"range smaller than /24", "ip_range", func(b map[string]any) {
				b["ip_range"] = "10.0.0.0/25"
				b["subnets"] = []any{subnet("cloud", "10.0.0.0/26", "eu-central")}
				b["routes"] = []any{}
			}},
			{"range not RFC1918", "ip_range", func(b map[string]any) {
				b["ip_range"] = "100.64.0.0/16"
				b["subnets"] = []any{}
				b["routes"] = []any{}
			}},
			{"subnet outside the range", "ip_range", func(b map[string]any) {
				b["subnets"] = []any{subnet("cloud", "10.1.1.0/24", "eu-central")}
			}},
			{"subnet smaller than /30", "ip_range", func(b map[string]any) {
				b["subnets"] = []any{subnet("cloud", "10.0.1.0/31", "eu-central")}
				b["routes"] = []any{}
			}},
			{"overlapping subnets", "ip_range", func(b map[string]any) {
				b["subnets"] = []any{subnet("cloud", "10.0.1.0/24", "eu-central"), subnet("cloud", "10.0.1.128/25", "eu-central")}
			}},
			{"route destination overlapping a subnet", "destination", func(b map[string]any) {
				b["routes"] = []any{route("10.0.1.0/25", "10.0.1.200")}
			}},
			{"route destination overlapping 172.31.1.1", "destination", func(b map[string]any) {
				b["routes"] = []any{route("172.31.1.0/24", "10.0.1.5")}
			}},
			{"route gateway outside the range", "gateway", func(b map[string]any) {
				b["routes"] = []any{route("10.100.0.0/24", "10.1.0.5")}
			}},
			{"route gateway is the network gateway", "gateway", func(b map[string]any) {
				b["routes"] = []any{route("10.100.0.0/24", "10.0.0.1")}
			}},
		} {
			t.Run(c.name, func(t *testing.T) {
				b := valid("refused-" + strings.ReplaceAll(c.name, " ", "-"))
				c.change(b)
				wantFieldError(t, e.For(t).Do(http.MethodPost, "/networks", b), c.field, c.name)
			})
		}

		listed := false
		for _, l := range listNetworks(t, e) {
			listed = listed || l.ID == n.ID
		}
		if !listed {
			t.Errorf("GET /networks does not list network %d", n.ID)
		}
		if g := getNetwork(t, e, n.ID); g.Name != "net-a" || g.IPRange != "10.0.0.0/16" || len(g.Subnets) != 2 || len(g.Routes) != 1 {
			t.Errorf("GET /networks/%d: %+v, want the created network", n.ID, g)
		}

		resp := e.Do(http.MethodPut, fmt.Sprintf("/networks/%d", n.ID), map[string]any{
			"name": "net-b", "labels": map[string]string{"tier": "x"},
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT /networks/%d: status %d (%s), want 200", n.ID, resp.StatusCode, apitest.ErrorCode(t, resp))
		}
		if g := getNetwork(t, e, n.ID); g.Name != "net-b" || g.Labels["tier"] != "x" || g.Labels["env"] != "" {
			t.Errorf("after PUT: name %q labels %v, want net-b and only tier=x", g.Name, g.Labels)
		}

		runNetworkAction(t, e, n.ID, "change_protection", map[string]any{"delete": true})
		if !getNetwork(t, e, n.ID).Protection.Delete {
			t.Errorf("protection.delete false after change_protection delete=true")
		}
		wantError(t, e.Do(http.MethodDelete, fmt.Sprintf("/networks/%d", n.ID), nil),
			http.StatusLocked, "protected", "DELETE of a protected network")
		getNetwork(t, e, n.ID)
		runNetworkAction(t, e, n.ID, "change_protection", map[string]any{"delete": false})
		if resp := e.Do(http.MethodDelete, fmt.Sprintf("/networks/%d", n.ID), nil); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("DELETE /networks/%d: status %d (%s), want 204", n.ID, resp.StatusCode, apitest.ErrorCode(t, resp))
		}
		wantError(t, e.Do(http.MethodGet, fmt.Sprintf("/networks/%d", n.ID), nil),
			http.StatusNotFound, "not_found", "GET of the deleted network")
	})

	t.Run("NET-01/subnets_routes", func(t *testing.T) {
		e := newNetEnv(t)
		n := createNetwork(t, e, netBody("net", "10.0.0.0/16", "10.0.0.0/24"))

		runNetworkAction(t, e, n.ID, "add_subnet", subnet("cloud", "", "eu-central"))
		if got := getNetwork(t, e, n.ID).subnetRanges(); !slices.Equal(got, []string{"10.0.0.0/24", "10.0.1.0/24"}) {
			t.Errorf("subnets after add_subnet without ip_range: %v, want the first free /24 10.0.1.0/24 added", got)
		}
		runNetworkAction(t, e, n.ID, "add_subnet", subnet("server", "10.0.5.0/24", "eu-central"))
		if got := getNetwork(t, e, n.ID).subnetRanges(); !slices.Contains(got, "10.0.5.0/24") {
			t.Errorf("subnets after add_subnet 10.0.5.0/24: %v", got)
		}
		wantFieldError(t, networkAction(e, n.ID, "add_subnet", subnet("cloud", "10.1.0.0/24", "eu-central")),
			"ip_range", "add_subnet outside the range")

		runNetworkAction(t, e, n.ID, "delete_subnet", map[string]any{"ip_range": "10.0.5.0/24"})
		if got := getNetwork(t, e, n.ID).subnetRanges(); slices.Contains(got, "10.0.5.0/24") {
			t.Errorf("subnets after delete_subnet 10.0.5.0/24: %v, want it gone", got)
		}

		srv := createServer(t, e, "holder", "fsn1", nil)
		attach(t, e, srv, n.ID, map[string]any{"ip": "10.0.1.10"})
		wantError(t, networkAction(e, n.ID, "delete_subnet", map[string]any{"ip_range": "10.0.1.0/24"}),
			http.StatusUnprocessableEntity, "service_error", "delete_subnet holding a server's IP")
		if got := getNetwork(t, e, n.ID).subnetRanges(); !slices.Contains(got, "10.0.1.0/24") {
			t.Errorf("subnets after refused delete_subnet: %v, want 10.0.1.0/24 kept", got)
		}

		runNetworkAction(t, e, n.ID, "add_route", route("10.100.0.0/24", "10.0.0.5"))
		if got := getNetwork(t, e, n.ID).Routes; !slices.Equal(got, []routeView{{"10.100.0.0/24", "10.0.0.5"}}) {
			t.Errorf("routes after add_route: %v", got)
		}
		wantFieldError(t, networkAction(e, n.ID, "add_route", route("10.101.0.0/24", "10.0.0.1")),
			"gateway", "add_route via the network gateway")
		wantFieldError(t, networkAction(e, n.ID, "add_route", route("10.0.1.0/25", "10.0.0.5")),
			"destination", "add_route overlapping a subnet")
		runNetworkAction(t, e, n.ID, "delete_route", route("10.100.0.0/24", "10.0.0.5"))
		if got := getNetwork(t, e, n.ID).Routes; len(got) != 0 {
			t.Errorf("routes after delete_route: %v, want none", got)
		}
	})

	t.Run("NET-01/ip_range", func(t *testing.T) {
		e := newNetEnv(t)
		n := createNetwork(t, e, netBody("net", "10.0.0.0/16", "10.0.1.0/24"))

		runNetworkAction(t, e, n.ID, "change_ip_range", map[string]any{"ip_range": "10.0.0.0/15"})
		if got := getNetwork(t, e, n.ID).IPRange; got != "10.0.0.0/15" {
			t.Errorf("ip_range after change_ip_range: %q, want 10.0.0.0/15", got)
		}
		wantFieldError(t, networkAction(e, n.ID, "change_ip_range", map[string]any{"ip_range": "10.0.0.0/17"}),
			"ip_range", "change_ip_range to a smaller range")
		wantFieldError(t, networkAction(e, n.ID, "change_ip_range", map[string]any{"ip_range": "10.4.0.0/14"}),
			"ip_range", "change_ip_range to another start address")

		srv := createServer(t, e, "member", "fsn1", nil)
		attach(t, e, srv, n.ID, nil)
		wantError(t, networkAction(e, n.ID, "change_ip_range", map[string]any{"ip_range": "10.0.0.0/14"}),
			http.StatusUnprocessableEntity, "service_error", "change_ip_range with an attached server")
		if got := getNetwork(t, e, n.ID).IPRange; got != "10.0.0.0/15" {
			t.Errorf("ip_range after refused change_ip_range: %q, want 10.0.0.0/15", got)
		}
	})

	t.Run("NET-05/subnet", func(t *testing.T) {
		e := newNetEnv(t)
		b := netBody("unknown-zone", "10.0.0.0/16")
		b["subnets"] = []any{subnet("cloud", "10.0.1.0/24", "nowhere-1")}
		wantFieldError(t, e.Do(http.MethodPost, "/networks", b), "network_zone", "create with an unknown network_zone")
		if l := listNetworks(t, e); len(l) != 0 {
			t.Errorf("networks after refused create: %d, want 0", len(l))
		}
		n := createNetwork(t, e, netBody("net", "10.0.0.0/16"))
		wantFieldError(t, networkAction(e, n.ID, "add_subnet", subnet("cloud", "10.0.1.0/24", "nowhere-1")),
			"network_zone", "add_subnet with an unknown network_zone")
	})

	t.Run("NET-06", func(t *testing.T) {
		e := newNetEnv(t)
		const message = "vswitch subnets are not supported by HLab"
		vswitch := map[string]any{"type": "vswitch", "ip_range": "10.0.1.0/24", "network_zone": "eu-central", "vswitch_id": 1000}
		check := func(resp *http.Response, what string) {
			t.Helper()
			apiErr := wantFieldError(t, resp, "type", what)
			found := apiErr.Message == message
			for _, f := range apiErr.Details.Fields {
				found = found || (fieldIs(f.Name, "type") && slices.Contains(f.Messages, message))
			}
			if !found {
				t.Errorf("%s: message %q, field messages %+v, want %q", what, apiErr.Message, apiErr.Details.Fields, message)
			}
		}

		b := netBody("with-vswitch", "10.0.0.0/16")
		b["subnets"] = []any{vswitch}
		check(e.Do(http.MethodPost, "/networks", b), "create with a vswitch subnet")
		if l := listNetworks(t, e); len(l) != 0 {
			t.Errorf("networks after refused create: %d, want 0", len(l))
		}

		n := createNetwork(t, e, netBody("net", "10.0.0.0/16", "10.0.2.0/24"))
		check(networkAction(e, n.ID, "add_subnet", vswitch), "add_subnet of type vswitch")
		if got := getNetwork(t, e, n.ID).subnetRanges(); !slices.Equal(got, []string{"10.0.2.0/24"}) {
			t.Errorf("subnets after refused add_subnet: %v, want only 10.0.2.0/24", got)
		}
	})

	t.Run("LB-01", testLoadBalancerMembers)
	t.Run("CLI-01/members", testMembers)
	t.Run("CLI-02/queue", testQueue)
	t.Run("CLI-02/effect", testEffect)
	t.Run("CLI-02/server_queue", testServerQueue)

	testAttach(t)
	testContribute(t)
}

// fakeLBs is the loadbalancers hook: the LB members per network, and the
// networks NetworkDeleted was called for.
type fakeLBs struct {
	mu      sync.Mutex
	members map[int64][]networks.LBMember
	deleted []int64
}

func (f *fakeLBs) InNetwork(_ store.Tx, _, netID int64) ([]networks.LBMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.members[netID]), nil
}

func (f *fakeLBs) NetworkDeleted(_ store.Tx, netID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, netID)
	delete(f.members, netID)
	return nil
}

func (f *fakeLBs) add(netID, lbID int64, ip netip.Addr) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[netID] = append(f.members[netID], networks.LBMember{ID: lbID, IP: ip})
}

// errCode is the API code of an error AttachLoadBalancer returns.
func errCode(err error) string {
	var fe *api.FieldError
	if errors.As(err, &fe) {
		if fe.Code == "" {
			return "invalid_input"
		}
		return fe.Code
	}
	var ae *actions.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err == nil {
		return ""
	}
	return "other: " + err.Error()
}

// testLoadBalancerMembers: AttachLoadBalancer allocates LB IPs next to the
// servers' IPs, the network view lists the LBs and deleting the network
// tells the loadbalancers module.
func testLoadBalancerMembers(t *testing.T) {
	e := newNetEnv(t)
	lbs := &fakeLBs{members: map[int64][]networks.LBMember{}}
	e.nw.SetLoadBalancers(lbs)
	n1 := createNetwork(t, e, netBody("n1", "10.0.0.0/16", "10.0.0.0/24"))
	us := createNetwork(t, e, map[string]any{
		"name": "us", "ip_range": "10.1.0.0/16",
		"subnets": []any{subnet("cloud", "10.1.1.0/24", "us-east")},
	})
	a := createServer(t, e, "a", "fsn1", nil)
	attach(t, e, a, n1.ID, nil) // 10.0.0.2

	attachLB := func(netID int64, ip, ipRange string) (netip.Addr, int, error) {
		t.Helper()
		var got netip.Addr
		var vlan int
		var aerr error
		err := e.Store.Tx(func(tx store.Tx) error {
			got, vlan, aerr = e.nw.AttachLoadBalancer(tx, e.Project.ID, "eu-central", netID, ip, ipRange)
			return nil
		})
		if err != nil {
			t.Fatalf("transaction: %v", err)
		}
		return got, vlan, aerr
	}
	var wantVLAN int
	if err := e.Store.Tx(func(tx store.Tx) error {
		r, err := networks.Load(tx, e.Project.ID, n1.ID)
		wantVLAN = r.Hlab.VLAN
		return err
	}); err != nil {
		t.Fatalf("load network: %v", err)
	}

	ip, vlan, err := attachLB(n1.ID, "10.0.0.9", "")
	if err != nil || ip != netip.MustParseAddr("10.0.0.9") || vlan != wantVLAN {
		t.Fatalf("AttachLoadBalancer with ip 10.0.0.9 = %s, %d, %v; want 10.0.0.9, VLAN %d", ip, vlan, err, wantVLAN)
	}
	lbs.add(n1.ID, 1, ip)

	ip, _, err = attachLB(n1.ID, "", "")
	if err != nil || ip != netip.MustParseAddr("10.0.0.3") {
		t.Fatalf("AttachLoadBalancer without ip = %s, %v; want the next free 10.0.0.3", ip, err)
	}
	lbs.add(n1.ID, 2, ip)

	if _, _, err := attachLB(n1.ID, "10.0.0.2", ""); errCode(err) != "ip_not_available" {
		t.Errorf("AttachLoadBalancer with the IP of server a: %v, want ip_not_available", err)
	}
	if _, _, err := attachLB(n1.ID, "10.0.0.9", ""); errCode(err) != "ip_not_available" {
		t.Errorf("AttachLoadBalancer with the IP of LB 1: %v, want ip_not_available", err)
	}
	if _, _, err := attachLB(us.ID, "", ""); errCode(err) != "no_subnet_available" {
		t.Errorf("AttachLoadBalancer in eu-central to a us-east network: %v, want no_subnet_available", err)
	}

	b := createServer(t, e, "b", "fsn1", nil)
	attach(t, e, b, n1.ID, nil)
	if got := mustPrivateNet(t, e, b, n1.ID).IP; got == "10.0.0.3" || got == "10.0.0.9" {
		t.Errorf("server attached after the LBs got the LB IP %s", got)
	}

	resp := e.Do(http.MethodGet, fmt.Sprintf("/networks/%d", n1.ID), nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /networks/%d: status %d, want 200", n1.ID, resp.StatusCode)
	}
	var view struct {
		Network struct {
			LoadBalancers []int64 `json:"load_balancers"`
		} `json:"network"`
	}
	apitest.Decode(t, resp, &view)
	if got := sorted(view.Network.LoadBalancers); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("GET /networks/%d load_balancers %v, want [1 2]", n1.ID, got)
	}

	if resp := e.Do(http.MethodDelete, fmt.Sprintf("/networks/%d", n1.ID), nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /networks/%d: status %d (%s), want 204", n1.ID, resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	lbs.mu.Lock()
	deleted := slices.Clone(lbs.deleted)
	lbs.mu.Unlock()
	if !slices.Equal(deleted, []int64{n1.ID}) {
		t.Errorf("NetworkDeleted called for %v, want [%d]", deleted, n1.ID)
	}
}

type memberView struct {
	Type     string   `json:"type"`
	ID       int64    `json:"id"`
	IP       string   `json:"ip"`
	Status   string   `json:"status"`
	AliasIPs []string `json:"alias_ips"`
	Subnet   string   `json:"subnet"`
}

// listMembers gets GET /networks/{id}/members with query and expects 200.
func listMembers(t *testing.T, e *netEnv, id int64, query string) []memberView {
	t.Helper()
	path := fmt.Sprintf("/networks/%d/members%s", id, query)
	resp := e.Do(http.MethodGet, path, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d (%s), want 200", path, resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	var b struct {
		Members []memberView `json:"members"`
	}
	apitest.Decode(t, resp, &b)
	return b.Members
}

// testMembers: GET /networks/{id}/members lists the servers with their
// alias IPs and the LBs of the network with their subnets, filtered by
// type and subnet, and sorted by ip (as an address), status, id and type.
func testMembers(t *testing.T) {
	e := newNetEnv(t)
	lbs := &fakeLBs{members: map[int64][]networks.LBMember{}}
	e.nw.SetLoadBalancers(lbs)
	n := createNetwork(t, e, netBody("n", "10.0.0.0/16", "10.0.1.0/24", "10.0.2.0/24"))
	other := createNetwork(t, e, netBody("other", "10.1.0.0/16", "10.1.1.0/24"))
	a := createServer(t, e, "a", "fsn1", nil)
	attach(t, e, a, n.ID, map[string]any{"ip": "10.0.1.5", "alias_ips": []string{"10.0.1.6"}})
	b := createServer(t, e, "b", "fsn1", nil)
	attach(t, e, b, other.ID, nil)
	lbs.add(n.ID, 7, netip.MustParseAddr("10.0.2.9"))

	got := listMembers(t, e, n.ID, "")
	want := []memberView{
		{Type: "server", ID: a, IP: "10.0.1.5", Status: "ok", AliasIPs: []string{"10.0.1.6"}, Subnet: "10.0.1.0/24"},
		{Type: "load_balancer", ID: 7, IP: "10.0.2.9", Status: "ok", AliasIPs: []string{}, Subnet: "10.0.2.0/24"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("members of network %d: %+v, want %+v", n.ID, got, want)
	}
	if got := listMembers(t, e, n.ID, "?type=load_balancer"); len(got) != 1 || got[0].ID != 7 {
		t.Errorf("members with type=load_balancer: %+v, want LB 7", got)
	}
	if got := listMembers(t, e, n.ID, "?subnet=10.0.1.0%2F24"); len(got) != 1 || got[0].ID != a {
		t.Errorf("members with subnet=10.0.1.0/24: %+v, want server %d", got, a)
	}

	// 10.0.2.10 sorts after 10.0.2.9 as an address, before it as a string.
	lbs.add(n.ID, 8, netip.MustParseAddr("10.0.2.10"))
	ids := func(query string) []int64 {
		t.Helper()
		var out []int64
		for _, mb := range listMembers(t, e, n.ID, query) {
			out = append(out, mb.ID)
		}
		return out
	}
	for query, want := range map[string][]int64{
		"?sort=ip":                  {a, 7, 8},
		"?sort=ip:desc":             {8, 7, a},
		"?sort=status&sort=id:desc": {8, 7, a},
		"?sort=status:desc&sort=ip": {a, 7, 8},
	} {
		if got := ids(query); !slices.Equal(got, want) {
			t.Errorf("members with %s: IDs %v, want %v", query, got, want)
		}
	}
	wantError(t, e.Do(http.MethodGet, "/networks/999/members", nil), http.StatusNotFound, "not_found", "members of an unknown network")
}

// startedAction expects 201 for the action request and returns the
// action, which is still running.
func startedAction(t *testing.T, resp *http.Response, what string) apitest.Action {
	t.Helper()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%s: status %d (%s), want 201", what, resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	var b struct {
		Action apitest.Action `json:"action"`
	}
	apitest.Decode(t, resp, &b)
	if b.Action.Status != "running" {
		t.Errorf("%s: action status %q, want running", what, b.Action.Status)
	}
	return b.Action
}

// inOrder lets the held push of first through and checks that the work of
// second starts only after first succeeded; it returns the release of the
// push of second.
func inOrder(t *testing.T, e *netEnv, releaseFirst func(), first, second apitest.Action) func() {
	t.Helper()
	releaseFirst()
	releaseSecond := e.gate.Next(t, second.Command+" queued behind "+first.Command)
	if got := e.GetAction(first.ID); got.Status != "success" {
		t.Errorf("%s %d when the queued %s %d worked: %q, want success", first.Command, first.ID, second.Command, second.ID, got.Status)
	}
	return releaseSecond
}

func waitSuccess(t *testing.T, e *netEnv, a apitest.Action, what string) {
	t.Helper()
	if got := e.WaitAction(a.ID); got.Status != "success" {
		t.Fatalf("%s: action %q %+v, want success", what, got.Status, got.Error)
	}
}

// testQueue: actions on one network queue instead of answering locked;
// actions on the server itself and change_ip_range still refuse.
func testQueue(t *testing.T) {
	e := newNetEnv(t)
	n := createNetwork(t, e, netBody("net", "10.0.0.0/16", "10.0.1.0/24"))
	other := createNetwork(t, e, netBody("other", "10.1.0.0/16", "10.1.1.0/24"))
	s1 := createServer(t, e, "s1", "fsn1", nil)
	s2 := createServer(t, e, "s2", "fsn1", nil)
	e.gate.Close()

	a1 := startedAction(t, serverAction(e, s1, "attach_to_network", map[string]any{"network": n.ID}), "attach s1")
	release := e.gate.Next(t, "attach s1")
	a2 := startedAction(t, serverAction(e, s2, "attach_to_network", map[string]any{"network": n.ID}), "attach s2 while s1 attaches")
	wantError(t, networkAction(e, n.ID, "change_ip_range", map[string]any{"ip_range": "10.0.0.0/15"}),
		http.StatusLocked, "locked", "change_ip_range while an attach holds the network")
	wantError(t, serverAction(e, s1, "attach_to_network", map[string]any{"network": other.ID}),
		http.StatusLocked, "locked", "second attach_to_network of s1")
	inOrder(t, e, release, a1, a2)()
	waitSuccess(t, e, a2, "attach s2")

	sub1 := startedAction(t, networkAction(e, n.ID, "add_subnet", subnet("cloud", "10.0.2.0/24", "eu-central")), "add_subnet 10.0.2.0/24")
	release = e.gate.Next(t, "add_subnet 10.0.2.0/24")
	sub2 := startedAction(t, networkAction(e, n.ID, "add_subnet", subnet("cloud", "10.0.3.0/24", "eu-central")), "add_subnet 10.0.3.0/24 while the first runs")
	inOrder(t, e, release, sub1, sub2)()
	waitSuccess(t, e, sub2, "add_subnet 10.0.3.0/24")

	r1 := startedAction(t, networkAction(e, n.ID, "add_route", route("10.100.0.0/24", "10.0.1.5")), "add_route 10.100.0.0/24")
	release = e.gate.Next(t, "add_route 10.100.0.0/24")
	r2 := startedAction(t, networkAction(e, n.ID, "add_route", route("10.101.0.0/24", "10.0.1.5")), "add_route 10.101.0.0/24 while the first runs")
	inOrder(t, e, release, r1, r2)()
	waitSuccess(t, e, r2, "add_route 10.101.0.0/24")
	e.gate.Open()

	got := getNetwork(t, e, n.ID)
	if !slices.Contains(got.Servers, s1) || !slices.Contains(got.Servers, s2) {
		t.Errorf("network servers %v, want %d and %d", got.Servers, s1, s2)
	}
	if r := got.subnetRanges(); !slices.Contains(r, "10.0.2.0/24") || !slices.Contains(r, "10.0.3.0/24") {
		t.Errorf("subnets %v, want 10.0.2.0/24 and 10.0.3.0/24", r)
	}
	if len(got.Routes) != 2 {
		t.Errorf("routes %v, want both added routes", got.Routes)
	}
}

// testEffect: attachments, subnets and routes appear on GET at success.
func testEffect(t *testing.T) {
	e := newNetEnv(t)
	n := createNetwork(t, e, netBody("net", "10.0.0.0/16", "10.0.1.0/24"))
	s := createServer(t, e, "s", "fsn1", nil)
	e.gate.Close()

	a := startedAction(t, serverAction(e, s, "attach_to_network", map[string]any{"network": n.ID}), "attach")
	release := e.gate.Next(t, "attach")
	if _, ok := privateNet(t, e, s, n.ID); ok {
		t.Errorf("while attach_to_network runs: server has private_net for network %d, want none yet", n.ID)
	}
	if got := getNetwork(t, e, n.ID).Servers; slices.Contains(got, s) {
		t.Errorf("while attach_to_network runs: network servers %v, want %d not yet", got, s)
	}
	release()
	waitSuccess(t, e, a, "attach")
	mustPrivateNet(t, e, s, n.ID)
	if got := getNetwork(t, e, n.ID).Servers; !slices.Contains(got, s) {
		t.Errorf("after attach_to_network: network servers %v, want %d", got, s)
	}

	a = startedAction(t, networkAction(e, n.ID, "add_subnet", subnet("cloud", "10.0.2.0/24", "eu-central")), "add_subnet")
	release = e.gate.Next(t, "add_subnet")
	if got := getNetwork(t, e, n.ID).subnetRanges(); slices.Contains(got, "10.0.2.0/24") {
		t.Errorf("while add_subnet runs: subnets %v, want 10.0.2.0/24 not yet", got)
	}
	release()
	waitSuccess(t, e, a, "add_subnet")
	if got := getNetwork(t, e, n.ID).subnetRanges(); !slices.Contains(got, "10.0.2.0/24") {
		t.Errorf("after add_subnet: subnets %v, want 10.0.2.0/24", got)
	}

	a = startedAction(t, networkAction(e, n.ID, "add_route", route("10.100.0.0/24", "10.0.1.5")), "add_route")
	release = e.gate.Next(t, "add_route")
	if got := getNetwork(t, e, n.ID).Routes; len(got) != 0 {
		t.Errorf("while add_route runs: routes %v, want none yet", got)
	}
	release()
	waitSuccess(t, e, a, "add_route")
	if got := getNetwork(t, e, n.ID).Routes; !slices.Equal(got, []routeView{{"10.100.0.0/24", "10.0.1.5"}}) {
		t.Errorf("after add_route: routes %v, want 10.100.0.0/24 via 10.0.1.5", got)
	}
	e.gate.Open()

	// A failed action leaves no effect, stored or shown.
	s2 := createServer(t, e, "s2", "fsn1", nil)
	e.failPush.Store(true)
	a = startedAction(t, serverAction(e, s2, "attach_to_network", map[string]any{"network": n.ID}), "attach with a failing push")
	if got := e.WaitAction(a.ID); got.Status != "error" {
		t.Fatalf("attach with a failing push: action %q, want error", got.Status)
	}
	a = startedAction(t, networkAction(e, n.ID, "add_route", route("10.101.0.0/24", "10.0.1.5")), "add_route with a failing push")
	if got := e.WaitAction(a.ID); got.Status != "error" {
		t.Fatalf("add_route with a failing push: action %q, want error", got.Status)
	}
	e.failPush.Store(false)
	wantUnchanged(t, e, s2, n.ID, []routeView{{"10.100.0.0/24", "10.0.1.5"}}, "after the failed actions")
	attach(t, e, s2, n.ID, nil)
	runNetworkAction(t, e, n.ID, "add_route", route("10.101.0.0/24", "10.0.1.5"))

	// An action interrupted by a stop leaves no effect after cloud start.
	s3 := createServer(t, e, "s3", "fsn1", nil)
	routes := getNetwork(t, e, n.ID).Routes
	e.gate.Close()
	a = startedAction(t, serverAction(e, s3, "attach_to_network", map[string]any{"network": n.ID}), "attach interrupted by a stop")
	release = e.gate.Next(t, "attach interrupted by a stop")
	if err := e.nw.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	wantUnchanged(t, e, s3, n.ID, routes, "after Recover with an interrupted attach")
	release()
	e.WaitAction(a.ID)
	a = startedAction(t, networkAction(e, n.ID, "add_route", route("10.102.0.0/24", "10.0.1.5")), "add_route interrupted by a stop")
	release = e.gate.Next(t, "add_route interrupted by a stop")
	if err := e.nw.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	wantUnchanged(t, e, s3, n.ID, routes, "after Recover with an interrupted add_route")
	release()
	e.WaitAction(a.ID)
}

// wantUnchanged checks, on GET and in the stored records, that server is
// not in network and the network has exactly routes.
func wantUnchanged(t *testing.T, e *netEnv, server, network int64, routes []routeView, what string) {
	t.Helper()
	if _, ok := privateNet(t, e, server, network); ok {
		t.Errorf("%s: GET shows server %d in network %d", what, server, network)
	}
	if got := getNetwork(t, e, network); slices.Contains(got.Servers, server) || !slices.Equal(got.Routes, routes) {
		t.Errorf("%s: GET network servers %v routes %v, want without %d and routes %v", what, got.Servers, got.Routes, server, routes)
	}
	err := e.Store.Tx(func(tx store.Tx) error {
		r, err := servers.Load(tx, server)
		if err != nil {
			return err
		}
		if len(r.PrivateNet) != 0 {
			t.Errorf("%s: stored private_net of server %d %v, want none", what, server, r.PrivateNet)
		}
		n, err := networks.Load(tx, e.Project.ID, network)
		if err != nil {
			return err
		}
		if len(n.Routes) != len(routes) {
			t.Errorf("%s: stored routes %v, want %v", what, n.Routes, routes)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("load records: %v", err)
	}
}

// testServerQueue: attach_to_network, detach_from_network and
// change_alias_ips of a server wait behind a volume attach, which only
// queues on the server, and answer locked while a power action of the
// server runs.
func testServerQueue(t *testing.T) {
	for _, c := range []struct {
		name     string
		attached bool // the server is in the network before the action
		body     func(network int64) map[string]any
		done     func(t *testing.T, e *netEnv, server, network int64)
	}{
		{
			name: "attach_to_network",
			body: func(n int64) map[string]any { return map[string]any{"network": n} },
			done: func(t *testing.T, e *netEnv, s, n int64) { mustPrivateNet(t, e, s, n) },
		},
		{
			name:     "detach_from_network",
			attached: true,
			body:     func(n int64) map[string]any { return map[string]any{"network": n} },
			done: func(t *testing.T, e *netEnv, s, n int64) {
				if _, ok := privateNet(t, e, s, n); ok {
					t.Errorf("after detach_from_network: server %d still in network %d", s, n)
				}
			},
		},
		{
			name:     "change_alias_ips",
			attached: true,
			body:     func(n int64) map[string]any { return map[string]any{"network": n, "alias_ips": []string{"10.0.1.20"}} },
			done: func(t *testing.T, e *netEnv, s, n int64) {
				if got := mustPrivateNet(t, e, s, n).AliasIPs; !slices.Equal(got, []string{"10.0.1.20"}) {
					t.Errorf("after change_alias_ips: alias_ips %v, want [10.0.1.20]", got)
				}
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newNetEnvWith(t, true)
			n := createNetwork(t, e, netBody("net", "10.0.0.0/16", "10.0.1.0/24"))
			s := createServer(t, e, "s", "fsn1", nil)
			if c.attached {
				attach(t, e, s, n.ID, nil)
			}

			// A power action of the server refuses the network action.
			calls := countCalls(e, "Power")
			releasePower := e.fake.Block("Power")
			t.Cleanup(releasePower)
			power := startedAction(t, serverAction(e, s, "reset", nil), "reset")
			waitCalls(t, e, "Power", calls+1, "reset")
			wantError(t, serverAction(e, s, c.name, c.body(n.ID)),
				http.StatusLocked, "locked", c.name+" while a power action of the server runs")
			releasePower()
			waitSuccess(t, e, power, "reset")

			// A volume attach only queues on the server: the network
			// action waits behind it.
			vol := createVolume(t, e)
			calls = countCalls(e, "AttachDisk")
			releaseAttach := e.fake.Block("AttachDisk")
			t.Cleanup(releaseAttach)
			volAttach := startedAction(t, e.Do(http.MethodPost, fmt.Sprintf("/volumes/%d/actions/attach", vol), map[string]any{"server": s}),
				"attach volume")
			waitCalls(t, e, "AttachDisk", calls+1, "attach volume")
			e.gate.Close()
			a := startedAction(t, serverAction(e, s, c.name, c.body(n.ID)), c.name+" while a volume attaches to the server")
			releaseAttach()
			releaseNet := e.gate.Next(t, c.name+" queued behind the volume attach")
			if got := e.GetAction(volAttach.ID); got.Status != "success" {
				t.Errorf("volume attach when the queued %s worked: %q, want success", c.name, got.Status)
			}
			releaseNet()
			e.gate.Open()
			waitSuccess(t, e, a, c.name)
			c.done(t, e, s, n.ID)
		})
	}
}

// createVolume creates a detached 10 GB volume in fsn1 and waits for it.
func createVolume(t *testing.T, e *netEnv) int64 {
	t.Helper()
	resp := e.Do(http.MethodPost, "/volumes", map[string]any{"name": "vol", "size": 10, "location": "fsn1"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /volumes: status %d (%s), want 201", resp.StatusCode, apitest.ErrorCode(t, resp))
	}
	var b struct {
		Volume struct {
			ID int64 `json:"id"`
		} `json:"volume"`
		Action apitest.Action `json:"action"`
	}
	apitest.Decode(t, resp, &b)
	waitSuccess(t, e, b.Action, "create volume")
	return b.Volume.ID
}

// countCalls is the number of platform calls of op so far.
func countCalls(e *netEnv, op string) int {
	n := 0
	for _, c := range e.fake.Calls() {
		if c.Op == op {
			n++
		}
	}
	return n
}

// waitCalls waits until the platform saw at least n calls of op.
func waitCalls(t *testing.T, e *netEnv, op string, n int, what string) {
	t.Helper()
	deadline := time.Now().Add(apitest.ActionTimeout)
	for countCalls(e, op) < n {
		if time.Now().After(deadline) {
			t.Fatalf("%s: no %s call within %s", what, op, apitest.ActionTimeout)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
