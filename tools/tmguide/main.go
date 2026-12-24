// Command tmguide prints the marked command blocks of the developer guide
// for one system, in document order.
package main

import (
	"fmt"
	"os"
)

func main() { os.Exit(run()) }

func run() int {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: tmguide <system> [guide.md]")
		return 2
	}
	path := "docs/development/setup.md"
	if len(os.Args) == 3 {
		path = os.Args[2]
	}
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tmguide:", err)
		return 2
	}
	defer func() { _ = f.Close() }()
	blocks, err := Blocks(f, os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "tmguide:", err)
		return 2
	}
	for _, b := range blocks {
		fmt.Print(b, "\n")
	}
	return 0
}
