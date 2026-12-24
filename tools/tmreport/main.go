// Command tmreport turns the log of `task e2e -- -json` into a report.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"strconv"
)

func main() { os.Exit(run()) }

func run() int {
	system := flag.String("system", "windows", "system the tests ran on")
	commit := flag.String("commit", "", "full commit sha")
	code := flag.String("code", "none", "exit code of the run, or none")
	log := flag.String("log", "", "log file of the run")
	out := flag.String("out", "", "report file to write")
	combined := flag.Bool("combine", false, "combine system reports given as name=file arguments")
	flag.Parse()
	if *combined {
		if *out == "" || flag.NArg() == 0 {
			fmt.Fprintln(os.Stderr, "usage: tmreport -combine -commit <sha> -out <file> <system>=<report>...")
			return 2
		}
		return combine(*commit, *out, flag.Args())
	}
	if *log == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: tmreport -system windows -commit <sha> -code <n|none> -log <file> -out <file>")
		return 2
	}
	var exit *int
	if *code != "none" {
		n, err := strconv.Atoi(*code)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tmreport: -code must be a number or none")
			return 2
		}
		exit = &n
	}
	f, err := os.Open(*log)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tmreport:", err)
		return 2
	}
	defer func() { _ = f.Close() }()
	rep, err := Parse(f, exit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tmreport:", err)
		return 2
	}
	rep.System, rep.Commit, rep.Log = *system, *commit, *log
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		fmt.Fprintln(os.Stderr, "tmreport:", err)
		return 2
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "tmreport:", err)
		return 2
	}
	_, _ = os.Stdout.Write(buf.Bytes())
	switch rep.Result {
	case "passed":
		return 0
	case "aborted":
		return 3
	}
	return 1
}
