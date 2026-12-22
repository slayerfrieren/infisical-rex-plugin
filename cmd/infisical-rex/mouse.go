package main

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	leftMargin = 2
	firstRow   = 6
)

// Render and hit-test from the same labels, including compact tab names.
type control struct {
	label string
	key   string
}

func controls(items []control, x int) (string, string) {
	var parts []string
	hit := ""
	for _, item := range items {
		width := lipgloss.Width(item.label)
		if x >= 0 && x < width {
			hit = item.key
		}
		x -= width + 2
		parts = append(parts, item.label)
	}
	return strings.Join(parts, "  "), hit
}

func (m *model) navigation(x int) (string, string) {
	if m.pickOnly {
		return emphasis.Render("Select account"), ""
	}
	if m.overlay {
		return emphasis.Render(titles[m.page]), ""
	}
	items := []control{{text.Render("←"), "left"}}
	for i, title := range titles[:quick] {
		label := title
		if m.width < 51 {
			label = label[:3]
		}
		if page(i) == m.page {
			label = emphasis.Render("[" + label + "]")
		} else {
			label = text.Render(label)
		}
		items = append(items, control{label, title})
	}
	items = append(items, control{text.Render("→"), "right"})
	if m.width >= 66 && (m.page == accounts || m.page == favorites) {
		recent := text.Render("Recent")
		if m.recent {
			recent = highlight.Render("[Recent]")
		}
		items = append(items, control{recent, "ctrl+y"})
	}
	return controls(items, x)
}

func (m *model) footer(x int) (string, string) {
	if m.pickOnly {
		return controls([]control{{"Enter Select", "enter"}, {"^P Path", "ctrl+p"}, {"^R Refresh", "ctrl+r"}, {"Esc Back", "esc"}}, x)
	}
	items := []control{{"? Help", "?"}, {"Esc Back", "esc"}, {"^R Refresh", "ctrl+r"}}
	if m.page != sessions && m.page != requests {
		items = append([]control{{"Tab Mode", "tab"}}, items...)
		if !m.manual {
			items = append(items, control{"^F Star", "ctrl+f"})
		}
	}
	if !m.manual {
		items = append(items, control{"^T Type", "ctrl+t"})
		if m.page != sessions {
			items = append(items, control{"^G Folder", "ctrl+g"})
		}
		if m.page != sessions && m.page != requests {
			items = append(items, control{"^N New", "ctrl+n"})
		}
	}
	if !m.overlay && !m.manual {
		items = append(items, control{"^B Filters", "ctrl+b"}, control{"^O Switch", "ctrl+o"})
		if m.page == accounts || m.page == favorites {
			items = append(items, control{"^Y Recent", "ctrl+y"})
		}
	}
	// Only display complete controls, especially the fresh-connection action.
	remaining := m.width - 2*leftMargin
	for i, item := range items {
		remaining -= lipgloss.Width(item.label)
		if remaining < 0 {
			items = items[:i]
			break
		}
		remaining -= 2
	}
	return controls(items, x)
}

func (m *model) button() string {
	if m.busy != "" || m.page == requests && !m.requestReady(m.selected()) || m.selected().Pending || (!m.manual && (len(m.visible) == 0 || m.selected().Blocked != "")) {
		return ""
	}
	if m.page == sessions {
		if m.selected().Remote {
			return "[Reconnect]"
		}
		return "[Focus]"
	}
	return "[Open]"
}

func (m *model) listWidth() int {
	width := max(1, m.width-2*leftMargin)
	if m.wide() {
		return width * 60 / 100
	}
	return width
}

func (m *model) click(event tea.MouseClickMsg) tea.Cmd {
	if event.Button != tea.MouseLeft || event.Mod != 0 || m.tooSmall() {
		return nil
	}
	x, y := event.X-leftMargin, event.Y
	width := m.width - 2*leftMargin
	if x < 0 || x >= width {
		return nil
	}
	if p := m.choice; p != nil {
		if p.action == "filters" && y >= 4 {
			i := max(0, p.cursor-(m.height-5)+1) + y - 4
			if i <= len(p.folders)+len(p.kinds) {
				p.cursor = i
				return m.pickKey("space", "")
			}
		}
		if p.action == "scope" && (y == 2 || y == 3) {
			p.cursor = y - 2
		}
		return nil
	}
	if y == 0 && x >= width-3 {
		if m.form != nil {
			if m.reviewOnly && m.busy == "" {
				return tea.Quit
			}
			if m.busy != "" {
				return nil
			}
			m.form = nil
			return nil
		}
		if m.help {
			m.help = false
			return nil
		}
		if m.busy == "" || m.loading() {
			return tea.Quit
		}
	}
	if m.busy != "" || m.help {
		return nil
	}
	if m.form != nil {
		return m.formClick(x, y)
	}
	switch y {
	case 1:
		_, key := m.navigation(x)
		if key == "left" || key == "right" || key == "ctrl+y" {
			return m.shortcut(key, "")
		}
		for i, title := range titles[:quick] {
			if key == title {
				return m.changePage(page(i))
			}
		}
	case m.height - 2:
		if x < len(m.button()) {
			return m.shortcut("enter", "")
		}
	case m.height - 1:
		_, key := m.footer(x)
		if key != "" {
			return m.shortcut(key, "")
		}
	default:
		if y >= firstRow && y < firstRow+m.capacity() && x < m.listWidth() {
			index := m.offset + y - firstRow
			if index < len(m.visible) {
				m.cursor = index
				m.notice = ""
			}
		}
	}
	return nil
}
