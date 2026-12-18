package main

import (
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const frameInterval = time.Second / 30

// Half blocks keep the two loops connected even on an 18-row popup.
var logo = [...]string{
	"    ▄██████▄      ▄██████▄    ",
	"  ▄███▀▀▀▀███▄  ▄███▀▀▀▀███▄  ",
	" ███▀      ▀██▄▄██▀      ▀███ ",
	"███         ██████         ███",
	"███         ██████         ███",
	" ███▄      ▄██▀▀██▄      ▄███ ",
	"  ▀███▄▄▄▄███▀  ▀███▄▄▄▄███▀  ",
	"    ▀██████▀      ▀██████▀    ",
}

var glint = func() []lipgloss.Style {
	var styles []lipgloss.Style
	for _, c := range []string{"#F8FAE6", "#F6F9D8", "#F4F8C9", "#F2F8BB", "#F1F7AC", "#EFF69E", "#EDF58F", "#EBF481", "#E9F472", "#E8F364", volt} {
		styles = append(styles, lipgloss.NewStyle().Foreground(lipgloss.Color(c)))
	}
	return styles
}()

func (m *model) showLogo() bool {
	return m.loading() && !m.overlay && !m.tooSmall() && m.height >= 18
}

func (m *model) loadingPanel(width int) []string {
	lines := make([]string, max(0, m.height-8))
	if !m.showLogo() {
		return lines
	}
	frame := 0
	if m.motion {
		frame = m.frame
	}
	start := (len(lines) - len(logo) - 2) / 2
	pad := strings.Repeat(" ", (width-lipgloss.Width(logo[0]))/2)
	// Trace the infinity sign in cell coordinates. Only the light moves.
	a := 2 * math.Pi * float64(frame%90) / 90
	s := math.Sin(a)
	x := 14.5 + 13*s
	y := 3.5 + 2.1*math.Sin(2*a)/(1-.52*s*s)
	for j, line := range logo {
		var out strings.Builder
		i := 0
		for _, ch := range line {
			if ch == ' ' {
				out.WriteByte(' ')
			} else {
				d := math.Hypot(float64(i)-x, 2*(float64(j)-y))
				shade := 0
				if m.motion {
					shade = max(0, len(glint)-1-int(d*1.55))
				}
				out.WriteString(glint[shade].Render(string(ch)))
			}
			i++
		}
		lines[start+j] = pad + out.String()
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
	if !m.motion || m.overlay {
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
		return muted.Render(strings.Repeat("─", width))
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
	return run(center-radius, muted) + run(center-radius*2/3, violet) +
		run(center-radius/3, resource) + run(center+radius/3, highlight) +
		run(center+radius*2/3, resource) + run(center+radius, violet) + run(width, muted)
}
