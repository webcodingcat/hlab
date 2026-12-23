package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/webcodingcat/hlab/tools/tmscreen/screen"
)

const poll = 300 * time.Millisecond

// qmp is one QMP connection; every command of tmscreen opens its own.
type qmp struct {
	conn  net.Conn
	r     *bufio.Reader
	tmp   string
	still bool // screenshots leave the pointer where it is
}

func dial(sock string) (*qmp, error) {
	c, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "tmscreen")
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	q := &qmp{conn: c, r: bufio.NewReader(c), tmp: tmp}
	if _, err := q.r.ReadString('\n'); err != nil { // greeting
		q.close()
		return nil, err
	}
	if err := q.do("qmp_capabilities", nil); err != nil {
		q.close()
		return nil, err
	}
	return q, nil
}

func (q *qmp) close() {
	_ = q.conn.Close()
	_ = os.RemoveAll(q.tmp)
}

// do sends one command and waits for its reply, skipping events.
func (q *qmp) do(execute string, args any) error {
	msg := map[string]any{"execute": execute}
	if args != nil {
		msg["arguments"] = args
	}
	b, _ := json.Marshal(msg)
	_ = q.conn.SetDeadline(time.Now().Add(15 * time.Second))
	if _, err := q.conn.Write(append(b, '\n')); err != nil {
		return err
	}
	for {
		line, err := q.r.ReadBytes('\n')
		if err != nil {
			return err
		}
		var rep struct {
			Return json.RawMessage `json:"return"`
			Error  *struct{ Desc string }
		}
		if json.Unmarshal(line, &rep) != nil {
			continue
		}
		if rep.Error != nil {
			return fmt.Errorf("qmp %s: %s", execute, rep.Error.Desc)
		}
		if rep.Return != nil {
			return nil
		}
	}
}

func (q *qmp) move(x, y int) error {
	return q.do("input-send-event", map[string]any{"events": []any{
		map[string]any{"type": "abs", "data": map[string]any{"axis": "x", "value": x * 32767 / 1280}},
		map[string]any{"type": "abs", "data": map[string]any{"axis": "y", "value": y * 32767 / 800}},
	}})
}

func (q *qmp) btn(button string, down bool) error {
	return q.do("input-send-event", map[string]any{"events": []any{
		map[string]any{"type": "btn", "data": map[string]any{"down": down, "button": button}},
	}})
}

// click moves the pointer to a pixel of the 1280x800 screen and presses a button ("left" or "right").
func (q *qmp) click(x, y int, button string) error {
	if err := q.move(x, y); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond) // the pointer arrives before the button
	if err := q.btn(button, true); err != nil {
		return err
	}
	time.Sleep(60 * time.Millisecond)
	return q.btn(button, false)
}

// doubleClick moves the pointer to a pixel of the 1280x800 screen and clicks the left button twice.
func (q *qmp) doubleClick(x, y int) error {
	if err := q.click(x, y, "left"); err != nil {
		return err
	}
	time.Sleep(60 * time.Millisecond)
	if err := q.btn("left", true); err != nil {
		return err
	}
	time.Sleep(60 * time.Millisecond)
	return q.btn("left", false)
}

// key sends one key combination of US qcodes, e.g. "alt-f4".
func (q *qmp) key(combo string) error {
	var keys []any
	start := 0
	for i := 0; i <= len(combo); i++ {
		if i == len(combo) || combo[i] == '-' {
			keys = append(keys, map[string]any{"type": "qcode", "data": combo[start:i]})
			start = i + 1
		}
	}
	return q.do("send-key", map[string]any{"keys": keys})
}

// screenshot moves the pointer to the left edge (no tooltip in the picture) and takes a 1280x800 screendump;
// a picture of another size (a blanked display) is retried until the deadline.
func (q *qmp) screenshot() (image.Image, error) {
	if !q.still {
		if err := q.move(0, 400); err != nil {
			return nil, err
		}
	}
	file := filepath.Join(q.tmp, "s.png")
	end := time.Now().Add(15 * time.Second)
	for {
		err := q.do("screendump", map[string]any{"filename": file, "format": "png"})
		if err == nil {
			var img image.Image
			if img, err = readPNG(file); err == nil {
				if err = screen.CheckSize(img); err == nil {
					return img, nil
				}
			}
		}
		if time.Now().After(end) {
			return nil, err
		}
		time.Sleep(poll)
	}
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return png.Decode(f)
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// waitFor polls screenshots every 0.3 s until ok is true or the deadline passes. It returns the last
// screenshot either way.
func (q *qmp) waitFor(d time.Duration, ok func(image.Image) bool) (image.Image, bool, error) {
	end := time.Now().Add(d)
	for {
		img, err := q.screenshot()
		if err != nil {
			return nil, false, err
		}
		if ok(img) {
			return img, true, nil
		}
		if time.Now().After(end) {
			return img, false, nil
		}
		time.Sleep(poll)
	}
}
