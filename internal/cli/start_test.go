package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/webcodingcat/hlab/internal/cli"
	"github.com/webcodingcat/hlab/internal/sysint"
)

// startSteps are the steps hlabd reports in the scripts of these tests.
var startSteps = []string{"checking the host", "opening the state", "starting the appliance"}

// startingDoc is a status file of a start with steps and an optional
// running download.
func startingDoc(steps []string, download map[string]any) string {
	v := map[string]any{"state": "starting", "steps": steps}
	if download != nil {
		v["download"] = download
	}
	return statusDoc(v)
}

// stepPhases reports startSteps one more per phase and ends in a start
// that lasts until the test finishes it.
func stepPhases() []phase {
	var out []phase
	for i := range startSteps {
		polls := 2
		if i == len(startSteps)-1 {
			polls = forever
		}
		out = append(out, phase{sysint.StateStarting, polls, startingDoc(startSteps[:i+1], nil)})
	}
	return out
}

var runningWithSteps = statusDoc(map[string]any{"state": "running", "steps": startSteps})

// startRun is a `hlab cloud start` running in the background.
type startRun struct {
	stdout, stderr syncBuffer
	done           chan int
}

func runStart(ctx context.Context, t *testing.T, h *hlab, with func(*cli.IO), args ...string) *startRun {
	t.Helper()
	r := &startRun{done: make(chan int, 1)}
	go func() {
		r.done <- h.runOut(ctx, t, &r.stdout, &r.stderr, with, append([]string{"cloud", "start"}, args...)...)
	}()
	return r
}

// wait returns the exit code, failing the test after limit.
func (r *startRun) wait(t *testing.T, what string, limit time.Duration) int {
	t.Helper()
	select {
	case code := <-r.done:
		return code
	case <-time.After(limit):
		t.Fatalf("%s: hlab cloud start did not end within %s; stdout %q, stderr %q", what, limit, r.stdout.String(), r.stderr.String())
		return -1
	}
}

// waitFor waits up to 10 s until out contains every one of want.
func waitFor(t *testing.T, what string, out *syncBuffer, want ...string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		missing := slices.IndexFunc(want, func(w string) bool { return !strings.Contains(out.String(), w) })
		if missing < 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: output %q does not contain %q after 10 s", what, out.String(), want[missing])
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// inOrder reports whether out shows each of want on its own line, in this
// order.
func inOrder(out string, want ...string) bool {
	lines := nonEmptyLines(out)
	i := 0
	for _, l := range lines {
		if i < len(want) && strings.Contains(l, want[i]) {
			i++
		}
	}
	return i == len(want)
}

func TestCloudStart(t *testing.T) {
	t.Run("LIFE_11_Steps", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			state string
			setup func(svc *scriptedService)
			start bool // the service is started once
			steps bool // the steps of a start are shown
		}{
			{"from stopped", sysint.StateStopped, func(svc *scriptedService) { svc.onStart = stepPhases() }, true, true},
			{"already starting", sysint.StateStarting, func(svc *scriptedService) { svc.queue = stepPhases() }, false, true},
			{"already running", sysint.StateRunning, func(*scriptedService) {}, false, false},
			{"stopping", sysint.StateStopping, func(svc *scriptedService) {
				svc.queue = []phase{{sysint.StateStopping, 3, ""}, {sysint.StateStopped, forever, statusStopped}}
				svc.onStart = stepPhases()
			}, true, true},
		} {
			t.Run(c.name, func(t *testing.T) {
				svc := newScriptedService(t, c.state)
				c.setup(svc)
				h := whenRunning(newHlab(t), svc)
				began := time.Now()
				r := runStart(context.Background(), t, h, svc.with(t.TempDir()))
				if c.steps {
					// The steps show while the start still runs.
					waitFor(t, c.name+": steps during the start", &r.stdout, startSteps...)
					if got := svc.current(); got != sysint.StateStarting {
						t.Errorf("%s: the steps were printed with the service %q, want while starting", c.name, got)
					}
					svc.finish(sysint.StateRunning, runningWithSteps)
				}
				code := r.wait(t, c.name, 10*time.Second)
				if code != 0 {
					t.Errorf("%s: hlab cloud start: exit %d, stderr %q", c.name, code, r.stderr.String())
				}
				want := []string{"the cloud is running"}
				if c.steps {
					want = append(slices.Clone(startSteps), want...)
				}
				if !inOrder(r.stdout.String(), want...) {
					t.Errorf("%s: hlab cloud start printed %q, want the lines %q in this order", c.name, r.stdout.String(), want)
				}
				if !c.steps {
					if d := time.Since(began); d > 2*time.Second {
						t.Errorf("%s: hlab cloud start took %s, want it to say so at once", c.name, d)
					}
					if strings.Contains(r.stdout.String(), startSteps[0]) {
						t.Errorf("%s: hlab cloud start printed steps %q of no start", c.name, r.stdout.String())
					}
				}
				wantStarts := 0
				if c.start {
					wantStarts = 1
				}
				if starts := svc.takeStarts(); len(starts) != wantStarts {
					t.Errorf("%s: the service was started %d times, want %d", c.name, len(starts), wantStarts)
				}
				if n := svc.stopCount(); n != 0 {
					t.Errorf("%s: hlab cloud start stopped the service %d times", c.name, n)
				}
			})
		}
	})

	t.Run("LIFE_11_Downloads", func(t *testing.T) {
		const name = "appliance image debian-13"
		const step = "downloading " + name
		const total = 400 << 20
		steps := []string{"checking the host", step}
		after := append(slices.Clone(steps), "starting the appliance")
		script := []phase{{sysint.StateStarting, 2, startingDoc(steps[:1], nil)}}
		for _, done := range []int64{0, 100 << 20, 250 << 20, total} {
			script = append(script, phase{sysint.StateStarting, 2,
				startingDoc(steps, map[string]any{"name": name, "done": done, "total": total})})
		}
		script = append(script,
			phase{sysint.StateStarting, 2, startingDoc(after, nil)},
			phase{sysint.StateRunning, forever, statusDoc(map[string]any{"state": "running", "steps": after})})

		for _, terminal := range []bool{true, false} {
			what := "not a terminal"
			if terminal {
				what = "terminal"
			}
			t.Run(what, func(t *testing.T) {
				svc := newScriptedService(t, sysint.StateStopped)
				svc.onStart = slices.Clone(script)
				h := whenRunning(newHlab(t), svc)
				var asked []io.Writer
				with := func(sys *cli.IO) {
					svc.with(t.TempDir())(sys)
					sys.OutIsTerminal = func(w io.Writer) bool {
						asked = append(asked, w)
						return terminal
					}
				}
				r := runStart(context.Background(), t, h, with)
				code := r.wait(t, what, 20*time.Second)
				out := r.stdout.String()
				if code != 0 {
					t.Fatalf("%s: hlab cloud start: exit %d, stderr %q", what, code, r.stderr.String())
				}
				if !inOrder(out, append(slices.Clone(after), "the cloud is running")...) {
					t.Errorf("%s: hlab cloud start printed %q, want the steps %q in order and then that the cloud runs", what, out, after)
				}
				lines := 0
				for _, l := range strings.Split(out, "\n") {
					if strings.Contains(l, name) {
						lines++
						// The progress updates in place: carriage returns
						// separate the states of the download.
						updates := 0
						for _, part := range strings.Split(l, "\r") {
							if strings.Contains(part, name) {
								updates++
							}
						}
						if terminal && updates < 2 {
							t.Errorf("%s: the download line %q was not updated in place", what, l)
						}
						if !terminal && strings.Contains(l, "\r") {
							t.Errorf("%s: the download line %q holds a carriage return outside a terminal", what, l)
						}
					}
				}
				if lines != 1 {
					t.Errorf("%s: hlab cloud start printed the download on %d lines, want one: %q", what, lines, out)
				}
				if terminal && len(asked) == 0 {
					t.Errorf("%s: hlab cloud start did not ask whether its output is a terminal", what)
				}
			})
		}
	})

	t.Run("LIFE_11_Failed", func(t *testing.T) {
		const failure = "the appliance did not answer within 2 minutes"
		const refusal = "the state was written by a newer HLab version; start with hlab cloud start --discard-state to discard it"
		for _, c := range []struct {
			name   string
			script []phase
			reason []string
		}{
			{"failed start", []phase{
				{sysint.StateStarting, 2, startingDoc(startSteps[:1], nil)},
				{sysint.StateStarting, 2, startingDoc(startSteps, nil)},
				{sysint.StateStopping, 2, ""},
				{sysint.StateStopped, forever, statusDoc(map[string]any{"state": "stopped", "error": failure, "steps": startSteps})},
			}, []string{failure}},
			{"refused start", []phase{
				{sysint.StateStarting, 2, startingDoc(startSteps[:1], nil)},
				{sysint.StateStopped, forever, statusDoc(map[string]any{
					"state":   "refused",
					"problem": map[string]any{"code": "state_incompatible", "message": refusal, "fatal": true},
					"steps":   startSteps[:1],
				})},
			}, []string{refusal}},
			// The status file keeps the state of an hour ago; the grace
			// for a status is short in this test.
			{"service stopped without a status", []phase{
				{sysint.StateStarting, 2, ""},
				{sysint.StateStopped, forever, ""},
			}, []string{"the service stopped before the cloud started", "hlab logs"}},
		} {
			t.Run(c.name, func(t *testing.T) {
				svc := newScriptedService(t, sysint.StateStopped)
				svc.onStart = c.script
				h := whenRunning(newHlab(t), svc)
				with := func(sys *cli.IO) {
					svc.with(t.TempDir())(sys)
					sys.StartGrace = 500 * time.Millisecond
				}
				r := runStart(context.Background(), t, h, with)
				code := r.wait(t, c.name, 10*time.Second)
				if code != 1 {
					t.Errorf("%s: hlab cloud start: exit %d, want 1", c.name, code)
				}
				for _, want := range c.reason {
					if !strings.Contains(r.stderr.String(), want) {
						t.Errorf("%s: hlab cloud start: stderr %q does not contain the reason %q", c.name, r.stderr.String(), want)
					}
				}
				if strings.Contains(r.stdout.String(), "the cloud is running") {
					t.Errorf("%s: hlab cloud start printed %q, which says the cloud runs", c.name, r.stdout.String())
				}
			})
		}
	})

	t.Run("LIFE_11_Interrupt", func(t *testing.T) {
		svc := newScriptedService(t, sysint.StateStopped)
		svc.onStart = stepPhases()
		h := whenRunning(newHlab(t), svc)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := runStart(ctx, t, h, svc.with(t.TempDir()))
		waitFor(t, "steps before Ctrl+C", &r.stdout, startSteps[0])
		cancel()
		code := r.wait(t, "after Ctrl+C", 10*time.Second)
		if code != 1 {
			t.Errorf("hlab cloud start after Ctrl+C: exit %d, want 1", code)
		}
		if out := r.stdout.String() + r.stderr.String(); !strings.Contains(out, "the cloud goes on starting") {
			t.Errorf("hlab cloud start after Ctrl+C printed %q, want that the cloud goes on starting", out)
		}
		if n := svc.stopCount(); n != 0 {
			t.Errorf("hlab cloud start after Ctrl+C stopped the service %d times, want never", n)
		}
		if got := svc.current(); got != sysint.StateStarting {
			t.Errorf("after Ctrl+C the service is %q, want still starting", got)
		}
	})

	t.Run("LIFE_11_JSON", func(t *testing.T) {
		svc := newScriptedService(t, sysint.StateStopped)
		svc.onStart = stepPhases()
		h := whenRunning(newHlab(t), svc)
		r := runStart(context.Background(), t, h, svc.with(t.TempDir()), "--output", "json")
		waitFor(t, "steps on stderr", &r.stderr, startSteps...)
		svc.finish(sysint.StateRunning, runningWithSteps)
		code := r.wait(t, "--output json", 10*time.Second)
		if code != 0 {
			t.Fatalf("hlab cloud start --output json: exit %d, stderr %q", code, r.stderr.String())
		}
		if !inOrder(r.stderr.String(), startSteps...) {
			t.Errorf("hlab cloud start --output json: stderr %q, want the steps %q in order", r.stderr.String(), startSteps)
		}
		dec := json.NewDecoder(strings.NewReader(r.stdout.String()))
		var final map[string]any
		if err := dec.Decode(&final); err != nil {
			t.Fatalf("hlab cloud start --output json: stdout %q is no JSON object: %v", r.stdout.String(), err)
		}
		var more any
		if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
			t.Errorf("hlab cloud start --output json: stdout %q holds more than one JSON value", r.stdout.String())
		}
		if final["state"] != "running" {
			t.Errorf("hlab cloud start --output json: final object %v, want the state running", final)
		}
	})
}
