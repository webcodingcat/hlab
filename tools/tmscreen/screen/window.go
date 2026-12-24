package screen

import (
	"image"
	"image/color"
)

var (
	// The page background of the main window, light and dark.
	pageColours = []color.RGBA{{0xf6, 0xf7, 0xf9, 0xff}, {0x16, 0x18, 0x1d, 0xff}}
	// The error colour of the notice banner, light and dark.
	errorColours = []color.RGBA{{0xd0, 0x34, 0x3a, 0xff}, {0xef, 0x5a, 0x5f, 0xff}}
	// The dots of the console window's state pill, light and dark.
	greenColours = []color.RGBA{{0x1f, 0x9d, 0x55, 0xff}, {0x3c, 0xc4, 0x7a, 0xff}}
)

func anyNear(c color.RGBA, set []color.RGBA, t int) bool {
	for _, s := range set {
		if within(c, s, t) {
			return true
		}
	}
	return false
}

// FindLogo returns the 23 to 25 px square #2f6fdf blob of the open main window (below the top 30 rows,
// above y 740); false when the window is closed.
func FindLogo(img image.Image) (Rect, bool) {
	b := img.Bounds()
	area := image.Rect(b.Min.X, b.Min.Y+30, b.Max.X, b.Min.Y+740)
	blobs := squareBlobs(components(img, area, blue), 23, 25)
	if len(blobs) == 0 {
		return Rect{}, false
	}
	return blobs[0], true
}

// WindowRight returns the right edge of the main window whose logo is at logo (largest component of the page
// background, light #f6f7f9 or dark #16181d).
func WindowRight(img image.Image, logo Rect) (int, bool) {
	var best comp
	for _, bg := range pageColours {
		for _, c := range components(img, img.Bounds(), func(p color.RGBA) bool { return within(p, bg, 6) }) {
			// The window of this logo contains it horizontally.
			if c.n > best.n && c.X <= logo.X && c.X+c.W > logo.X {
				best = c
			}
		}
	}
	if best.n < 1000 {
		return 0, false
	}
	return best.X + best.W - 1, true
}

// HasNotice reports whether the window whose logo is at logo shows the red group notice banner.
func HasNotice(img image.Image, logo Rect) bool {
	area := image.Rect(logo.X-24, logo.Y+logo.H+4, logo.X+1100, logo.Y+logo.H+90)
	n := 0
	for y := area.Min.Y; y < area.Max.Y && y < img.Bounds().Max.Y; y++ {
		for x := max(area.Min.X, 0); x < area.Max.X && x < img.Bounds().Max.X; x++ {
			if anyNear(rgb(img, x, y), errorColours, tol) {
				n++
			}
		}
	}
	return n >= 200
}

type ConsoleState int

const (
	ConsoleAbsent       ConsoleState = iota // no black canvas of at least 700x400
	ConsoleConnecting                       // canvas, neither dot
	ConsoleConnected                        // green dot above the canvas and more than 100 light pixels in it
	ConsoleDisconnected                     // red dot above the canvas
)

// ReadConsole reads the console window: its canvas and the state pill in the 100 px above it.
func ReadConsole(img image.Image) (ConsoleState, Rect) {
	var canvas Rect
	var area int
	for _, c := range components(img, img.Bounds(), func(p color.RGBA) bool { return within(p, color.RGBA{A: 0xff}, 12) }) {
		if c.W >= 700 && c.H >= 400 && c.W*c.H > area {
			canvas, area = c.Rect, c.W*c.H
		}
	}
	if area == 0 {
		return ConsoleAbsent, Rect{}
	}
	// The connected screen sits in a grey letterbox of the canvas window, up to 60 px high, below the pill.
	pill := image.Rect(canvas.X, canvas.Y-100, canvas.X+canvas.W/2, canvas.Y)
	dot := func(set []color.RGBA) bool {
		cs := components(img, pill, func(p color.RGBA) bool { return anyNear(p, set, 40) })
		return len(squareBlobs(cs, 6, 10)) > 0
	}
	if dot(errorColours) {
		return ConsoleDisconnected, canvas
	}
	if dot(greenColours) {
		light := 0
		for y := canvas.Y; y < canvas.Y+canvas.H; y++ {
			for x := canvas.X; x < canvas.X+canvas.W; x++ {
				if c := rgb(img, x, y); c.R > 128 && c.G > 128 && c.B > 128 {
					light++
				}
			}
		}
		if light > 100 {
			return ConsoleConnected, canvas
		}
	}
	return ConsoleConnecting, canvas
}

// HasCreateButton reports whether the "Create server" button (a 90-140 x 28-36 px blob of #2f6fdf, dark
// #5b8ff0) of the Servers list is shown.
func HasCreateButton(img image.Image) bool {
	b := img.Bounds()
	set := []color.RGBA{iconBlue, {0x5b, 0x8f, 0xf0, 0xff}}
	for _, c := range components(img, image.Rect(b.Min.X, b.Min.Y+30, b.Max.X, b.Max.Y), func(p color.RGBA) bool { return anyNear(p, set, tol) }) {
		if c.W >= 90 && c.W <= 140 && c.H >= 28 && c.H <= 36 {
			return true
		}
	}
	return false
}
