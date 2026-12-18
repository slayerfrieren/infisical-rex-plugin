package main

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const frameInterval = time.Second / 30

// Each Braille cell gives the mark a 2×4 dot grid. The silhouette stays
// fixed while a narrow diagonal highlight moves through the terminal palette.
var logo = [...]string{
	"  ⣠⣴⣾⣿⣿⣿⣷⣶⣤⡀  ⢀⣤⣶⣾⣿⣿⣿⣷⣦⣄  ",
	"⢠⣾⣿⡿⠟⠋⠉⠉⠛⢿⣿⣿⣦⣴⣿⣿⡿⠛⠉⠉⠙⠻⢿⣿⣷⡄",
	"⣾⣿⣿⠁      ⠙⣿⣿⣿⣿⠋      ⠈⣿⣿⣷",
	"⢿⣿⣿⡀      ⣠⣿⣿⣿⣿⣄      ⢀⣿⣿⡿",
	"⠘⢿⣿⣷⣦⣄⣀⣀⣤⣾⣿⣿⠟⠻⣿⣿⣷⣤⣀⣀⣠⣴⣾⣿⡿⠃",
	"  ⠙⠻⢿⣿⣿⣿⡿⠿⠛⠁  ⠈⠛⠿⢿⣿⣿⣿⡿⠟⠋  ",
}

const logoWidth = 26
const logoFrames = 90

func logoLine(line string, row, frame int, motion bool) string {
	if !motion {
		return warning.Render(line)
	}
	// Stagger the rows by fractional cells. Both ends of the cycle are
	// outside the mark, so the light can wrap without flashing.
	phase := float64((frame+9)%logoFrames) / logoFrames
	center := int(phase*(logoWidth+12)+float64(row)*0.65) - 8
	runes := []rune(line)
	i := 0
	run := func(end int, style lipgloss.Style) string {
		end = min(len(runes), max(i, end))
		part := style.Render(string(runes[i:end]))
		i = end
		return part
	}
	bright := warning.Bold(true)
	return run(center-4, warning) + run(center-2, bright) +
		run(center+1, heading) + run(center+3, bright) + run(len(runes), warning)
}

func (m *model) showLogo() bool {
	return m.loading() && !m.overlay && !m.tooSmall() && m.height >= 18
}

func (m *model) logoStart() int { return (m.height - 8 - len(logo) - 2) / 2 }

func (m *model) loadingPanel(width int) []string {
	lines := make([]string, max(0, m.height-8))
	if !m.showLogo() {
		return lines
	}
	start := m.logoStart()
	if !m.graphics {
		pad := strings.Repeat(" ", (width-logoWidth)/2)
		for j, line := range logo {
			lines[start+j] = pad + logoLine(line, j, m.frame, m.motion)
		}
	}
	label := m.action()
	lines[start+len(logo)+1] = strings.Repeat(" ", max(0, (width-lipgloss.Width(label))/2)) + label
	return lines
}

type sweepTick struct {
	id int
	at time.Time
}

func (m *model) transition(cmd tea.Cmd) tea.Cmd {
	if !m.motion || m.overlay || m.loading() {
		return cmd
	}
	m.sweepID++
	m.sweepStart = time.Now()
	m.sweep = 0
	return tea.Batch(cmd, sweepAfter(m.sweepID))
}

func sweepAfter(id int) tea.Cmd {
	return tea.Tick(time.Second/60, func(t time.Time) tea.Msg { return sweepTick{id, t} })
}

func (m *model) advanceSweep(msg sweepTick) tea.Cmd {
	if msg.id != m.sweepID {
		return nil
	}
	t := float64(msg.at.Sub(m.sweepStart)) / float64(340*time.Millisecond)
	if t >= 1 {
		m.sweep = 0
		return nil
	}
	m.sweep = t * t * (3 - 2*t)
	return sweepAfter(m.sweepID)
}

func (m *model) divider(width int) string {
	if m.sweep == 0 {
		return rule.Render(strings.Repeat("─", width))
	}
	radius := max(4, width/9)
	center := int(m.sweep*float64(width+2*radius)) - radius
	// Emit whole runs so a wide pane needs only seven style changes.
	i := 0
	run := func(end int, style lipgloss.Style) string {
		end = min(width, max(i, end))
		part := style.Render(strings.Repeat("─", end-i))
		i = end
		return part
	}
	return run(center-radius, rule) + run(center-radius*2/3, text) +
		run(center-radius/3, resource) + run(center+radius/3, highlight) +
		run(center+radius*2/3, resource) + run(center+radius, text) + run(width, rule)
}
