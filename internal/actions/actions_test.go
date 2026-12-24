package actions_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/actions"
	"github.com/webcodingcat/hlab/internal/store"
)

// timeout bounds every wait of the tests.
const timeout = 10 * time.Second

// manyActions is more queued actions than the manager has workers.
const manyActions = 12

// heldWorkers is the number of workers of one pool: so many held up actions
// take all of them.
const heldWorkers = 4

// asideTimeout bounds the wait for work that must not wait for held up
// actions; it keeps a failing run short.
const asideTimeout = 2 * time.Second

type env struct {
	st      *store.Store
	m       *actions.Manager
	project int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	e := &env{st: st, m: actions.New(st)}
	if err := st.Tx(func(tx store.Tx) error {
		p, err := store.CreateProject(tx, "p", "p")
		e.project = p.ID
		return err
	}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := e.m.WaitIdle(ctx, e.project); err != nil {
			t.Errorf("actions still running at the end: %v", err)
		}
		_ = st.Close()
	})
	return e
}

func ref(typ string, id int64) actions.Ref { return actions.Ref{ID: id, Type: typ} }

// queued starts an action with StartQueued and fails the test on an error.
func (e *env) queued(t *testing.T, command string, resources, refuse []actions.Ref) *actions.Action {
	t.Helper()
	a, err := e.startQueued(command, resources, refuse)
	if err != nil {
		t.Fatalf("StartQueued %s %v refuse %v: %v", command, resources, refuse, err)
	}
	if a.Status != actions.StatusRunning {
		t.Errorf("StartQueued %s: status %q, want running", command, a.Status)
	}
	return a
}

func (e *env) startQueued(command string, resources, refuse []actions.Ref) (*actions.Action, error) {
	var a *actions.Action
	err := e.st.Tx(func(tx store.Tx) error {
		var err error
		a, err = e.m.StartQueued(tx, e.project, command, resources, refuse)
		return err
	})
	return a, err
}

func (e *env) start(command string, resources []actions.Ref) (*actions.Action, error) {
	var a *actions.Action
	err := e.st.Tx(func(tx store.Tx) error {
		var err error
		a, err = e.m.Start(tx, e.project, command, resources)
		return err
	})
	return a, err
}

func (e *env) background(command string, resources []actions.Ref) (*actions.Action, error) {
	var a *actions.Action
	err := e.st.Tx(func(tx store.Tx) error {
		var err error
		a, err = e.m.StartBackground(tx, e.project, command, resources)
		return err
	})
	return a, err
}

func (e *env) aside(command string, resources, refuse []actions.Ref) (*actions.Action, error) {
	var a *actions.Action
	err := e.st.Tx(func(tx store.Tx) error {
		var err error
		a, err = e.m.StartAside(tx, e.project, command, resources, refuse)
		return err
	})
	return a, err
}

func (e *env) startAll(lock []actions.Ref, specs []actions.Spec) ([]*actions.Action, error) {
	var acts []*actions.Action
	err := e.st.Tx(func(tx store.Tx) error {
		var err error
		acts, err = e.m.StartAll(tx, e.project, lock, specs)
		return err
	})
	return acts, err
}

// running starts an action with start, hands it to Run with gated work and
// waits until the work runs; the test opens the returned gate.
func (e *env) running(t *testing.T, what string, start func() (*actions.Action, error)) (*actions.Action, *gate) {
	t.Helper()
	a, err := start()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	g := newGate(t)
	e.m.Run(a.ID, g.work)
	g.waitStarted(t, what)
	return a, g
}

// statusAtStart returns work that records the status of the action other
// when the work starts.
func (e *env) statusAtStart(other int64, got *string) func(context.Context, func(int)) error {
	return func(context.Context, func(int)) error {
		a, err := e.m.Get(e.project, other)
		if err != nil {
			return err
		}
		*got = a.Status
		return nil
	}
}

func (e *env) status(t *testing.T, id int64) string {
	t.Helper()
	a, err := e.m.Get(e.project, id)
	if err != nil {
		t.Fatalf("get action %d: %v", id, err)
	}
	return a.Status
}

// waitIdle waits until no action of the project runs.
func (e *env) waitIdle(t *testing.T, what string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := e.m.WaitIdle(ctx, e.project); err != nil {
		t.Fatalf("%s: actions still running after %s", what, timeout)
	}
}

// gate is work that waits until open is called; started is closed when
// the work begins.
type gate struct {
	started chan struct{}
	release chan struct{}
	open    func()
}

func newGate(t *testing.T) *gate {
	g := &gate{started: make(chan struct{}), release: make(chan struct{})}
	g.open = sync.OnceFunc(func() { close(g.release) })
	t.Cleanup(g.open)
	return g
}

func (g *gate) work(ctx context.Context, _ func(int)) error {
	close(g.started)
	select {
	case <-g.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// waitStarted waits until the gate's work runs.
func (g *gate) waitStarted(t *testing.T, what string) {
	t.Helper()
	select {
	case <-g.started:
	case <-time.After(timeout):
		t.Fatalf("%s: work did not start within %s", what, timeout)
	}
}

func TestActions(t *testing.T) {
	t.Run("CLI-02/queue", func(t *testing.T) {
		e := newEnv(t)
		network := ref("network", 1)

		// An action sharing only a queuing ref is created running and
		// works after the earlier action finished.
		first := e.queued(t, "attach_to_network", []actions.Ref{ref("server", 1), network}, []actions.Ref{ref("server", 1)})
		second := e.queued(t, "attach_to_network", []actions.Ref{ref("server", 2), network}, []actions.Ref{ref("server", 2)})
		if got := e.status(t, second.ID); got != actions.StatusRunning {
			t.Errorf("queued action: status %q, want running", got)
		}
		g := newGate(t)
		e.m.Run(first.ID, g.work)
		g.waitStarted(t, "first action")
		var firstAtSecond string
		secondDone := make(chan struct{})
		e.m.Run(second.ID, func(context.Context, func(int)) error {
			defer close(secondDone)
			a, err := e.m.Get(e.project, first.ID)
			if err == nil {
				firstAtSecond = a.Status
			}
			return nil
		})
		g.open()
		select {
		case <-secondDone:
		case <-time.After(timeout):
			t.Fatalf("queued action did not run within %s after the first finished", timeout)
		}
		if firstAtSecond != actions.StatusSuccess {
			t.Errorf("first action when the queued work started: %q, want success", firstAtSecond)
		}
		e.waitIdle(t, "two actions on one network")

		// Three actions on one ref run in order of creation, whatever the
		// order of Run.
		lb := ref("load_balancer", 1)
		var mu sync.Mutex
		var order []int64
		var ids []int64
		for range 3 {
			ids = append(ids, e.queued(t, "add_target", []actions.Ref{lb}, nil).ID)
		}
		for _, id := range slices.Backward(ids) {
			e.m.Run(id, func(context.Context, func(int)) error {
				mu.Lock()
				order = append(order, id)
				mu.Unlock()
				return nil
			})
		}
		e.waitIdle(t, "three actions on one load balancer")
		mu.Lock()
		if !slices.Equal(order, ids) {
			t.Errorf("work order %v, want the order of creation %v", order, ids)
		}
		mu.Unlock()

		// Actions without a shared ref run at the same time: each waits
		// for the other to have started.
		a := e.queued(t, "add_route", []actions.Ref{ref("network", 2)}, nil)
		b := e.queued(t, "add_route", []actions.Ref{ref("network", 3)}, nil)
		ga, gb := newGate(t), newGate(t)
		both := func(own, other *gate) func(context.Context, func(int)) error {
			return func(ctx context.Context, progress func(int)) error {
				close(own.started)
				select {
				case <-other.started:
					return nil
				case <-time.After(timeout):
					return errors.New("the other action did not run at the same time")
				}
			}
		}
		e.m.Run(a.ID, both(ga, gb))
		e.m.Run(b.ID, both(gb, ga))
		e.waitIdle(t, "two actions on different networks")
		for _, id := range []int64{a.ID, b.ID} {
			if got := e.status(t, id); got != actions.StatusSuccess {
				t.Errorf("action %d on its own network: %q, want success (both run at the same time)", id, got)
			}
		}

		// More queued actions than workers all finish, and an unrelated
		// action still runs while they wait.
		shared := ref("server", 10)
		holder := e.queued(t, "attach", []actions.Ref{ref("volume", 10), shared}, []actions.Ref{ref("volume", 10)})
		hg := newGate(t)
		e.m.Run(holder.ID, hg.work)
		hg.waitStarted(t, "holder")
		var waiting []int64
		for i := range manyActions {
			w := e.queued(t, "assign", []actions.Ref{ref("floating_ip", int64(20+i)), shared}, []actions.Ref{ref("floating_ip", int64(20+i))})
			waiting = append(waiting, w.ID)
			e.m.Run(w.ID, func(context.Context, func(int)) error { return nil })
		}
		free := e.queued(t, "poweron", []actions.Ref{ref("server", 99)}, nil)
		fg := newGate(t)
		fg.open()
		e.m.Run(free.ID, fg.work)
		fg.waitStarted(t, fmt.Sprintf("unrelated action while %d actions wait", manyActions))
		hg.open()
		e.waitIdle(t, fmt.Sprintf("%d queued actions", manyActions))
		for _, id := range waiting {
			if got := e.status(t, id); got != actions.StatusSuccess {
				t.Errorf("queued action %d: %q, want success", id, got)
			}
		}
	})

	t.Run("CLI-02/refuse", func(t *testing.T) {
		e := newEnv(t)
		server1, server2, network := ref("server", 1), ref("server", 2), ref("network", 1)

		running, err := e.start("attach_to_network", []actions.Ref{server1, network})
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
		g := newGate(t)
		e.m.Run(running.ID, g.work)
		g.waitStarted(t, "running action")

		if _, err := e.startQueued("attach_to_network", []actions.Ref{server1, ref("network", 2)}, []actions.Ref{server1}); !errors.Is(err, actions.ErrLocked) {
			t.Errorf("StartQueued refusing a ref of a running action: %v, want ErrLocked", err)
		}
		queued := e.queued(t, "attach_to_network", []actions.Ref{server2, network}, []actions.Ref{server2})
		e.m.Run(queued.ID, func(context.Context, func(int)) error { return nil })
		if _, err := e.startQueued("change_alias_ips", []actions.Ref{server2, ref("network", 3)}, []actions.Ref{server2}); !errors.Is(err, actions.ErrLocked) {
			t.Errorf("StartQueued refusing a ref of a queued action: %v, want ErrLocked", err)
		}
		if _, err := e.start("change_ip_range", []actions.Ref{network}); !errors.Is(err, actions.ErrLocked) {
			t.Errorf("Start on a ref of the running action: %v, want ErrLocked", err)
		}
		if _, err := e.start("poweroff", []actions.Ref{server2}); !errors.Is(err, actions.ErrLocked) {
			t.Errorf("Start on a ref held only by a queued action: %v, want ErrLocked", err)
		}

		g.open()
		e.waitIdle(t, "running and queued action")
	})

	t.Run("SRV-13", func(t *testing.T) {
		server, volume, network, lb := ref("server", 1), ref("volume", 1), ref("network", 1), ref("load_balancer", 1)
		cases := []struct {
			name  string
			start func(e *env) ([]*actions.Action, error)
		}{
			{"Start", func(e *env) ([]*actions.Action, error) {
				a, err := e.start("poweron", []actions.Ref{server})
				return []*actions.Action{a}, err
			}},
			{"StartAll", func(e *env) ([]*actions.Action, error) {
				return e.startAll([]actions.Ref{server}, []actions.Spec{
					{Command: "add_target", Resources: []actions.Ref{lb, server}},
					{Command: "shutdown", Resources: []actions.Ref{server}},
				})
			}},
			{"StartQueued", func(e *env) ([]*actions.Action, error) {
				a, err := e.startQueued("poweroff", []actions.Ref{server, volume}, []actions.Ref{server})
				return []*actions.Action{a}, err
			}},
			{"StartAside", func(e *env) ([]*actions.Action, error) {
				a, err := e.aside("attach_to_network", []actions.Ref{server, network}, []actions.Ref{server})
				return []*actions.Action{a}, err
			}},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				e := newEnv(t)
				backup, g := e.running(t, "background create_image", func() (*actions.Action, error) {
					return e.background("create_image", []actions.Ref{server})
				})
				later, err := c.start(e)
				if err != nil {
					t.Fatalf("%s on the server of a running background action: %v, want an action", c.name, err)
				}
				seen := make([]string, len(later))
				for i, a := range later {
					e.m.Run(a.ID, e.statusAtStart(backup.ID, &seen[i]))
				}
				g.open()
				e.waitIdle(t, "background action and "+c.name)
				for i, a := range later {
					if seen[i] != actions.StatusSuccess {
						t.Errorf("%s action %s: background action %q when its work started, want success", c.name, a.Command, seen[i])
					}
					if got := e.status(t, a.ID); got != actions.StatusSuccess {
						t.Errorf("%s action %s: %q, want success", c.name, a.Command, got)
					}
				}
			})
		}
	})

	t.Run("API-13", func(t *testing.T) {
		e := newEnv(t)
		server1, server2 := ref("server", 1), ref("server", 2)

		_, g1 := e.running(t, "poweroff", func() (*actions.Action, error) {
			return e.start("poweroff", []actions.Ref{server1})
		})
		if _, err := e.background("create_image", []actions.Ref{server1}); !errors.Is(err, actions.ErrLocked) {
			t.Errorf("StartBackground on a server with a running action: %v, want ErrLocked", err)
		}

		_, g2 := e.running(t, "background create_image", func() (*actions.Action, error) {
			return e.background("create_image", []actions.Ref{server2})
		})
		first, err := e.start("poweron", []actions.Ref{server2})
		if err != nil {
			t.Fatalf("Start behind a background action: %v, want an action", err)
		}
		e.m.Run(first.ID, func(context.Context, func(int)) error { return nil })
		if _, err := e.start("poweroff", []actions.Ref{server2}); !errors.Is(err, actions.ErrLocked) {
			t.Errorf("second Start while a user's action waits behind a background action: %v, want ErrLocked", err)
		}

		g1.open()
		g2.open()
		e.waitIdle(t, "running, background and waiting action")
	})

	t.Run("CLI-02/aside", func(t *testing.T) {
		e := newEnv(t)
		var mu sync.Mutex
		var order []int64
		record := func(id int64) {
			mu.Lock()
			order = append(order, id)
			mu.Unlock()
		}

		// Behind a StartQueued that only queues on the server: the aside
		// action and a later sibling run in order of creation.
		server1 := ref("server", 1)
		attach, err := e.startQueued("attach", []actions.Ref{ref("volume", 1), server1}, []actions.Ref{ref("volume", 1)})
		if err != nil {
			t.Fatalf("StartQueued attach: %v", err)
		}
		g := newGate(t)
		e.m.Run(attach.ID, func(ctx context.Context, progress func(int)) error {
			err := g.work(ctx, progress)
			record(attach.ID)
			return err
		})
		g.waitStarted(t, "attach")
		network, err := e.aside("attach_to_network", []actions.Ref{server1, ref("network", 1)}, []actions.Ref{server1})
		if err != nil {
			t.Fatalf("StartAside behind a StartQueued that only queues on the server: %v, want an action", err)
		}
		if network.Status != actions.StatusRunning {
			t.Errorf("StartAside: status %q, want running", network.Status)
		}
		assign := e.queued(t, "assign", []actions.Ref{ref("floating_ip", 1), server1}, []actions.Ref{ref("floating_ip", 1)})
		for _, id := range []int64{assign.ID, network.ID} {
			e.m.Run(id, func(context.Context, func(int)) error {
				record(id)
				return nil
			})
		}

		// Behind a StartAll whose lock does not name the server.
		server2, lb := ref("server", 2), ref("load_balancer", 1)
		batch, err := e.startAll([]actions.Ref{lb}, []actions.Spec{{Command: "add_target", Resources: []actions.Ref{lb, server2}}})
		if err != nil {
			t.Fatalf("StartAll add_target: %v", err)
		}
		bg := newGate(t)
		e.m.Run(batch[0].ID, bg.work)
		bg.waitStarted(t, "add_target")
		alias, err := e.aside("change_alias_ips", []actions.Ref{server2, ref("network", 2)}, []actions.Ref{server2})
		if err != nil {
			t.Fatalf("StartAside behind a StartAll without the server in lock: %v, want an action", err)
		}
		var targetAtAlias string
		e.m.Run(alias.ID, e.statusAtStart(batch[0].ID, &targetAtAlias))

		// Release the work above first: the pool has four workers and the
		// three holders below need to run beside it.
		g.open()
		bg.open()
		e.waitIdle(t, "aside actions and the actions they wait behind")

		// Locked while a running action holds the server as its own.
		holders := []struct {
			name  string
			start func(server actions.Ref) (*actions.Action, error)
		}{
			{"Start", func(server actions.Ref) (*actions.Action, error) {
				return e.start("poweroff", []actions.Ref{server})
			}},
			{"StartQueued refuse ref", func(server actions.Ref) (*actions.Action, error) {
				return e.startQueued("attach_to_network", []actions.Ref{server, ref("network", 3)}, []actions.Ref{server})
			}},
			{"StartAside", func(server actions.Ref) (*actions.Action, error) {
				return e.aside("attach_to_network", []actions.Ref{server, ref("network", 4)}, []actions.Ref{server})
			}},
		}
		var gates []*gate
		for i, h := range holders {
			server := ref("server", int64(10+i))
			_, hg := e.running(t, "running "+h.name, func() (*actions.Action, error) { return h.start(server) })
			gates = append(gates, hg)
			if _, err := e.aside("detach_from_network", []actions.Ref{server, ref("network", 5)}, []actions.Ref{server}); !errors.Is(err, actions.ErrLocked) {
				t.Errorf("StartAside while a running %s holds the server: %v, want ErrLocked", h.name, err)
			}
		}

		for _, hg := range gates {
			hg.open()
		}
		e.waitIdle(t, "holders")
		mu.Lock()
		if want := []int64{attach.ID, network.ID, assign.ID}; !slices.Equal(order, want) {
			t.Errorf("work order %v, want the order of creation %v", order, want)
		}
		mu.Unlock()
		if targetAtAlias != actions.StatusSuccess {
			t.Errorf("add_target when change_alias_ips started: %q, want success", targetAtAlias)
		}
		for _, id := range []int64{network.ID, assign.ID, alias.ID} {
			if got := e.status(t, id); got != actions.StatusSuccess {
				t.Errorf("action %d: %q, want success", id, got)
			}
		}
	})

	t.Run("CLI-04", func(t *testing.T) {
		e := newEnv(t)

		// Storage box work of every kind, each on a box of its own, held up
		// as by a storage VM that takes minutes.
		held := newGate(t)
		begun := make(chan struct{}, manyActions)
		for i := range manyActions {
			id := int64(1 + i)
			command, resources := "change_protection", []actions.Ref{ref("storage_box", id)}
			switch i % 3 {
			case 1:
				command, resources = "create_snapshot", append(resources, ref("storage_box_snapshot", id))
			case 2:
				command, resources = "create_subaccount", append(resources, ref("storage_box_subaccount", id))
			}
			a, err := e.start(command, resources)
			if err != nil {
				t.Fatalf("Start %s %d: %v", command, id, err)
			}
			e.m.Run(a.ID, func(ctx context.Context, _ func(int)) error {
				begun <- struct{}{}
				select {
				case <-held.release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
		}
		// At least heldWorkers of them run; the others wait for a worker.
		for n := range heldWorkers {
			select {
			case <-begun:
			case <-time.After(timeout):
				t.Fatalf("%d storage box actions began within %s, want %d", n, timeout, heldWorkers)
			}
		}

		target := e.queued(t, "add_target", []actions.Ref{ref("load_balancer", 1), ref("server", 1)}, nil)
		done := make(chan struct{})
		e.m.Run(target.ID, func(context.Context, func(int)) error {
			close(done)
			return nil
		})
		select {
		case <-done:
		case <-time.After(asideTimeout):
			t.Fatalf("add_target did not run within %s while %d storage box actions are held up", asideTimeout, manyActions)
		}
		held.open()
		e.waitIdle(t, "add_target and the storage box actions")
		if got := e.status(t, target.ID); got != actions.StatusSuccess {
			t.Errorf("add_target: %q, want success", got)
		}
	})
}
