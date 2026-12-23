// Package sheet builds the screenshot sheet of a tray run: one
// self-contained HTML file with every picture embedded.
package sheet

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Steps of a desktop in sheet order; "names" exists for debian-13 only and is a text step.
var Steps = []string{"package", "notice", "icon", "menu", "window", "console", "names"}

var textSteps = map[string]bool{"package": true, "names": true}

// Entry is one step of one desktop.
type Entry struct {
	Desktop string // system name, e.g. "kubuntu-26.04"
	Step    string
	PNG     string // path of <step>.png, empty for a text step or when it is missing
	Text    string // content of <step>.txt for a text step
	Result  string // "passed" or "failed: <reason>"; "missing" when steps.txt has no line
}

// Load reads <dir>/<system>/steps.txt and the step files of each system, in the order given.
func Load(dir string, systems []string) ([]Entry, error) {
	var entries []Entry
	for _, system := range systems {
		sysDir := filepath.Join(dir, system)
		results, err := readSteps(filepath.Join(sysDir, "steps.txt"))
		if err != nil {
			return nil, err
		}
		for _, step := range Steps {
			e := Entry{Desktop: system, Step: step, Result: "missing"}
			if r, ok := results[step]; ok {
				e.Result = r
			}
			if textSteps[step] {
				b, err := os.ReadFile(filepath.Join(sysDir, step+".txt"))
				if errors.Is(err, fs.ErrNotExist) {
					if step == "names" && e.Result == "missing" {
						continue // only debian-13 has it
					}
				} else if err != nil {
					return nil, err
				} else {
					e.Text = string(b)
				}
			} else {
				p := filepath.Join(sysDir, step+".png")
				if _, err := os.Stat(p); err == nil {
					e.PNG = p
				}
			}
			entries = append(entries, e)
		}
	}
	return entries, nil
}

// readSteps maps each step of a steps.txt to "passed" or "failed: <reason>".
func readSteps(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	results := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		step, rest, _ := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		status, reason, _ := strings.Cut(strings.TrimSpace(rest), " ")
		switch status {
		case "passed":
			results[step] = "passed"
		case "failed":
			results[step] = "failed: " + strings.TrimSpace(reason)
		}
	}
	return results, sc.Err()
}

type view struct {
	Label  string
	Result string
	Class  string
	Image  template.URL
	NoPic  bool
	Text   string
	IsText bool
}

type section struct {
	Desktop string
	Steps   []view
}

var page = template.Must(template.New("sheet").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>{{.Title}}</title>
<style>
body{font-family:sans-serif;margin:1.5em}
.step{margin:1em 0}
.passed{color:#176f2c}.failed,.missing{color:#b00020;font-weight:bold}
img{max-width:100%;border:1px solid #888;display:block}
pre{background:#f4f4f4;padding:.5em}
</style></head><body>
<h1>{{.Title}}</h1>
{{range .Sections}}<section><h2>{{.Desktop}}</h2>
{{range .Steps}}<div class="step"><h3>{{.Label}} <span class="{{.Class}}">{{.Result}}</span></h3>
{{if .IsText}}{{if .Text}}<pre>{{.Text}}</pre>{{end}}{{else if .Image}}<img src="{{.Image}}" alt="{{.Label}}">{{else if .NoPic}}<p class="missing">picture missing</p>{{end}}</div>
{{end}}</section>
{{end}}</body></html>
`))

// Write writes one self-contained HTML file: every picture embedded as a data: URL with "<desktop> / <step>"
// and its result next to it, text steps as preformatted text.
func Write(w io.Writer, title string, entries []Entry) error {
	var sections []section
	for _, e := range entries {
		if len(sections) == 0 || sections[len(sections)-1].Desktop != e.Desktop {
			sections = append(sections, section{Desktop: e.Desktop})
		}
		v := view{Label: e.Desktop + " / " + e.Step, Result: e.Result, IsText: textSteps[e.Step], Text: e.Text}
		switch e.Result {
		case "passed":
			v.Class = "passed"
		case "missing":
			v.Class = "missing"
		default:
			v.Class = "failed"
		}
		if !v.IsText {
			if e.PNG == "" {
				v.NoPic = true
			} else {
				b, err := os.ReadFile(e.PNG)
				if err != nil {
					return fmt.Errorf("read %s: %w", e.PNG, err)
				}
				v.Image = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(b))
			}
		}
		s := &sections[len(sections)-1]
		s.Steps = append(s.Steps, v)
	}
	return page.Execute(w, struct {
		Title    string
		Sections []section
	}{title, sections})
}
