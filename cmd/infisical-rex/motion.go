package main

import (
	tea "charm.land/bubbletea/v2"
	"math"
	"strings"
	"time"
)

// Sample a rotating octahedron in character cells. The spinner supplies the
// clock only while an operation is pending. No extra I/O or artificial delay.
func crystal(frame int) []string {
	const w, h = 25, 9
	type point struct{ x, y, z float64 }
	var pixels [h][w]byte
	var depth [h][w]float64
	plot := func(p point, mark byte) {
		x, y := 12+int(math.Round(p.x*8)), 4+int(math.Round(p.y*3.4))
		if x >= 0 && x < w && y >= 0 && y < h && (pixels[y][x] == 0 || depth[y][x] < p.z) {
			pixels[y][x], depth[y][x] = mark, p.z
		}
	}
	a := float64(frame) * math.Pi / 18
	var v [6]point
	v[4], v[5] = point{0, -1.2, -.25}, point{0, 1.2, .25}
	for i := range 4 {
		angle := a + float64(i)*math.Pi/2
		v[i] = point{math.Cos(angle), -.29 * math.Sin(angle), math.Sin(angle)}
	}
	for i := range 4 {
		for _, j := range []int{(i + 1) % 4, 4, 5} {
			for k := range 24 {
				t := float64(k) / 24
				p := point{v[i].x*(1-t) + v[j].x*t, v[i].y*(1-t) + v[j].y*t, v[i].z*(1-t) + v[j].z*t}
				mark := byte('.')
				if p.z >= 0 {
					mark = '+'
				}
				if p.z > .53 {
					mark = '#'
				}
				plot(p, mark)
			}
		}
	}
	for i := range 100 {
		b := float64(i) * math.Pi / 50
		mark := byte('.')
		if i == frame*4%100 {
			mark = '@'
		}
		plot(point{1.45 * math.Cos(b), .3*math.Sin(b) - .24*math.Cos(b), 1.4 * math.Sin(b)}, mark)
	}
	var lines []string
	for _, line := range pixels {
		var out strings.Builder
		for _, ch := range line {
			switch ch {
			case 0:
				out.WriteByte(' ')
			case '.':
				out.WriteString(violet.Render("."))
			default:
				out.WriteString(mint.Render(string(ch)))
			}
		}
		lines = append(lines, out.String())
	}
	return lines
}

func icon(kind string) string {
	switch kind {
	case "ssh":
		return ">_"
	case "postgres", "mysql", "mongodb", "mssql", "clickhouse", "redis":
		return "▤ "
	case "kubernetes":
		return "⎈ "
	case "aws", "aws-iam", "azure", "gcp":
		return "☁ "
	case "PAM proxy":
		return "⇄ "
	default:
		return "◇ "
	}
}

type sweepTick int

func (m *model) transition(cmd tea.Cmd) tea.Cmd {
	if !m.motion || m.overlay {
		return cmd
	}
	m.sweepID++
	m.sweep = 1
	return tea.Batch(cmd, sweepAfter(m.sweepID))
}

func sweepAfter(id int) tea.Cmd {
	return tea.Tick(28*time.Millisecond, func(time.Time) tea.Msg { return sweepTick(id) })
}

func (m *model) divider(width int) string {
	if m.sweep == 0 {
		return muted.Render(strings.Repeat("─", width))
	}
	left := width * m.sweep / 7
	n := min(6, width-left)
	return muted.Render(strings.Repeat("─", left)) + mint.Render(strings.Repeat("━", n)) + muted.Render(strings.Repeat("─", width-left-n))
}
