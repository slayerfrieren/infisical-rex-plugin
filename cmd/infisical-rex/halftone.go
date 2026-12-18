package main

import (
	"image"
	"image/color"
	"math"
)

// Infisical Volt. Only the native mark uses a fixed color.
var volt = color.NRGBA{R: 0xe6, G: 0xf2, B: 0x56, A: 255}

type halftone struct {
	last  *image.NRGBA
	frame int
}

// The static mark shares its 52×24 mask with the fallback. Decode each cell's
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

// A 1:2 Lissajous curve keeps the two loops of the Infisical mark.
// A small phase drift flexes the crossing without moving the dot lattice.
type scopePoint struct{ x, y, light float64 }

func scopeTrace(frame int) []scopePoint {
	const steps = 480
	phase := 2 * math.Pi * float64(frame) / logoFrames
	drift := .34 * math.Sin(phase)
	points := make([]scopePoint, steps)
	for i := range points {
		age := float64(i) / steps
		t := phase - 2*math.Pi*age
		points[i] = scopePoint{
			x:     logoWidth + (logoWidth-4)*math.Sin(t),
			y:     float64(2*len(logo)) + float64(2*len(logo)-4)*math.Sin(2*t+drift),
			light: math.Exp(-3 * age),
		}
	}
	return points
}

// The trace changes the size of the dots at fixed coordinates. Sample the
// brighter pass where the two lobes cross so the center never flashes.
func scopeRadius(points []scopePoint, x, y float64) float64 {
	radius := 0.0
	for i := 0; i < len(points); i += 3 {
		p := points[i]
		dx, dy := p.x-x, p.y-y
		d2 := dx*dx + dy*dy
		if d2 < 15 {
			// Ease out the edges of the tube and leave a fine channel for the beam.
			band := min(1, max(0, (15-d2)/13)) * min(1, .25+d2*.7)
			radius = max(radius, band*(1.8+2*p.light))
		}
	}
	return radius
}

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
	var trace []scopePoint
	if motion {
		trace = scopeTrace(frame)
	}
	dotAt := func(col, row int, radius float64) {
		if radius < .15 {
			return
		}
		for y := range pitch {
			for x := range pitch {
				d := math.Hypot(float64(x)-3.5, float64(y)-3.5)
				coverage := min(1, max(0, radius+.5-d))
				// A soft dark rim keeps yellow dots visible on light themes.
				rim := .65 * min(1, radius) * min(1, max(0, radius+1.5-d)) * (1 - coverage)
				alpha := coverage + rim
				if alpha == 0 {
					continue
				}
				ink := volt
				ink.R = uint8(float64(ink.R)*coverage/alpha + .5)
				ink.G = uint8(float64(ink.G)*coverage/alpha + .5)
				ink.B = uint8(float64(ink.B)*coverage/alpha + .5)
				ink.A = uint8(255*alpha + .5)
				img.SetNRGBA(col*pitch+x, row*pitch+y, ink)
			}
		}
	}
	if motion {
		for y := range 4 * len(logo) {
			for x := range 2 * logoWidth {
				dotAt(x, y, scopeRadius(trace, float64(x)+.5, float64(y)+.5))
			}
		}
	} else {
		for _, dot := range logoDots {
			dotAt(dot.X, dot.Y, 3.1)
		}
	}
	// Paint the fading beam over the halftone.
	for _, p := range trace {
		cx, cy := p.x*pitch, p.y*pitch
		radius := 1.65 + 3.9*math.Pow(p.light, 90)
		for y := int(cy) - 6; y <= int(cy)+6; y++ {
			for x := int(cx) - 6; x <= int(cx)+6; x++ {
				coverage := min(1, max(0, radius+.5-math.Hypot(float64(x)+.5-cx, float64(y)+.5-cy)))
				a := uint8(255 * coverage * (.25 + .75*p.light))
				if a > img.NRGBAAt(x, y).A {
					c := volt
					c.A = a
					img.SetNRGBA(x, y, c)
				}
			}
		}
	}
	h.last, h.frame = img, frame
	return img
}
