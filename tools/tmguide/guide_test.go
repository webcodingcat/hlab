package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// guide is a developer guide with marked and unmarked command blocks.
const guide = "# Setup\n" +
	"\n" +
	"Clone first:\n" +
	"\n" +
	"```bash\n" +
	"git clone https://example.com/hlab\n" +
	"```\n" +
	"\n" +
	"<!-- tm: debian-13 -->\n" +
	"```bash\n" +
	"sudo apt-get install -y curl\n" +
	"```\n" +
	"\n" +
	"<!-- tm: kubuntu-26.04 ubuntu-26.04 mint-27 -->\n" +
	"```bash\n" +
	"sudo apt-get update\n" +
	"sudo apt-get install -y git golang\n" +
	"```\n" +
	"\n" +
	"<!-- tm: cachyos -->\n" +
	"```bash\n" +
	"sudo pacman -S --needed git go\n" +
	"```\n" +
	"\n" +
	"<!-- tm: debian-13 kubuntu-26.04 ubuntu-26.04 mint-27 cachyos -->\n" +
	"```bash\n" +
	"task build\n" +
	"```\n" +
	"\n" +
	"<!-- tm: debian-13 -->\n" +
	"```bash\n" +
	"sudo apt-get install -y golang\n" +
	"```\n"

func TestGuide(t *testing.T) {
	t.Run("TM_01_Blocks", func(t *testing.T) {
		cases := []struct {
			system string
			want   []string
		}{
			{"debian-13", []string{"sudo apt-get install -y curl", "task build", "sudo apt-get install -y golang"}},
			{"ubuntu-26.04", []string{"sudo apt-get update\nsudo apt-get install -y git golang", "task build"}},
			{"cachyos", []string{"sudo pacman -S --needed git go", "task build"}},
		}
		for _, tc := range cases {
			t.Run(tc.system, func(t *testing.T) {
				got, err := Blocks(strings.NewReader(guide), tc.system)
				if err != nil {
					t.Fatalf("Blocks: %v", err)
				}
				trimmed := make([]string, len(got))
				for i, b := range got {
					trimmed[i] = strings.TrimSpace(b)
				}
				if !slices.Equal(trimmed, tc.want) {
					t.Errorf("blocks %q, want %q", trimmed, tc.want)
				}
			})
		}

		t.Run("unknown system", func(t *testing.T) {
			got, err := Blocks(strings.NewReader(guide), "plan9")
			if err == nil {
				t.Errorf("Blocks for an unknown system gave %q and no error", got)
			}
		})

		t.Run("setup.md marks blocks for each system", func(t *testing.T) {
			path := filepath.Join("..", "..", "docs", "development", "setup.md")
			for _, system := range []string{"cachyos", "kubuntu-26.04", "ubuntu-26.04", "debian-13", "mint-27"} {
				f, err := os.Open(path)
				if err != nil {
					t.Fatalf("open %s: %v", path, err)
				}
				got, err := Blocks(f, system)
				_ = f.Close()
				if err != nil || len(got) == 0 {
					t.Errorf("%s has no marked blocks for %s (err %v)", path, system, err)
				}
			}
		})
	})
}
