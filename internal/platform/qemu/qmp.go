//go:build linux

package qemu

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
)

// Event is an asynchronous QMP event.
type Event struct {
	Name string
	Data json.RawMessage
}

// QMPError is an error reply of QEMU.
type QMPError struct{ Class, Desc string }

func (e *QMPError) Error() string { return "qmp " + e.Class + ": " + e.Desc }

// QMP is a connection to the QMP socket of one QEMU process.
type QMP struct {
	conn net.Conn

	wmu sync.Mutex // serialises writes

	mu      sync.Mutex
	nextID  int
	pending map[string]chan qmpReply
	closed  bool
	err     error // why the connection ended
	queue   []Event
	wake    chan struct{}

	events chan Event
	done   chan struct{}
	quit   chan struct{} // closed by Close
	qonce  sync.Once
}

// errQMPClosed is wrapped by the errors of calls on a closed connection.
var errQMPClosed = errors.New("qmp connection closed")

type qmpReply struct {
	ret json.RawMessage
	err error
}

type qmpMessage struct {
	Return json.RawMessage `json:"return"`
	Error  *QMPError       `json:"error"`
	Event  string          `json:"event"`
	Data   json.RawMessage `json:"data"`
	ID     json.RawMessage `json:"id"`
}

// DialQMP connects, reads the greeting and sends qmp_capabilities.
func DialQMP(ctx context.Context, path string) (*QMP, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	// Abort the handshake when the context ends.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	r := bufio.NewReader(conn)
	fail := func(err error) (*QMP, error) {
		_ = conn.Close()
		stop()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return nil, fmt.Errorf("qmp %s: %w", path, err)
	}
	if _, err := r.ReadBytes('\n'); err != nil { // greeting
		return fail(err)
	}
	if _, err := conn.Write([]byte(`{"execute":"qmp_capabilities"}` + "\n")); err != nil {
		return fail(err)
	}
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return fail(err)
		}
		var m qmpMessage
		if json.Unmarshal(line, &m) != nil {
			return fail(errors.New("bad reply to qmp_capabilities"))
		}
		if m.Error != nil {
			return fail(m.Error)
		}
		if m.Return != nil {
			break
		}
	}
	if !stop() {
		_ = conn.Close()
		return nil, ctx.Err()
	}
	q := &QMP{
		conn:    conn,
		pending: map[string]chan qmpReply{},
		wake:    make(chan struct{}, 1),
		events:  make(chan Event),
		done:    make(chan struct{}),
		quit:    make(chan struct{}),
	}
	go q.read(r)
	go q.pump()
	return q, nil
}

func (q *QMP) read(r *bufio.Reader) {
	var rerr error
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			rerr = err
			break
		}
		var m qmpMessage
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		if m.Event != "" {
			q.mu.Lock()
			q.queue = append(q.queue, Event{Name: m.Event, Data: m.Data})
			q.mu.Unlock()
			select {
			case q.wake <- struct{}{}:
			default:
			}
			continue
		}
		var id string
		if json.Unmarshal(m.ID, &id) != nil {
			continue
		}
		q.mu.Lock()
		ch := q.pending[id]
		delete(q.pending, id)
		q.mu.Unlock()
		if ch == nil {
			continue
		}
		if m.Error != nil {
			ch <- qmpReply{err: m.Error}
		} else {
			ch <- qmpReply{ret: m.Return}
		}
	}
	q.mu.Lock()
	if q.err == nil {
		q.err = rerr
	}
	q.closed = true
	for id, ch := range q.pending {
		ch <- qmpReply{err: fmt.Errorf("%w: %w", errQMPClosed, q.err)}
		delete(q.pending, id)
	}
	q.mu.Unlock()
	close(q.done)
}

// pump delivers the buffered events in order and closes the channel after
// the connection ended and the buffer is empty; Close stops it early.
func (q *QMP) pump() {
	defer close(q.events)
	for {
		q.mu.Lock()
		var ev Event
		have := len(q.queue) > 0
		if have {
			ev = q.queue[0]
			q.queue = q.queue[1:]
		}
		q.mu.Unlock()
		if have {
			select {
			case q.events <- ev:
			case <-q.quit:
				return
			}
			continue
		}
		select {
		case <-q.wake:
		case <-q.quit:
			return
		case <-q.done:
			q.mu.Lock()
			n := len(q.queue)
			q.mu.Unlock()
			if n == 0 {
				return
			}
		}
	}
}

// Execute sends {"execute", "arguments" (omitted when args is nil), "id"}
// and waits for the reply with that id; reply (may be nil) receives
// "return"; an "error" reply is a *QMPError. Safe for concurrent use.
func (q *QMP) Execute(ctx context.Context, command string, args, reply any) error {
	q.mu.Lock()
	if q.closed {
		err := q.err
		q.mu.Unlock()
		return fmt.Errorf("%w: %w", errQMPClosed, err)
	}
	q.nextID++
	id := strconv.Itoa(q.nextID)
	ch := make(chan qmpReply, 1)
	q.pending[id] = ch
	q.mu.Unlock()

	req := map[string]any{"execute": command, "id": id}
	if args != nil {
		req["arguments"] = args
	}
	data, err := json.Marshal(req)
	if err == nil {
		q.wmu.Lock()
		_, err = q.conn.Write(append(data, '\n'))
		q.wmu.Unlock()
	}
	if err != nil {
		q.mu.Lock()
		delete(q.pending, id)
		q.mu.Unlock()
		return err
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return r.err
		}
		if reply != nil {
			return json.Unmarshal(r.ret, reply)
		}
		return nil
	case <-ctx.Done():
		q.mu.Lock()
		delete(q.pending, id)
		q.mu.Unlock()
		return ctx.Err()
	}
}

// Events delivers asynchronous events in arrival order; closed by Close.
func (q *QMP) Events() <-chan Event { return q.events }

// Close ends the connection; pending calls fail.
func (q *QMP) Close() error {
	q.mu.Lock()
	if q.err == nil {
		q.err = errors.New("closed")
	}
	q.mu.Unlock()
	q.qonce.Do(func() { close(q.quit) })
	err := q.conn.Close()
	<-q.done
	return err
}
