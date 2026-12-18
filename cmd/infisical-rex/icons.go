package main

import (
	"bytes"
	"embed"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
)

//go:embed icons/*.png
var iconFiles embed.FS

// Reuse the same image pointers across rows and frames so Bubble Tea can
// move an existing Kitty placement without uploading the pixels again.
var resourceLogos = sync.OnceValue(func() map[string]image.Image {
	logos := make(map[string]image.Image)
	files, _ := iconFiles.ReadDir("icons")
	for _, file := range files {
		data, err := iconFiles.ReadFile("icons/" + file.Name())
		if err != nil {
			continue
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			continue
		}
		asset := strings.TrimSuffix(file.Name(), ".png")
		logos[asset] = paddedLogo(asset, img)
	}
	return logos
})

// Rex fills the whole cell with each image. Leave transparent space between
// rows, with a little more around solid square marks to balance their weight.
func paddedLogo(asset string, img image.Image) image.Image {
	pad := 16
	if asset == "windows11" || asset == "clickhouse" {
		pad = 24
	}
	size := img.Bounds().Size()
	tile := image.NewRGBA(image.Rect(0, 0, size.X+2*pad, size.Y+2*pad))
	dst := tile.Bounds().Inset(pad)
	switch asset {
	case "amazonwebservices", "cockroachlabs", "mysql", "microsoftsqlserver":
		// Trace fine dark strokes with a light edge instead of a white box.
		for _, offset := range []image.Point{{-3, 0}, {3, 0}, {0, -3}, {0, 3}} {
			draw.DrawMask(tile, dst.Add(offset), image.White, image.Point{}, img, img.Bounds().Min, draw.Over)
		}
	}
	draw.Draw(tile, dst, img, img.Bounds().Min, draw.Over)
	return tile
}

// Build placements with the text in each view. A nil list keeps the original
// text layout on terminals without graphics support.
type iconList []tea.Image

func (icons *iconList) place(kind string, x, y, rows int) bool {
	if icons == nil {
		return false
	}
	img := resourceLogos()[resources[kind].asset]
	if img == nil {
		return false
	}
	*icons = append(*icons, tea.Image{Image: img, X: x, Y: y, Width: 2 * rows, Height: rows})
	return true
}

func (icons *iconList) label(kind string, x, y int) string {
	if icons.place(kind, x, y, 1) {
		return "   " + resources[kind].name
	}
	return resourceLabel(kind)
}
