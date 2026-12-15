//go:build linux

package qmp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

// Event is an asynchronous QMP event.
type Event struct {
	Name string
	Data json.RawMessage
	Time time.Time
}

// ErrClosed is returned when the connection ended (also after ECONNRESET following quit).
var ErrClosed = errors.New("qmp: connection closed")

// Error is an {"error":...} reply.
type Error struct{ Class, Desc string }

func (e *Error) Error() string { return "qmp: " + e.Class + ": " + e.Desc }

// Conn is a QMP connection.
type Conn struct {
	nc   net.Conn
	done chan struct{}

	mu      sync.Mutex
	nextID  int
	pending map[int]chan reply
	waiters map[*Waiter]struct{}
	wmu     sync.Mutex // serialises writes
}

type reply struct {
	ret json.RawMessage
	err *Error
}

type message struct {
	ID     *int            `json:"id"`
	Return json.RawMessage `json:"return"`
	Error  *struct {
		Class string `json:"class"`
		Desc  string `json:"desc"`
	} `json:"error"`
	Event     string          `json:"event"`
	Data      json.RawMessage `json:"data"`
	Timestamp *struct {
		Seconds      int64 `json:"seconds"`
		Microseconds int64 `json:"microseconds"`
	} `json:"timestamp"`
}

// Dial connects to the QMP socket, reads the greeting and sends qmp_capabilities.
func Dial(ctx context.Context, socket string) (*Conn, error) {
	var d net.Dialer
	nc, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = nc.SetDeadline(dl)
	}
	r := bufio.NewReader(nc)
	line, err := r.ReadBytes('\n')
	if err != nil {
		_ = nc.Close()
		return nil, fmt.Errorf("qmp: greeting: %w", err)
	}
	var g struct {
		QMP *json.RawMessage `json:"QMP"`
	}
	if json.Unmarshal(line, &g) != nil || g.QMP == nil {
		_ = nc.Close()
		return nil, fmt.Errorf("qmp: unexpected greeting %q", line)
	}
	if _, err := nc.Write([]byte(`{"execute":"qmp_capabilities","id":0}` + "\n")); err != nil {
		_ = nc.Close()
		return nil, err
	}
	for {
		line, err = r.ReadBytes('\n')
		if err != nil {
			_ = nc.Close()
			return nil, fmt.Errorf("qmp: capabilities: %w", err)
		}
		var m message
		if json.Unmarshal(line, &m) != nil || m.Event != "" {
			continue
		}
		if m.Error != nil {
			_ = nc.Close()
			return nil, &Error{m.Error.Class, m.Error.Desc}
		}
		break
	}
	_ = nc.SetDeadline(time.Time{})
	c := &Conn{nc: nc, done: make(chan struct{}), pending: map[int]chan reply{}, waiters: map[*Waiter]struct{}{}}
	go c.read(r)
	return c, nil
}

func (c *Conn) read(r *bufio.Reader) {
	defer func() {
		_ = c.nc.Close()
		close(c.done)
	}()
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		if m.Event != "" {
			ev := Event{Name: m.Event, Data: m.Data}
			if m.Timestamp != nil {
				ev.Time = time.Unix(m.Timestamp.Seconds, m.Timestamp.Microseconds*1000)
			}
			c.mu.Lock()
			for w := range c.waiters {
				if w.name == m.Event && (w.match == nil || w.match(ev)) {
					select {
					case w.ch <- ev:
					default:
					}
				}
			}
			c.mu.Unlock()
			continue
		}
		if m.ID == nil {
			continue
		}
		c.mu.Lock()
		ch := c.pending[*m.ID]
		delete(c.pending, *m.ID)
		c.mu.Unlock()
		if ch == nil {
			continue
		}
		rp := reply{ret: m.Return}
		if m.Error != nil {
			rp.err = &Error{m.Error.Class, m.Error.Desc}
		}
		ch <- rp
	}
}

// Execute runs cmd with args (nil: none) and decodes "return" into out (nil: ignored);
// an {"error":...} reply is *Error. Events arriving before the reply go to waiters.
func (c *Conn) Execute(ctx context.Context, cmd string, args, out any) error {
	req := map[string]any{"execute": cmd}
	if args != nil {
		req["arguments"] = args
	}
	ch := make(chan reply, 1)
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return ErrClosed
	default:
	}
	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()
	req["id"] = id
	forget := func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}
	b, err := json.Marshal(req)
	if err != nil {
		forget()
		return err
	}
	c.wmu.Lock()
	dl, _ := ctx.Deadline() // zero time: no deadline
	_ = c.nc.SetWriteDeadline(dl)
	_, err = c.nc.Write(append(b, '\n'))
	c.wmu.Unlock()
	if err != nil {
		forget()
		select {
		case <-c.done:
			return ErrClosed
		default:
			return err
		}
	}
	select {
	case rp := <-ch:
		if rp.err != nil {
			return rp.err
		}
		if out != nil {
			return json.Unmarshal(rp.ret, out)
		}
		return nil
	case <-c.done:
		// the reply may have been delivered just before the end
		select {
		case rp := <-ch:
			if rp.err != nil {
				return rp.err
			}
			if out != nil {
				return json.Unmarshal(rp.ret, out)
			}
			return nil
		default:
		}
		return ErrClosed
	case <-ctx.Done():
		forget()
		return ctx.Err()
	}
}

// Waiter waits for one event registered with Watch.
type Waiter struct {
	c     *Conn
	name  string
	match func(Event) bool
	ch    chan Event
}

// Watch registers interest in event name (match nil: any) before a command is sent.
func (c *Conn) Watch(name string, match func(Event) bool) *Waiter {
	w := &Waiter{c: c, name: name, match: match, ch: make(chan Event, 16)}
	c.mu.Lock()
	c.waiters[w] = struct{}{}
	c.mu.Unlock()
	return w
}

// Wait returns the next matching event; ErrClosed when the socket ends first.
func (w *Waiter) Wait(ctx context.Context) (Event, error) {
	select {
	case ev := <-w.ch:
		return ev, nil
	default:
	}
	select {
	case ev := <-w.ch:
		return ev, nil
	case <-w.c.done:
		select {
		case ev := <-w.ch:
			return ev, nil
		default:
		}
		return Event{}, ErrClosed
	case <-ctx.Done():
		return Event{}, ctx.Err()
	}
}

// Cancel removes the waiter.
func (w *Waiter) Cancel() {
	w.c.mu.Lock()
	delete(w.c.waiters, w)
	w.c.mu.Unlock()
}

// Done is closed when the connection ends (QEMU exited).
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close closes the connection.
func (c *Conn) Close() error {
	err := c.nc.Close()
	<-c.done
	return err
}
