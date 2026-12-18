package main

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Render with the same ink as the terminal's cyan text. If Rex doesn't
// report its palette or support inline graphics, keep the text dot grid.
type halftone struct {
	graphics bool
	ink      color.NRGBA
	last     *image.NRGBA
	frame    int
}

func (h *halftone) palette(reply string) {
	value, ok := strings.CutPrefix(reply, "\x1b]4;6;")
	if !ok {
		return
	}
	value = strings.TrimSuffix(strings.TrimSuffix(value, "\x1b\\"), "\a")
	if c := ansi.XParseColor(value); c != nil {
		h.ink = color.NRGBAModel.Convert(c).(color.NRGBA)
		h.last = nil
	}
}

func (h *halftone) ready() bool { return h.graphics && h.ink.A != 0 }

// The same 52×24 mask drives both renderers. Decode each Braille cell's
// two columns in reading order, keeping the dot centers fixed across frames.
var logoDots = func() []image.Point {
	bits := [4][2]uint{{0, 3}, {1, 4}, {2, 5}, {6, 7}}
	var dots []image.Point
	for y, line := range logo {
		for x, ch := range []rune(line) {
			if ch == ' ' {
				continue
			}
			for dy, pair := range bits {
				for dx, bit := range pair {
					if (ch-0x2800)&(1<<bit) != 0 {
						dots = append(dots, image.Pt(2*x+dx, 4*y+dy))
					}
				}
			}
		}
	}
	return dots
}()

func (h *halftone) render(frame int, motion bool) *image.NRGBA {
	frame %= logoFrames
	if !motion {
		frame = -1
	}
	if h.last != nil && h.frame == frame {
		return h.last
	}
	const pitch = 8
	img := image.NewNRGBA(image.Rect(0, 0, 2*logoWidth*pitch, 4*len(logo)*pitch))
	for _, dot := range logoDots {
		// A diagonal wave varies dot area while keeping the ink color steady.
		radius := 3.1
		if motion {
			phase := float64(dot.X)/52 + float64(dot.Y)/96 - float64(frame)/logoFrames
			radius = 2.75 + .95*math.Cos(2*math.Pi*phase)
		}
		for y := range pitch {
			for x := range pitch {
				d := math.Hypot(float64(x)-3.5, float64(y)-3.5)
				coverage := min(1, max(0, radius+.5-d))
				ink := h.ink
				ink.A = uint8(255*coverage + .5)
				img.SetNRGBA(dot.X*pitch+x, dot.Y*pitch+y, ink)
			}
		}
	}
	h.last, h.frame = img, frame
	return img
}
