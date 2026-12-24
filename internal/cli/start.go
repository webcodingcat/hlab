package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/webcodingcat/hlab/internal/cloudstatus"
	"github.com/webcodingcat/hlab/internal/sysint"
)

const (
	startPoll         = 250 * time.Millisecond
	defaultStartGrace = 30 * time.Second
)

// cloudStart starts the cloud and shows the steps of the start until the
// cloud runs or the start ends. A stop in progress is waited out first, a
// start in progress is followed. Ctrl+C ends only the display.
func cloudStart(c *call) error {
	w := &startWatch{c: c}
	state, err := w.until(func(st string) bool { return st != sysint.StateStopping })
	if err != nil {
		return err
	}
	switch state {
	case sysint.StateRunning:
		return w.running(cloudstatus.File{})
	case sysint.StateStopped:
		var params []string
		if c.flags[discardParam] == "true" {
			params = append(params, discardParam)
		}
		w.requested = time.Now()
		if err := c.io.Service.Start(c.ctx, params...); err != nil {
			return err
		}
	default:
		w.follow = true
	}
	return w.watch()
}

// startWatch follows one start.
type startWatch struct {
	c         *call
	requested time.Time // the start request; zero when following a start
	follow    bool
	printed   int    // steps printed
	open      string // the download step whose line is open, in place
	shown     string // progress shown on the open line
}

// until polls the service state until done holds and returns that state.
func (w *startWatch) until(done func(string) bool) (string, error) {
	for {
		state, err := w.c.io.Service.State(w.c.ctx)
		if err != nil {
			return "", w.interrupted(err)
		}
		if done(state) {
			return state, nil
		}
		if err := w.sleep(); err != nil {
			return "", err
		}
	}
}

func (w *startWatch) sleep() error {
	select {
	case <-w.c.ctx.Done():
		return w.interrupted(w.c.ctx.Err())
	case <-time.After(startPoll):
		return nil
	}
}

// interrupted turns the end of the context into the message of Ctrl+C.
func (w *startWatch) interrupted(err error) error {
	if w.c.ctx.Err() == nil {
		return err
	}
	w.closeLine()
	if w.requested.IsZero() && !w.follow {
		return errors.New("stopped waiting; the cloud was not started, it is still stopping")
	}
	return errors.New("stopped watching; the cloud goes on starting, `hlab cloud status` shows its state")
}

// watch polls until the cloud runs or the start ends.
func (w *startWatch) watch() error {
	grace := w.c.io.StartGrace
	if grace == 0 {
		grace = defaultStartGrace
	}
	began := time.Now()
	for {
		state, err := w.c.io.Service.State(w.c.ctx)
		if err != nil {
			return w.interrupted(err)
		}
		f, ok := w.status()
		if ok {
			w.show(f)
		}
		switch {
		case state == sysint.StateRunning:
			return w.running(f)
		case state == sysint.StateStopped && ok && f.State == "refused" && f.Problem != nil:
			w.closeLine()
			return errors.New("the cloud refused to start: " + f.Problem.Message)
		case state == sysint.StateStopped && ok && f.State == sysint.StateStopped && f.Error != "":
			w.closeLine()
			return errors.New("the cloud failed to start: " + f.Error)
		case state == sysint.StateStopped && time.Since(began) > grace:
			w.closeLine()
			return errors.New("the service stopped before the cloud started; `hlab logs` shows why")
		}
		if state != sysint.StateStopped {
			began = time.Now()
		}
		if err := w.sleep(); err != nil {
			return err
		}
	}
}

// status reads the status file of this start; a file written before the
// request belongs to an earlier start.
func (w *startWatch) status() (cloudstatus.File, bool) {
	path := w.c.io.StatusFile
	if path == "" {
		return cloudstatus.File{}, false
	}
	if !w.follow {
		if fi, err := os.Stat(path); err != nil || fi.ModTime().Before(w.requested) {
			return cloudstatus.File{}, false
		}
	}
	return cloudstatus.Read(path)
}

func (w *startWatch) running(f cloudstatus.File) error {
	if f.State == "" {
		f, _ = w.status()
	} else {
		w.show(f)
	}
	w.closeLine()
	f.State, f.Download = sysint.StateRunning, nil
	return w.c.out(f, "the cloud is running\n")
}

// writer is where the steps go: stdout, or stderr with --output json.
func (w *startWatch) writer() io.Writer {
	if w.c.json {
		return w.c.io.Stderr
	}
	return w.c.io.Stdout
}

// show prints the steps not yet printed and the progress of a download.
func (w *startWatch) show(f cloudstatus.File) {
	out := w.writer()
	inPlace := !w.c.json && w.c.io.OutIsTerminal != nil && w.c.io.OutIsTerminal(w.c.io.Stdout)
	for ; w.printed < len(f.Steps); w.printed++ {
		w.closeLine()
		step := f.Steps[w.printed]
		if inPlace && strings.HasPrefix(step, "downloading ") {
			w.open, w.shown = step, step
			_, _ = fmt.Fprint(out, step)
			continue
		}
		_, _ = fmt.Fprintln(out, step)
	}
	if w.open != "" && f.Download != nil && strings.Contains(w.open, f.Download.Name) {
		line := w.open + " " + progressText(*f.Download)
		if line != w.shown {
			w.shown = line
			_, _ = fmt.Fprint(out, "\r"+line)
		}
	}
}

// closeLine ends the line of a download shown in place.
func (w *startWatch) closeLine() {
	if w.open != "" {
		_, _ = fmt.Fprintln(w.writer())
		w.open = ""
	}
}

func progressText(d cloudstatus.Download) string {
	const mb = 1 << 20
	if d.Total <= 0 {
		return fmt.Sprintf("%d MB", d.Done/mb)
	}
	return fmt.Sprintf("%d%% (%d of %d MB)", d.Done*100/d.Total, d.Done/mb, d.Total/mb)
}
