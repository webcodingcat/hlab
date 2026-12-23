package sheet_test

import (
	"bytes"
	"encoding/base64"
	stdhtml "html"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/webcodingcat/hlab/tools/tmscreen/sheet"
)

// writePNG writes a picture whose width identifies it, so the test can tell
// which picture stands next to which label.
func writePNG(t *testing.T, path string, width int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, 8))
	for x := range width {
		img.Set(x, 0, color.RGBA{byte(x), 0x6f, 0xdf, 0xff})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// step of a desktop in the run folder: its line in steps.txt ("" for none),
// the width of its picture (0 for none) and the content of its text file.
type step struct {
	name, line string
	width      int
	text       string
}

func TestSheet(t *testing.T) {
	t.Run("TM_04", func(t *testing.T) {
		const packageText = "go absent\nnode absent\ntask absent\napt-get install ./hlab_0.0.0-1_amd64.deb\n"
		const namesText = "NetworkManager active\nsystemd-resolved inactive\napi.hetzner.internal 198.19.0.1\n"
		desktops := []struct {
			system string
			steps  []step
		}{
			{"ubuntu-26.04", []step{
				{"package", "package passed", 0, packageText},
				{"notice", "notice passed", 101, ""},
				{"icon", "icon passed state running", 102, ""},
				{"menu", "menu passed", 103, ""},
				{"window", "window passed", 104, ""},
				{"console", "console failed disconnected at the first connection", 105, ""},
			}},
			// The run of mint-27 stopped after the icon: menu, window and
			// console have neither a line nor a picture.
			{"mint-27", []step{
				{"package", "package passed", 0, packageText},
				{"notice", "notice passed", 111, ""},
				{"icon", "icon failed no tray icon in the panel strips", 112, ""},
				{"menu", "", 0, ""},
				{"window", "", 0, ""},
				{"console", "", 0, ""},
			}},
			{"debian-13", []step{
				{"package", "package passed", 0, packageText},
				{"notice", "notice passed", 121, ""},
				{"icon", "icon passed state running", 122, ""},
				{"menu", "menu passed", 123, ""},
				{"window", "window passed", 124, ""},
				{"console", "console passed", 125, ""},
				{"names", "names passed", 0, namesText},
			}},
		}
		dir := t.TempDir()
		var systems []string
		for _, d := range desktops {
			systems = append(systems, d.system)
			sys := filepath.Join(dir, d.system)
			if err := os.MkdirAll(sys, 0o755); err != nil {
				t.Fatal(err)
			}
			var lines strings.Builder
			for _, s := range d.steps {
				if s.line != "" {
					lines.WriteString(s.line + "\n")
				}
				if s.width > 0 {
					writePNG(t, filepath.Join(sys, s.name+".png"), s.width)
				}
				if s.text != "" {
					writeFile(t, filepath.Join(sys, s.name+".txt"), s.text)
				}
			}
			writeFile(t, filepath.Join(sys, "steps.txt"), lines.String())
		}

		entries, err := sheet.Load(dir, systems)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		var out bytes.Buffer
		const title = "Tray run 5a7c9fc"
		if err := sheet.Write(&out, title, entries); err != nil {
			t.Fatalf("Write: %v", err)
		}
		// Entities are resolved, as a browser would, before the sheet is searched.
		html := stdhtml.UnescapeString(out.String())

		if !strings.Contains(html, title) {
			t.Errorf("sheet does not name its title %q", title)
		}
		// Self-contained: nothing is loaded from elsewhere.
		for _, m := range regexp.MustCompile(`(?i)(?:src|href)\s*=\s*["']?([^"'\s>]*)`).FindAllStringSubmatch(html, -1) {
			if !strings.HasPrefix(m[1], "data:") && !strings.HasPrefix(m[1], "#") {
				t.Errorf("sheet refers to %q outside the file", m[1])
			}
		}
		pictures := regexp.MustCompile(`data:image/png;base64,([A-Za-z0-9+/=]+)`)
		embedded := pictures.FindAllStringSubmatchIndex(html, -1)
		wantPictures := 0
		for _, d := range desktops {
			for _, s := range d.steps {
				if s.width > 0 {
					wantPictures++
				}
			}
		}
		if len(embedded) != wantPictures {
			t.Errorf("sheet embeds %d pictures, want %d", len(embedded), wantPictures)
		}
		width := func(i int) int {
			raw, err := base64.StdEncoding.DecodeString(html[embedded[i][2]:embedded[i][3]])
			if err != nil {
				t.Fatalf("picture %d: %v", i, err)
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("picture %d: %v", i, err)
			}
			return cfg.Width
		}

		// Every step is labelled "<desktop> / <step>", in the order of the
		// desktops given and the steps of a desktop.
		type label struct {
			d, s int
			at   int
		}
		var labels []label
		last := -1
		for di, d := range desktops {
			for si, s := range d.steps {
				text := d.system + " / " + s.name
				at := strings.Index(html, text)
				if at < 0 {
					t.Errorf("sheet has no label %q", text)
					continue
				}
				if at < last {
					t.Errorf("label %q stands before the step before it", text)
				}
				last = at
				labels = append(labels, label{di, si, at})
			}
		}
		picture := 0
		for i, l := range labels {
			d, s := desktops[l.d], desktops[l.d].steps[l.s]
			end := len(html)
			if i+1 < len(labels) {
				end = labels[i+1].at
			}
			segment := html[l.at:end]
			switch {
			case s.line == "":
				if !strings.Contains(segment, "missing") {
					t.Errorf("%s / %s is not named as missing", d.system, s.name)
				}
			case strings.Contains(s.line, " failed "):
				reason := s.line[strings.Index(s.line, " failed ")+len(" failed "):]
				if !strings.Contains(segment, "failed") || !strings.Contains(segment, reason) {
					t.Errorf("%s / %s does not show failed with its reason %q", d.system, s.name, reason)
				}
			default:
				if !strings.Contains(segment, "passed") {
					t.Errorf("%s / %s does not show passed", d.system, s.name)
				}
			}
			if s.text != "" {
				for line := range strings.SplitSeq(strings.TrimSpace(s.text), "\n") {
					if !strings.Contains(segment, line) {
						t.Errorf("%s / %s does not show its text line %q", d.system, s.name, line)
					}
				}
			}
			if s.width > 0 && picture < len(embedded) {
				// The step's own picture stands next to its label, between
				// the labels before and after it.
				from := 0
				if i > 0 {
					from = labels[i-1].at
				}
				if at := embedded[picture][0]; at < from || at > end {
					t.Errorf("the picture of %s / %s does not stand next to its label", d.system, s.name)
				}
				if w := width(picture); w != s.width {
					t.Errorf("picture %d is %d px wide, want the one of %s / %s (%d px)", picture, w, d.system, s.name, s.width)
				}
			}
			if s.width > 0 {
				picture++
			}
		}
	})
}
