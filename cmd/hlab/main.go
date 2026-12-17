// Command hlab is the management command of hlab.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"golang.org/x/term"

	"github.com/webcodingcat/hlab/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], newIO(os.Stdin, os.Stdout, os.Stderr))
	stop()
	os.Exit(code)
}

// newIO builds the IO of hlab from the host and the standard streams.
func newIO(stdin io.Reader, stdout, stderr io.Writer) cli.IO {
	sys := host()
	sys.Stdin = stdin
	sys.Stdout = stdout
	sys.Stderr = stderr
	sys.IsTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
	sys.OutIsTerminal = func(w io.Writer) bool {
		f, ok := w.(*os.File)
		return ok && term.IsTerminal(int(f.Fd()))
	}
	sys.Getenv = os.Getenv
	sys.ReadSecret = readSecret
	return sys
}

// readSecret shows prompt on stderr and reads a line from the console
// without echo.
func readSecret(prompt string) (string, error) {
	_, _ = fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(os.Stderr)
	return string(b), err
}
