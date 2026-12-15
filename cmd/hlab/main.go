// Command hlab is the management command of hlab.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"golang.org/x/term"

	"github.com/webcodingcat/hlab/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	h := host()
	code := cli.Run(ctx, os.Args[1:], cli.IO{
		Stdin:      os.Stdin,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Dial:       h.Dial,
		Service:    h.Service,
		IsTerminal: func() bool { return term.IsTerminal(int(os.Stdin.Fd())) },
		StatusFile: h.StatusFile,
		Getenv:     os.Getenv,
		ReadSecret: readSecret,
		LogDir:     h.LogDir,
	})
	stop()
	os.Exit(code)
}

// readSecret shows prompt on stderr and reads a line from the console
// without echo.
func readSecret(prompt string) (string, error) {
	_, _ = fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(os.Stderr)
	return string(b), err
}
