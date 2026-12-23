package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// SystemReport is the report of one system as the combined report takes it.
type SystemReport struct {
	System string
	Result string // passed, failed or aborted
	Text   string // the system's report text; empty when it has none
}

// ReadSystemReport reads the report file of a system. An empty path or a
// missing file is an aborted system.
func ReadSystemReport(system, path string) (SystemReport, error) {
	sr := SystemReport{System: system, Result: "aborted"}
	if path == "" {
		return sr, nil
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return sr, nil
	}
	if err != nil {
		return sr, err
	}
	sr.Text = string(b)
	for _, l := range strings.Split(sr.Text, "\n") {
		if v, ok := strings.CutPrefix(l, "result: "); ok {
			sr.Result = strings.TrimSpace(v)
			break
		}
	}
	return sr, nil
}

// WriteCombined writes the combined report and returns its result: passed
// when all systems passed, aborted when one is aborted, else failed.
func WriteCombined(w io.Writer, commit string, systems []SystemReport) (string, error) {
	result := "passed"
	for _, s := range systems {
		switch {
		case s.Result == "aborted":
			result = "aborted"
		case s.Result != "passed" && result != "aborted":
			result = "failed"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "hlab end-to-end report, all systems\ncommit: %s\nresult: %s\n", commit, result)
	for _, s := range systems {
		fmt.Fprintf(&b, "%s: %s\n", s.System, s.Result)
	}
	for _, s := range systems {
		fmt.Fprintf(&b, "\n=== %s ===\n", s.System)
		if s.Text == "" {
			b.WriteString("no report\n")
		} else {
			b.WriteString(s.Text)
		}
	}
	_, err := io.WriteString(w, b.String())
	return result, err
}

func combine(commit, out string, args []string) int {
	var systems []SystemReport
	for _, a := range args {
		name, path, _ := strings.Cut(a, "=")
		sr, err := ReadSystemReport(name, path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tmreport:", err)
			return 2
		}
		systems = append(systems, sr)
	}
	var buf strings.Builder
	result, err := WriteCombined(&buf, commit, systems)
	if err == nil {
		err = os.WriteFile(out, []byte(buf.String()), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tmreport:", err)
		return 2
	}
	fmt.Print(buf.String())
	switch result {
	case "passed":
		return 0
	case "aborted":
		return 3
	}
	return 1
}
