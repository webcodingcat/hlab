package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

const pkg = "github.com/webcodingcat/hlab/test/e2e"

// logLines builds a `go test -json` log as task prints it: one JSON event
// per line, with lines that are not JSON passed through as they are.
type logLines []string

// ev adds an event; test "" is a package event.
func (l *logLines) ev(action, pkgName, test string) {
	e := map[string]any{"Time": "2026-12-21T10:00:00Z", "Action": action, "Package": pkgName}
	if test != "" {
		e["Test"] = test
	}
	l.add(e)
}

// out adds an output event.
func (l *logLines) out(pkgName, test, text string) {
	e := map[string]any{"Time": "2026-12-21T10:00:00Z", "Action": "output", "Package": pkgName, "Output": text}
	if test != "" {
		e["Test"] = test
	}
	l.add(e)
}

func (l *logLines) add(e map[string]any) {
	b, err := json.Marshal(e)
	if err != nil {
		panic(err)
	}
	*l = append(*l, string(b))
}

func (l *logLines) raw(line string) { *l = append(*l, line) }

func (l logLines) String() string { return strings.Join(l, "\n") + "\n" }

// passes adds a test that runs and passes.
func (l *logLines) passes(pkgName, test string) {
	l.ev("run", pkgName, test)
	l.ev("pass", pkgName, test)
}

func code(n int) *int { return &n }

func TestReport(t *testing.T) {
	t.Run("TM_07_Report", func(t *testing.T) {
		cases := []struct {
			name   string
			log    func() logLines
			code   *int
			result string
			tests  map[string]Outcome
			reason map[string]string // skipped test: text the reason contains
			broken []string
			notes  []string
		}{
			{
				name: "all pass with exit 0",
				log: func() logLines {
					var l logLines
					l.ev("start", pkg, "")
					l.passes(pkg, "TestA")
					l.ev("run", pkg, "TestB")
					l.passes(pkg, "TestB/x")
					l.ev("pass", pkg, "TestB")
					l.ev("pass", pkg, "")
					return l
				},
				code:   code(0),
				result: "passed",
				tests:  map[string]Outcome{"TestA": Passed, "TestB/x": Passed},
			},
			{
				name: "failing leaf",
				log: func() logLines {
					var l logLines
					l.ev("start", pkg, "")
					l.ev("run", pkg, "TestG")
					l.passes(pkg, "TestG/a")
					l.ev("run", pkg, "TestG/b")
					l.out(pkg, "TestG/b", "    g_test.go:20: broken\n")
					l.ev("fail", pkg, "TestG/b")
					l.ev("fail", pkg, "TestG")
					l.ev("fail", pkg, "")
					return l
				},
				code:   code(1),
				result: "failed",
				tests:  map[string]Outcome{"TestG/a": Passed, "TestG/b": Failed},
			},
			{
				name: "skip carries the first line of its message",
				log: func() logLines {
					var l logLines
					l.ev("start", pkg, "")
					l.passes(pkg, "TestA")
					l.ev("run", pkg, "TestS")
					l.out(pkg, "TestS", "=== RUN   TestS\n")
					l.out(pkg, "TestS", "    s_test.go:5: TestS start 2026-12-21T10:00:00Z\n")
					l.out(pkg, "TestS", "    s_test.go:12: needs a second NIC\n")
					l.out(pkg, "TestS", "        details on a second line\n")
					l.out(pkg, "TestS", "--- SKIP: TestS (0.00s)\n")
					l.ev("skip", pkg, "TestS")
					l.ev("pass", pkg, "")
					return l
				},
				code:   code(0),
				result: "passed",
				tests:  map[string]Outcome{"TestA": Passed, "TestS": Skipped},
				reason: map[string]string{"TestS": "needs a second NIC"},
			},
			{
				name: "test file that does not compile",
				log: func() logLines {
					var l logLines
					l.add(map[string]any{"ImportPath": pkg + " [" + pkg + ".test]", "Action": "build-output", "Output": "# " + pkg + "\n"})
					l.add(map[string]any{"ImportPath": pkg + " [" + pkg + ".test]", "Action": "build-output", "Output": "x_test.go:3:1: syntax error\n"})
					l.add(map[string]any{"ImportPath": pkg + " [" + pkg + ".test]", "Action": "build-fail"})
					l.ev("start", pkg, "")
					l.out(pkg, "", "FAIL\t"+pkg+" [build failed]\n")
					l.add(map[string]any{"Action": "fail", "Package": pkg, "Elapsed": 0, "FailedBuild": pkg + " [" + pkg + ".test]"})
					l.ev("start", "example.com/other", "")
					l.passes("example.com/other", "TestOther")
					l.ev("pass", "example.com/other", "")
					return l
				},
				code:   code(1),
				result: "failed",
				tests:  map[string]Outcome{"TestOther": Passed},
				broken: []string{pkg},
			},
			{
				name: "timeout leaves started tests unfinished",
				log: func() logLines {
					var l logLines
					l.ev("start", pkg, "")
					l.ev("run", pkg, "TestE2E")
					l.passes(pkg, "TestE2E/A")
					l.ev("run", pkg, "TestE2E/B")
					l.out(pkg, "TestE2E/B", "panic: test timed out after 240m0s\n")
					l.ev("fail", pkg, "")
					return l
				},
				code:   code(1),
				result: "failed",
				tests:  map[string]Outcome{"TestE2E/A": Passed, "TestE2E/B": Unfinished},
				broken: []string{pkg},
			},
			{
				name: "no exit code after a guest restart",
				log: func() logLines {
					var l logLines
					l.ev("start", pkg, "")
					l.ev("run", pkg, "TestE2E")
					l.passes(pkg, "TestE2E/A")
					l.ev("run", pkg, "TestE2E/B")
					return l
				},
				code:   nil,
				result: "aborted",
				tests:  map[string]Outcome{"TestE2E/A": Passed, "TestE2E/B": Unfinished},
				broken: []string{pkg},
			},
			{
				name: "non-JSON lines become notes",
				log: func() logLines {
					var l logLines
					l.raw("task: [e2e] go test -tags e2e -json ./test/e2e/...")
					l.ev("start", pkg, "")
					l.passes(pkg, "TestA")
					l.raw("go: downloading example.com/mod v1.0.0")
					l.ev("pass", pkg, "")
					return l
				},
				code:   code(0),
				result: "passed",
				tests:  map[string]Outcome{"TestA": Passed},
				notes: []string{
					"task: [e2e] go test -tags e2e -json ./test/e2e/...",
					"go: downloading example.com/mod v1.0.0",
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				r, err := Parse(strings.NewReader(tc.log().String()), tc.code)
				if err != nil {
					t.Fatalf("Parse: %v", err)
				}
				if r.Result != tc.result {
					t.Errorf("result %q, want %q", r.Result, tc.result)
				}
				if (r.ExitCode == nil) != (tc.code == nil) || (r.ExitCode != nil && *r.ExitCode != *tc.code) {
					t.Errorf("exit code %v, want %v", r.ExitCode, tc.code)
				}
				got := map[string]Outcome{}
				for _, tt := range r.Tests {
					if _, dup := got[tt.Name]; dup {
						t.Errorf("test %s listed twice", tt.Name)
					}
					got[tt.Name] = tt.Outcome
					want, ok := tc.reason[tt.Name]
					switch {
					case ok && (!strings.Contains(tt.Reason, want) || strings.Contains(tt.Reason, "second line")):
						t.Errorf("skip reason of %s is %q, want the first line %q", tt.Name, tt.Reason, want)
					case !ok && tt.Reason != "":
						t.Errorf("%s has reason %q, want none", tt.Name, tt.Reason)
					}
				}
				if !maps.Equal(got, tc.tests) {
					t.Errorf("tests %v, want %v", got, tc.tests)
				}
				broken := slices.Clone(r.Broken)
				slices.Sort(broken)
				if !slices.Equal(broken, tc.broken) {
					t.Errorf("broken packages %v, want %v", r.Broken, tc.broken)
				}
				for _, n := range tc.notes {
					if !slices.Contains(r.Notes, n) {
						t.Errorf("notes %q lack %q", r.Notes, n)
					}
				}
				if tc.notes == nil && len(r.Notes) != 0 {
					t.Errorf("notes %q, want none", r.Notes)
				}
			})
		}

		t.Run("text form", func(t *testing.T) {
			var l logLines
			l.ev("start", pkg, "")
			l.passes(pkg, "TestE2E/API-01")
			l.ev("run", pkg, "TestE2E/CAT-03")
			l.out(pkg, "TestE2E/CAT-03", "    cat_test.go:9: needs a second NIC\n")
			l.ev("skip", pkg, "TestE2E/CAT-03")
			l.ev("pass", pkg, "")
			r, err := Parse(strings.NewReader(l.String()), code(0))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			sha := "0123456789abcdef0123456789abcdef01234567"
			r.System = "windows"
			r.Commit = sha
			r.Log = "/home/u/vm/reports/windows-" + sha + ".log"
			var buf bytes.Buffer
			if err := r.WriteText(&buf); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			lines := strings.Split(buf.String(), "\n")
			for _, want := range []string{
				"system: windows",
				"commit: " + sha,
				"result: passed",
				"exit code: 0",
				"log: " + r.Log,
				"passed: 1",
				"failed: 0",
				"skipped: 1",
				"unfinished: 0",
			} {
				if !slices.ContainsFunc(lines, func(s string) bool { return strings.TrimSpace(s) == want }) {
					t.Errorf("report lacks the line %q:\n%s", want, buf.String())
				}
			}
			for _, want := range []string{"TestE2E/API-01", "TestE2E/CAT-03", "needs a second NIC"} {
				if !strings.Contains(buf.String(), want) {
					t.Errorf("report does not name %q:\n%s", want, buf.String())
				}
			}
		})
	})
}
