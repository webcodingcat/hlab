// Command hlabd is the hlab service.
package main

import (
	"fmt"
	"os"

	"github.com/webcodingcat/hlab/internal/sysint/linux"
)

func main() {
	fmt.Fprintln(os.Stderr, "hlabd:", linux.ErrNoCloud)
	os.Exit(1)
}
