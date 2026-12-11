//go:build windows || linux

package main

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

// readSecret shows prompt on stderr and reads a line from the console
// without echo.
func readSecret(prompt string) (string, error) {
	_, _ = fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(os.Stderr)
	return string(b), err
}
