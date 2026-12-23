package screen_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/webcodingcat/hlab/tools/tmscreen/screen"
)

// The screenshots are drawn synthetically at the size of the desktop VMs, in
// the colours of the tray icons and the main window's theme (light and dark).

const (
	screenW = 1280
	screenH = 800
)

func hex(s string) color.RGBA {
	var v [3]uint8
	for i := range v {
		var b uint8
		for _, c := range s[1+2*i : 3+2*i] {
			b <<= 4
			switch {
			case c >= '0' && c <= '9':
				b |= uint8(c - '0')
			default:
				b |= uint8(c-'a') + 10
			}
		}
		v[i] = b
	}
	return color.RGBA{v[0], v[1], v[2], 0xff}
}

var (
	wallpaper = hex("#2b3440")
	panelDark = hex("#1e1f22")
	iconBlue  = hex("#2f6fdf")
	white     = hex("#ffffff")
	black     = hex("#000000")

	badge = map[screen.IconState]color.RGBA{
		screen.IconStopped: hex("#5d6472"),
		screen.IconRunning: hex("#1f9d55"),
		screen.IconBusy:    hex("#c98a0a"),
		screen.IconError:   hex("#d0343a"),
	}
)

// theme holds the colours of the main window and the console window.
type theme struct {
	bg, surface, border, text, accent, success, warning, errorC color.RGBA
}

var (
	light = theme{hex("#f6f7f9"), hex("#ffffff"), hex("#dfe2e7"), hex("#1b1e24"), hex("#2f6fdf"),
		hex("#1f9d55"), hex("#c98a0a"), hex("#d0343a")}
	dark = theme{hex("#16181d"), hex("#1f2229"), hex("#2e323b"), hex("#e6e8ec"), hex("#5b8ff0"),
		hex("#3cc47a"), hex("#e0a53a"), hex("#ef5a5f")}
)

func newScreen(w, h int, bg color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, img.Bounds(), bg)
	return img
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func box(x, y, w, h int) image.Rectangle { return image.Rect(x, y, x+w, y+h) }

// disc draws a filled circle into the square box at x, y of size d.
func disc(img *image.RGBA, x, y, d int, c color.RGBA) {
	r := float64(d) / 2
	for py := 0; py < d; py++ {
		for px := 0; px < d; px++ {
			dx, dy := float64(px)+0.5-r, float64(py)+0.5-r
			if dx*dx+dy*dy <= r*r {
				img.SetRGBA(x+px, y+py, c)
			}
		}
	}
}

// words draws a line of text as blocks of the given colour.
func words(img *image.RGBA, x, y, width, height int, c color.RGBA) {
	for i := 0; width > 0; i++ {
		w := 14 + (i*23)%37
		if w > width {
			return
		}
		fill(img, box(x, y, w, height), c)
		x += w + 6
		width -= w + 6
	}
}

// drawLogo draws the blue rounded square with a white H that is both the tray
// icon's body and the window's logo, with the corner pixels in bg.
func drawLogo(img *image.RGBA, x, y, s int, bg color.RGBA) {
	fill(img, box(x, y, s, s), iconBlue)
	for _, p := range []image.Point{{x, y}, {x + s - 1, y}, {x, y + s - 1}, {x + s - 1, y + s - 1}} {
		img.SetRGBA(p.X, p.Y, bg)
	}
	bar := max(2, s/8)
	fill(img, box(x+s/4, y+s/4, bar, s/2), white)
	fill(img, box(x+3*s/4-bar, y+s/4, bar, s/2), white)
	fill(img, box(x+s/4, y+s/2-bar/2, s/2, bar), white)
}

// drawIcon draws the tray icon of size s with the badge of its state in the
// bottom right corner.
func drawIcon(img *image.RGBA, x, y, s int, state screen.IconState, bg color.RGBA) {
	drawLogo(img, x, y, s, bg)
	d := (s*34 + 50) / 100
	disc(img, x+s-d, y+s-d, d, badge[state])
}

// drawPanel draws a panel strip with a clock and two grey tray icons.
func drawPanel(img *image.RGBA, r image.Rectangle) {
	fill(img, r, panelDark)
	mid := r.Min.Y + r.Dy()/2
	words(img, r.Max.X-90, mid-5, 70, 10, hex("#d8d8d8"))
	fill(img, box(r.Max.X-150, mid-8, 16, 16), hex("#a0a4ab"))
	fill(img, box(r.Max.X-180, mid-8, 16, 16), hex("#7c8088"))
}

// drawWindow draws the main window with its content at content (below the
// title bar, which is drawn above it when title is set) and returns the place
// of the in-page logo.
func drawWindow(img *image.RGBA, content image.Rectangle, th theme, title, notice bool) screen.Rect {
	if title {
		fill(img, image.Rect(content.Min.X, content.Min.Y-30, content.Max.X, content.Min.Y), hex("#dcdde0"))
		words(img, content.Min.X+500, content.Min.Y-20, 60, 10, hex("#30333a"))
	}
	fill(img, content, th.bg)
	x, y := content.Min.X, content.Min.Y
	// Top bar with logo, name and navigation.
	fill(img, image.Rect(x, y, content.Max.X, y+48), th.surface)
	fill(img, image.Rect(x, y+48, content.Max.X, y+49), th.border)
	drawLogo(img, x+24, y+12, 24, th.surface)
	words(img, x+56, y+18, 40, 12, th.text)
	words(img, x+140, y+18, 160, 12, th.text)
	below := y + 49
	if notice {
		fill(img, image.Rect(x, below, content.Max.X, below+44), th.surface)
		fill(img, image.Rect(x, below+44, content.Max.X, below+45), th.errorC)
		disc(img, x+24, below+14, 16, th.errorC)
		disc(img, x+26, below+16, 12, th.surface)
		words(img, x+48, below+17, 520, 10, th.errorC)
		fill(img, box(x+600, below+8, 260, 28), th.border)
		fill(img, box(x+601, below+9, 258, 26), th.bg)
		words(img, x+610, below+17, 200, 10, th.text)
		below += 45
	}
	// A project card on the page.
	fill(img, box(x+24, below+40, 300, 120), th.border)
	fill(img, box(x+25, below+41, 298, 118), th.surface)
	words(img, x+40, below+60, 120, 12, th.text)
	words(img, x+40, below+90, 220, 10, th.text)
	return screen.Rect{X: x + 24, Y: y + 12, W: 24, H: 24}
}

// drawConsole draws the console window with its state dot (none when dot is
// the zero colour) and, when content is set, the server's screen in its canvas.
// It returns the canvas.
func drawConsole(img *image.RGBA, win image.Rectangle, th theme, dot color.RGBA, content bool) screen.Rect {
	fill(img, image.Rect(win.Min.X, win.Min.Y-30, win.Max.X, win.Min.Y), hex("#dcdde0"))
	x, y := win.Min.X, win.Min.Y
	fill(img, image.Rect(x, y, win.Max.X, y+48), th.surface)
	fill(img, image.Rect(x, y+47, win.Max.X, y+48), th.border)
	words(img, x+24, y+18, 60, 12, th.text)
	// The state pill.
	fill(img, box(x+100, y+12, 130, 24), th.border)
	fill(img, box(x+101, y+13, 128, 22), th.bg)
	if dot != (color.RGBA{}) {
		disc(img, x+110, y+20, 8, dot)
	}
	words(img, x+124, y+19, 90, 10, th.text)
	fill(img, box(win.Max.X-130, y+8, 110, 32), th.accent)
	canvas := image.Rect(x, y+48, win.Max.X, win.Max.Y)
	fill(img, canvas, black)
	if content {
		for i := range 12 {
			words(img, x+20, y+70+i*18, 400+(i*53)%300, 9, hex("#c0c0c0"))
		}
	}
	return screen.Rect{X: canvas.Min.X, Y: canvas.Min.Y, W: canvas.Dx(), H: canvas.Dy()}
}

func near(a, b, tol int) bool { return a-b <= tol && b-a <= tol }

func nearRect(a, b screen.Rect, tol int) bool {
	return near(a.X, b.X, tol) && near(a.Y, b.Y, tol) && near(a.W, b.W, tol) && near(a.H, b.H, tol)
}

func TestScreen(t *testing.T) {
	t.Run("TM_03_Icon", func(t *testing.T) {
		type icon struct {
			x, y, s int
			state   screen.IconState
		}
		cases := []struct {
			name  string
			panel image.Rectangle
			icons []icon
			pager bool // a non-square blue pager blob in the panel
			logo  bool // the open window's in-page logo outside the strips
		}{
			{"gnome_16_top_running", box(0, 0, screenW, 32), []icon{{1149, 8, 16, screen.IconRunning}}, false, true},
			{"xfce_22_top_stopped", box(0, 0, screenW, 40), []icon{{1130, 9, 22, screen.IconStopped}}, true, false},
			{"plasma_22_bottom_busy", image.Rect(0, 745, screenW, screenH), []icon{{985, 761, 22, screen.IconBusy}}, true, true},
			{"cinnamon_24_bottom_error", image.Rect(0, 755, screenW, screenH), []icon{{1085, 767, 24, screen.IconError}}, false, true},
			{"two_candidates", image.Rect(0, 745, screenW, screenH), []icon{{985, 761, 22, screen.IconRunning}, {940, 761, 22, screen.IconStopped}}, true, false},
			{"none", box(0, 0, screenW, 40), nil, true, true},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				img := newScreen(screenW, screenH, wallpaper)
				drawPanel(img, c.panel)
				if c.pager {
					fill(img, box(300, c.panel.Min.Y+c.panel.Dy()/2-10, 36, 20), iconBlue)
				}
				if c.logo {
					drawWindow(img, image.Rect(140, 130, 1040, 640), light, true, false)
				}
				for _, i := range c.icons {
					drawIcon(img, i.x, i.y, i.s, i.state, panelDark)
				}
				got, err := screen.FindIcon(img)
				if len(c.icons) != 1 {
					if err == nil {
						t.Fatalf("FindIcon = %+v, want an error for %d candidates", got, len(c.icons))
					}
					return
				}
				if err != nil {
					t.Fatalf("FindIcon: %v", err)
				}
				want := screen.Rect{X: c.icons[0].x, Y: c.icons[0].y, W: c.icons[0].s, H: c.icons[0].s}
				if !nearRect(got, want, 1) {
					t.Fatalf("FindIcon = %+v, want %+v", got, want)
				}
				state, err := screen.ReadIconState(img, got)
				if err != nil {
					t.Fatalf("ReadIconState: %v", err)
				}
				if state != c.icons[0].state {
					t.Errorf("ReadIconState = %q, want %q", state, c.icons[0].state)
				}
			})
		}
	})

	t.Run("TM_03_Size", func(t *testing.T) {
		cases := []struct {
			name string
			w, h int
			ok   bool
		}{
			{"desktop_1280x800", screenW, screenH, true},
			{"powered_off_640x480", 640, 480, false},
			{"other_1024x768", 1024, 768, false},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				err := screen.CheckSize(newScreen(c.w, c.h, black))
				if c.ok && err != nil {
					t.Errorf("CheckSize(%dx%d) = %v, want nil", c.w, c.h, err)
				}
				if !c.ok && err == nil {
					t.Errorf("CheckSize(%dx%d) = nil, want an error", c.w, c.h)
				}
			})
		}
	})

	t.Run("TM_03_Window", func(t *testing.T) {
		cases := []struct {
			name    string
			panel   image.Rectangle
			icon    icon2
			content image.Rectangle // empty when the window is closed
			title   bool
			th      theme
			notice  bool
			right   int
		}{
			{"plasma_light_notice", image.Rect(0, 745, screenW, screenH), icon2{985, 761, 22}, image.Rect(40, 30, 1240, 760), true, light, true, 1239},
			{"cachyos_dark_notice", image.Rect(0, 745, screenW, screenH), icon2{985, 761, 22}, image.Rect(40, 30, 1240, 760), true, dark, true, 1239},
			{"gnome_maximised_light", box(0, 0, screenW, 32), icon2{1149, 8, 16}, image.Rect(67, 32, 1280, 800), false, light, false, 1279},
			{"xfce_shifted_dark", box(0, 0, screenW, 40), icon2{1130, 9, 22}, image.Rect(0, 70, 1200, 800), true, dark, false, 1199},
			{"closed", image.Rect(0, 755, screenW, screenH), icon2{1085, 767, 24}, image.Rectangle{}, false, light, false, 0},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				img := newScreen(screenW, screenH, wallpaper)
				drawPanel(img, c.panel)
				drawIcon(img, c.icon.x, c.icon.y, c.icon.s, screen.IconRunning, panelDark)
				if c.content.Empty() {
					if logo, ok := screen.FindLogo(img); ok {
						t.Fatalf("FindLogo = %+v, true with the window closed, want false", logo)
					}
					return
				}
				want := drawWindow(img, c.content, c.th, c.title, c.notice)
				logo, ok := screen.FindLogo(img)
				if !ok {
					t.Fatal("FindLogo found no logo in the open window")
				}
				if !nearRect(logo, want, 1) {
					t.Fatalf("FindLogo = %+v, want %+v", logo, want)
				}
				right, ok := screen.WindowRight(img, logo)
				if !ok || !near(right, c.right, 2) {
					t.Errorf("WindowRight = %d, %v, want %d, true", right, ok, c.right)
				}
				if got := screen.HasNotice(img, logo); got != c.notice {
					t.Errorf("HasNotice = %v, want %v", got, c.notice)
				}
			})
		}
	})

	t.Run("TM_03_Console", func(t *testing.T) {
		none := color.RGBA{}
		cases := []struct {
			name    string
			console bool
			th      theme
			dot     color.RGBA
			content bool
			want    screen.ConsoleState
		}{
			{"absent", false, light, none, false, screen.ConsoleAbsent},
			{"connecting", true, light, light.warning, false, screen.ConsoleConnecting},
			{"connecting_no_dot", true, dark, none, false, screen.ConsoleConnecting},
			{"connected_light", true, light, light.success, true, screen.ConsoleConnected},
			{"connected_dark", true, dark, dark.success, true, screen.ConsoleConnected},
			{"disconnected_light", true, light, light.errorC, false, screen.ConsoleDisconnected},
			{"disconnected_dark", true, dark, dark.errorC, true, screen.ConsoleDisconnected},
			{"green_dot_empty_canvas", true, light, light.success, false, screen.ConsoleConnecting},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				img := newScreen(screenW, screenH, wallpaper)
				drawPanel(img, image.Rect(0, 745, screenW, screenH))
				drawWindow(img, image.Rect(40, 30, 1240, 740), c.th, true, false)
				var canvas screen.Rect
				if c.console {
					canvas = drawConsole(img, image.Rect(140, 90, 1140, 740), c.th, c.dot, c.content)
				}
				got, rect := screen.ReadConsole(img)
				if got != c.want {
					t.Fatalf("ReadConsole = %v, want %v", got, c.want)
				}
				if c.console && !nearRect(rect, canvas, 2) {
					t.Errorf("ReadConsole canvas = %+v, want %+v", rect, canvas)
				}
			})
		}
	})
}

type icon2 struct{ x, y, s int }
