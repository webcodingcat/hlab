//go:build !windows && !linux

// Command hlabd is the hlab Windows and Linux service.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "hlabd: this version runs on Windows only")
	os.Exit(1)
}
