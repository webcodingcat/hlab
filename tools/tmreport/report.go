package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// Outcome of one test after the whole log is read.
type Outcome string

const (
	Passed     Outcome = "passed"
	Failed     Outcome = "failed"
	Skipped    Outcome = "skipped"
	Unfinished Outcome = "unfinished" // started, never ended (timeout, restart)
)

// Test is one leaf test of the log.
type Test struct {
	Name    string // full go test name, e.g. "TestE2E/SRV-23/fedora-44"
	Package string
	Outcome Outcome
	Reason  string // Skipped: first line of the skip message; else ""
}

// Report is the result of one run of `task e2e -- -json`.
type Report struct {
	System   string
	Commit   string
	ExitCode *int // nil: no exit code (aborted)
	Log      string
	Tests    []Test   // leaves only: tests without subtests
	Broken   []string // packages that failed without a failing test or never ended
	Notes    []string // non-JSON lines of the log, first 15
	Result   string   // passed, failed or aborted
}

const maxNotes = 15

type event struct {
	Action      string
	Package     string
	Test        string
	Output      string
	FailedBuild string
}

type key struct{ pkg, test string }

// skipLine matches the "file.go:12: " prefix of a t.Log line.
var skipLine = regexp.MustCompile(`^\S+\.go:\d+: `)

// logLine matches the start and end lines the e2e suite's logged helper
// writes for every row; they are not part of a skip message.
var logLine = regexp.MustCompile(`^\S+ (start \S+|end \S+ after \S+)$`)

// Parse reads the output of `go test -json` (through task, with non-JSON lines mixed in).
func Parse(r io.Reader, exitCode *int) (Report, error) {
	rep := Report{ExitCode: exitCode}
	outcome := map[key]Outcome{}
	output := map[key][]string{}
	var order []key
	pkgState := map[string]string{} // "" started, else pass, fail or skip
	var pkgOrder []string
	buildFailed := map[string]bool{}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		line := strings.Trim(sc.Text(), "\ufeff\r\n")
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || e.Action == "" {
			if strings.TrimSpace(line) != "" && len(rep.Notes) < maxNotes {
				rep.Notes = append(rep.Notes, line)
			}
			continue
		}
		if strings.HasPrefix(e.Action, "build-") {
			continue // the package's own fail event carries FailedBuild
		}
		k := key{e.Package, e.Test}
		if e.Test == "" {
			switch e.Action {
			case "start":
				if _, ok := pkgState[e.Package]; !ok {
					pkgState[e.Package] = ""
					pkgOrder = append(pkgOrder, e.Package)
				}
			case "pass", "fail", "skip":
				if _, ok := pkgState[e.Package]; !ok {
					pkgOrder = append(pkgOrder, e.Package)
				}
				pkgState[e.Package] = e.Action
				if e.FailedBuild != "" {
					buildFailed[e.Package] = true
				}
			}
			continue
		}
		switch e.Action {
		case "run":
			if _, ok := outcome[k]; !ok {
				outcome[k] = Unfinished
				order = append(order, k)
			}
		case "pass":
			outcome[k] = Passed
		case "fail":
			outcome[k] = Failed
		case "skip":
			outcome[k] = Skipped
		case "output":
			output[k] = append(output[k], e.Output)
		}
	}
	if err := sc.Err(); err != nil {
		return rep, err
	}

	failedIn := map[string]bool{}
	for _, k := range order {
		prefix := k.test + "/"
		leaf := !slices.ContainsFunc(order, func(q key) bool {
			return q.pkg == k.pkg && strings.HasPrefix(q.test, prefix)
		})
		if leaf {
			t := Test{Name: k.test, Package: k.pkg, Outcome: outcome[k]}
			if t.Outcome == Skipped {
				t.Reason = skipReason(output[k])
			}
			rep.Tests = append(rep.Tests, t)
		}
		if outcome[k] == Failed && leaf {
			failedIn[k.pkg] = true
		}
	}
	unfinishedIn := map[string]bool{}
	for _, t := range rep.Tests {
		if t.Outcome == Unfinished {
			unfinishedIn[t.Package] = true
		}
	}
	for _, p := range pkgOrder {
		s := pkgState[p]
		if s == "" || buildFailed[p] || (s == "fail" && !failedIn[p]) || (s == "fail" && unfinishedIn[p]) {
			rep.Broken = append(rep.Broken, p)
		}
	}

	bad := len(rep.Broken) > 0 || len(pkgOrder) == 0
	for _, t := range rep.Tests {
		if t.Outcome == Failed || t.Outcome == Unfinished {
			bad = true
		}
	}
	switch {
	case exitCode == nil:
		rep.Result = "aborted"
	case *exitCode == 0 && !bad:
		rep.Result = "passed"
	default:
		rep.Result = "failed"
	}
	return rep, nil
}

// skipReason is the first line of the skip message: the first output line that
// is not go's own "=== " or "--- " line or a start/end line of the suite.
func skipReason(lines []string) string {
	for _, l := range strings.Split(strings.Join(lines, ""), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "=== ") || strings.HasPrefix(l, "--- ") {
			continue
		}
		l = skipLine.ReplaceAllString(l, "")
		if logLine.MatchString(l) {
			continue
		}
		return l
	}
	return ""
}

// WriteText writes the report as text.
func (r Report) WriteText(w io.Writer) error {
	var b strings.Builder
	code := "none"
	if r.ExitCode != nil {
		code = fmt.Sprint(*r.ExitCode)
	}
	fmt.Fprintf(&b, "hlab end-to-end report\nsystem: %s\ncommit: %s\nresult: %s\nexit code: %s\nlog: %s\n",
		r.System, r.Commit, r.Result, code, r.Log)
	byOutcome := map[Outcome][]Test{}
	for _, t := range r.Tests {
		byOutcome[t.Outcome] = append(byOutcome[t.Outcome], t)
	}
	for _, o := range []Outcome{Passed, Failed, Skipped, Unfinished} {
		fmt.Fprintf(&b, "%s: %d\n", o, len(byOutcome[o]))
	}
	if len(r.Broken) > 0 {
		b.WriteString("\nbroken packages:\n")
		for _, p := range slices.Sorted(slices.Values(r.Broken)) {
			fmt.Fprintf(&b, "  %s\n", p)
		}
	}
	for _, o := range []Outcome{Failed, Unfinished, Skipped, Passed} {
		ts := byOutcome[o]
		if len(ts) == 0 {
			continue
		}
		slices.SortFunc(ts, func(a, c Test) int { return strings.Compare(a.Name, c.Name) })
		fmt.Fprintf(&b, "\n%s:\n", o)
		for _, t := range ts {
			if t.Reason != "" {
				fmt.Fprintf(&b, "  %s - %s\n", t.Name, t.Reason)
			} else {
				fmt.Fprintf(&b, "  %s\n", t.Name)
			}
		}
	}
	if len(r.Notes) > 0 {
		b.WriteString("\nnotes:\n")
		for _, n := range r.Notes {
			fmt.Fprintf(&b, "  %s\n", n)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
