// Package screen analyses screenshots of the desktop VMs of the tray run
// (1280x800): where the tray icon is, in which state, and what the main window
// and the console window show. Colours are matched by the sum of the channel
// differences.
package screen

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

const (
	width  = 1280
	height = 800

	minBlob = 12 // components under 12 px are dropped
	tol     = 60
)

// Rect is a rectangle in pixels of the screenshot.
type Rect struct{ X, Y, W, H int }

// Center returns the middle of r.
func (r Rect) Center() (x, y int) { return r.X + r.W/2, r.Y + r.H/2 }

// IconState is the state a tray icon shows by its badge.
type IconState string

const (
	IconStopped IconState = "stopped" // badge #5d6472
	IconRunning IconState = "running" // badge #1f9d55
	IconBusy    IconState = "busy"    // badge #c98a0a
	IconError   IconState = "error"   // badge #d0343a
)

var (
	iconBlue = color.RGBA{0x2f, 0x6f, 0xdf, 0xff}
	badges   = []struct {
		state IconState
		c     color.RGBA
	}{
		{IconStopped, color.RGBA{0x5d, 0x64, 0x72, 0xff}},
		{IconRunning, color.RGBA{0x1f, 0x9d, 0x55, 0xff}},
		{IconBusy, color.RGBA{0xc9, 0x8a, 0x0a, 0xff}},
		{IconError, color.RGBA{0xd0, 0x34, 0x3a, 0xff}},
	}
)

// CheckSize returns an error unless img is 1280x800 (a powered-off display gives 640x480).
func CheckSize(img image.Image) error {
	b := img.Bounds()
	if b.Dx() != width || b.Dy() != height {
		return fmt.Errorf("screenshot is %dx%d, want %dx%d (display powered off?)", b.Dx(), b.Dy(), width, height)
	}
	return nil
}

func rgb(img image.Image, x, y int) color.RGBA {
	r, g, b, _ := img.At(x, y).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 0xff}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func dist(a, b color.RGBA) int {
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

func within(a, b color.RGBA, t int) bool { return dist(a, b) <= t }

// comp is a connected set of matching pixels.
type comp struct {
	Rect
	n int
}

// components returns the 8-connected components of the pixels inside area for
// which match is true; components under minBlob pixels are dropped.
func components(img image.Image, area image.Rectangle, match func(color.RGBA) bool) []comp {
	area = area.Intersect(img.Bounds())
	w, h := area.Dx(), area.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	mask := make([]bool, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			mask[y*w+x] = match(rgb(img, area.Min.X+x, area.Min.Y+y))
		}
	}
	var out []comp
	var stack []int
	for start := range mask {
		if !mask[start] {
			continue
		}
		mask[start] = false
		stack = append(stack[:0], start)
		minX, minY, maxX, maxY, n := w, h, 0, 0, 0
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := p%w, p/w
			n++
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h || !mask[ny*w+nx] {
						continue
					}
					mask[ny*w+nx] = false
					stack = append(stack, ny*w+nx)
				}
			}
		}
		if n >= minBlob {
			out = append(out, comp{Rect{area.Min.X + minX, area.Min.Y + minY, maxX - minX + 1, maxY - minY + 1}, n})
		}
	}
	return out
}

func squareBlobs(cs []comp, lo, hi int) []Rect {
	var out []Rect
	for _, c := range cs {
		if c.W >= lo && c.W <= hi && c.H >= lo && c.H <= hi && abs(c.W-c.H) <= 1 {
			out = append(out, c.Rect)
		}
	}
	return out
}

func blue(c color.RGBA) bool { return within(c, iconBlue, tol) }

// FindIcon returns the one square blob of 12 to 26 px within 60 (|dR|+|dG|+|dB|) of #2f6fdf in the top or
// bottom 60 rows; no blob or more than one is an error that names the candidates.
func FindIcon(img image.Image) (Rect, error) {
	b := img.Bounds()
	var found []Rect
	for _, strip := range []image.Rectangle{
		image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+60),
		image.Rect(b.Min.X, b.Max.Y-60, b.Max.X, b.Max.Y),
	} {
		found = append(found, squareBlobs(components(img, strip, blue), 12, 26)...)
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return Rect{}, fmt.Errorf("no tray icon found in the top or bottom panel strip")
	}
	var names []string
	for _, r := range found {
		names = append(names, fmt.Sprintf("%+v", r))
	}
	return Rect{}, fmt.Errorf("%d tray icon candidates: %s", len(found), strings.Join(names, ", "))
}

// ReadIconState returns the badge colour with the most pixels within 60 inside icon, at least 10 of them.
func ReadIconState(img image.Image, icon Rect) (IconState, error) {
	counts := make([]int, len(badges))
	for y := icon.Y; y < icon.Y+icon.H; y++ {
		for x := icon.X; x < icon.X+icon.W; x++ {
			c := rgb(img, x, y)
			for i, bd := range badges {
				if within(c, bd.c, tol) {
					counts[i]++
				}
			}
		}
	}
	best := 0
	for i := range counts {
		if counts[i] > counts[best] {
			best = i
		}
	}
	if counts[best] < 10 {
		return "", fmt.Errorf("no badge colour in the icon at %+v (best %d pixels)", icon, counts[best])
	}
	return badges[best].state, nil
}

// Changed counts the pixels that differ by more than 30 between two screenshots of the same size.
func Changed(a, b image.Image) int {
	ab, bb := a.Bounds(), b.Bounds()
	if ab.Dx() != bb.Dx() || ab.Dy() != bb.Dy() {
		return ab.Dx() * ab.Dy()
	}
	n := 0
	for y := 0; y < ab.Dy(); y++ {
		for x := 0; x < ab.Dx(); x++ {
			if dist(rgb(a, ab.Min.X+x, ab.Min.Y+y), rgb(b, bb.Min.X+x, bb.Min.Y+y)) > 30 {
				n++
			}
		}
	}
	return n
}
