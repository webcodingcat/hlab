package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/webcodingcat/hlab/tools/tmscreen/screen"
)

// record appends the line of a step to steps.txt.
func record(out, step string, err error) error {
	line := step + " passed"
	if err != nil {
		line = step + " failed " + strings.ReplaceAll(err.Error(), "\n", " ")
	}
	f, e := os.OpenFile(filepath.Join(out, "steps.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if e != nil {
		return e
	}
	defer func() { _ = f.Close() }()
	_, e = fmt.Fprintln(f, line)
	return e
}

// notice waits for the open window with the group notice banner and saves notice.png. A failed step is
// recorded and returned as failed (ok false); err is for problems of the run itself.
func notice(sock, out string) (ok bool, err error) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return false, err
	}
	q, err := dial(sock)
	if err != nil {
		return false, record(out, "notice", err)
	}
	defer q.close()
	img, found, err := q.waitFor(60*time.Second, func(img image.Image) bool {
		logo, ok := screen.FindLogo(img)
		return ok && screen.HasNotice(img, logo)
	})
	if err != nil {
		return false, record(out, "notice", err)
	}
	if img != nil {
		if err := writePNG(filepath.Join(out, "notice.png"), img); err != nil {
			return false, err
		}
	}
	var stepErr error
	if !found {
		stepErr = fmt.Errorf("no window with the group notice within 60 s")
	}
	return found, record(out, "notice", stepErr)
}
