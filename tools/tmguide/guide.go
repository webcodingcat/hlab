package main

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// Systems are the names the guide's markers may carry.
var Systems = []string{"cachyos", "kubuntu-26.04", "ubuntu-26.04", "debian-13", "mint-27"}

var marker = regexp.MustCompile(`^<!--\s*tm:\s*(.*?)\s*-->$`)

// Blocks returns the fenced code blocks of the guide that a
// "<!-- tm: system... -->" marker names for system, in document order.
// The marker applies to the next fenced block only.
func Blocks(r io.Reader, system string) ([]string, error) {
	if !slices.Contains(Systems, system) {
		return nil, fmt.Errorf("unknown system %q (known: %s)", system, strings.Join(Systems, " "))
	}
	var blocks []string
	var cur []string
	marked, inBlock, take := false, false, false
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		switch {
		case inBlock && strings.HasPrefix(trimmed, "```"):
			if take {
				blocks = append(blocks, strings.Join(cur, "\n")+"\n")
			}
			inBlock, take, cur = false, false, nil
		case inBlock:
			cur = append(cur, line)
		case strings.HasPrefix(trimmed, "```"):
			inBlock, take, marked = true, marked, false
		default:
			if m := marker.FindStringSubmatch(trimmed); m != nil {
				marked = slices.Contains(strings.Fields(m[1]), system)
			} else if trimmed != "" {
				marked = false
			}
		}
	}
	return blocks, sc.Err()
}
