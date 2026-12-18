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
		// Keep fine, dark strokes visible on a dark terminal.
		switch asset {
		case "amazonwebservices", "cockroachlabs", "mysql", "microsoftsqlserver":
			tile := image.NewRGBA(img.Bounds())
			draw.Draw(tile, tile.Bounds(), image.White, image.Point{}, draw.Src)
			draw.Draw(tile, tile.Bounds(), img, image.Point{}, draw.Over)
			img = tile
		}
		logos[asset] = img
	}
	return logos
})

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
