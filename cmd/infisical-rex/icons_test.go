package main

import (
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLogoMargins(t *testing.T) {
	for name, img := range resourceLogos() {
		bounds := img.Bounds()
		ink := image.Rectangle{}
		for y := 0; y < bounds.Dy(); y++ {
			for x := 0; x < bounds.Dx(); x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
					ink = ink.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if ink.Empty() || !ink.In(bounds.Inset(bounds.Dx()/10)) {
			t.Errorf("%s: expected visible logo with transparent spacing, got %v in %v", name, ink, bounds)
		}
	}
}

// Mirror Infisical's PamAccountType independently of our aliases and local
// pane kinds so a missing mapping can't silently skip the layout tests.
// https://github.com/Infisical/infisical/blob/main/backend/src/ee/services/pam/pam-enums.ts
func TestPAMAccountIcons(t *testing.T) {
	for _, kind := range []string{
		"ssh", "postgres", "cockroachdb", "mysql", "mssql", "oracledb",
		"mongodb", "redis", "snowflake", "clickhouse", "kubernetes", "aws-iam",
		"gcp-service-account", "azure-cli", "windows", "windows-ad",
	} {
		info := resources[kind]
		if info.name == "" || info.glyph == "" || resourceLogos()[info.asset] == nil {
			t.Errorf("missing label, fallback or image for %q", kind)
		}
	}
}

func TestResourceImages(t *testing.T) {
	m := loaded(accounts)
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})
	for kind, info := range resources {
		if info.asset == "" {
			continue
		}
		logo := resourceLogos()[info.asset]
		if logo == nil || logo.Bounds().Empty() {
			t.Fatalf("missing asset for %s", kind)
		}
		m.data.Rows[0].Type = kind
		m.data.Rows[0].Status = "Unavailable"
		m.data.Rows[0].Path = strings.Repeat("界", 24)
		for _, width := range []int{34, 48, 49, 79, 80, 96, 166} {
			m.width = width
			v := m.View()
			lines := strings.Split(ansi.Strip(v.Content), "\n")
			if len(v.Images) == 0 {
				t.Fatalf("no icons at %d", width)
			}
			for _, im := range v.Images {
				if im.X < 0 || im.Y < 0 || im.X+im.Width > width || im.Y+im.Height > len(lines) {
					t.Fatal("out of bounds", im.X, im.Y)
				}
				for y := im.Y; y < im.Y+im.Height; y++ {
					if strings.TrimSpace(ansi.Cut(lines[y], im.X, im.X+im.Width)) != "" {
						t.Fatalf("icon covers text at width %d: %q", width, lines[y])
					}
				}
			}
			if v.Images[0].Image != logo || v.Images[len(v.Images)-1].Image != logo {
				t.Fatal("wrong icon", kind)
			}
			if width >= 49 && !strings.Contains(lines[firstRow], info.name+"  ") {
				t.Fatalf("missing name or gutter at %d: %s", width, lines[firstRow])
			}
		}
	}
}

func TestIconLifecycle(t *testing.T) {
	m := loaded(accounts)
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})
	m.width, m.height = 80, 18
	m.data.Rows = append(m.data.Rows, m.data.Rows...)
	m.data.Rows = append(m.data.Rows, m.data.Rows...)
	m.filter()
	m.key(press(tea.KeyEnd))
	v := m.View()
	if m.offset == 0 || len(v.Images) != m.capacity()+1 {
		t.Fatal("icons outside the viewport")
	}
	for i, im := range v.Images[:m.capacity()] {
		r := m.data.Rows[m.visible[m.offset+i]]
		if im.Y != firstRow+i || im.Image != resourceLogos()[resources[r.Type].asset] {
			t.Fatal("scroll drift")
		}
	}
	m.input("postgres")
	v = m.View()
	if len(v.Images) != 5 || v.Images[0].Image != v.Images[3].Image {
		t.Fatal("filter or reuse")
	}
	m.activate(true)
	v = m.View()
	if len(v.Images) != 1 || v.Images[0].Y != 15 || v.Images[0].Image != resourceLogos()["postgresql"] {
		t.Fatal("review icon")
	}
	m.form = nil
	m.help = true
	if len(m.View().Images) != 0 {
		t.Fatal("icons behind help")
	}
	m.help = false
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks})
	v = m.View()
	if len(v.Images) != 0 || !strings.Contains(v.Content, resourceLabel("postgres")) {
		t.Fatal("text fallback")
	}
	m.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})
	m.input("unknown")
	if len(m.View().Images) != 0 {
		t.Fatal("stale icons")
	}
}
