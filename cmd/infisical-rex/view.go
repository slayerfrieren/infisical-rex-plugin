package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Leave the terminal's foreground and background unset. The basic ANSI
// slots follow Rex's palette, including custom light and dark themes.
var (
	text      = lipgloss.NewStyle()
	heading   = text.Bold(true)
	highlight = heading.Foreground(lipgloss.Cyan)
	resource  = text.Foreground(lipgloss.Cyan)
	accent    = heading.Foreground(lipgloss.Green)
	emphasis  = heading.Foreground(lipgloss.Magenta)
	warning   = text.Foreground(lipgloss.Yellow)
	danger    = text.Foreground(lipgloss.Red)
	selected  = heading.Reverse(true)
	rule      = text.Faint(true)
)

func statusStyle(status string) lipgloss.Style {
	switch status {
	case "Direct", "Granted", "Active", "Running":
		return accent
	case "Approval", "Prompt":
		return warning.Bold(true)
	case "Pending":
		return emphasis
	case "Unavailable", "Expired":
		return danger.Bold(true)
	default:
		return text
	}
}

func cell(s string, width int) string {
	s = ansi.Truncate(printable(s), max(0, width), "…")
	return s + strings.Repeat(" ", max(0, width-lipgloss.Width(s)))
}

func (m *model) tooSmall() bool { return m.width < 34 || m.height < 13 }
func (m *model) wide() bool     { return m.width >= 80 && m.height >= 18 }
func (m *model) capacity() int {
	if m.wide() {
		return max(1, m.height-9)
	}
	return max(1, m.height-11)
}

func (m *model) details(label string) []string {
	r := m.selected()
	if r.ID == "" {
		return nil
	}
	name := heading.Render(printable(r.Path))
	kind := resource.Render(label)
	state := statusStyle(r.Status).Render(printable(r.Status))
	field := func(label, value string) string {
		return text.Render(cell(label, 9)) + value
	}
	if m.page == sessions {
		if r.Remote {
			left := remaining(r.Expiry, m.now)
			tone := accent
			if left == "Expired" || left == "Unknown" {
				tone = statusStyle(left)
			}
			return []string{name, field("Time left", tone.Render(" "+left)), kind, field("Started", localStamp(r.Started)), field("Expires", localStamp(r.Expiry)), "", field("Session", printable(r.ID)), "Reconnect requests fresh access."}
		}
		if !m.wide() {
			return []string{kind + " · " + name, printable(r.Endpoint)}
		}
		return []string{name, kind + " · " + state, printable(r.Endpoint), text.Render("Local process status only")}
	}
	checks := printable(r.Checks)
	if checks == "" {
		checks = "None listed"
	}
	info := printable(r.Description)
	if r.Blocked != "" {
		info = danger.Render(printable(r.Blocked))
	}
	if !m.wide() {
		if r.Blocked == "" {
			info = field("Checks", checks)
		}
		return []string{kind + " · " + name, info}
	}
	detail := []string{name, kind + "  " + printable(r.Template), "", field("Access", state), field("Checks", checks)}
	if r.Maximum > 0 {
		detail = append(detail, field("Limit", fmt.Sprintf("%d min", r.Maximum/60)))
	}
	if r.Expiry != "" {
		detail = append(detail, field("Grant", remaining(r.Expiry, m.now)))
	}
	return append(detail, "", info)
}

func (m *model) table(width int, icons *iconList) []string {
	if m.loading() {
		return m.loadingPanel(width)
	}
	left := m.listWidth()
	// Reserve real cells for both gutters, even when a value is truncated.
	accessWidth := len("Unavailable")
	if m.page == sessions {
		accessWidth = len("STATE / LEFT")
	}
	kindWidth := 0
	if left >= 45 {
		// CockroachDB needs 11 cells plus the symbol and gutter.
		kindWidth = max(15, min(17, left-31))
		if icons != nil {
			kindWidth = max(16, kindWidth)
		}
	}
	nameWidth := left - kindWidth - accessWidth
	columns := func(name, kind, access string) (string, string, string) {
		name = cell(name, nameWidth-2) + "  "
		if kindWidth == 0 {
			kind = ""
		} else {
			kind = cell(kind, kindWidth-2) + "  "
		}
		return name, kind, cell(access, accessWidth)
	}
	title, state := "ACCOUNT", "ACCESS"
	if m.page == sessions {
		title, state = "PANE / ACCOUNT", "STATE / LEFT"
	}
	a, b, c := columns(title, "TYPE", state)
	lines := []string{heading.Render(a + b + c)}
	count := m.capacity()
	start := m.offset
	for i := start; i < start+count; i++ {
		line := strings.Repeat(" ", left)
		if i < len(m.visible) {
			r := m.data.Rows[m.visible[i]]
			name := r.Path
			if r.Star {
				name = "★ " + name
			}
			prefix := "  "
			if i == m.cursor {
				prefix = "› "
			}
			kind, status := "", r.Status
			if kindWidth > 0 {
				kind = icons.label(r.Type, leftMargin+nameWidth, firstRow+i-start)
			}
			if r.Remote {
				if icons == nil || resourceLogos()[resources[r.Type].asset] == nil {
					kind = "PAM " + r.Type
				}
				status = remaining(r.Expiry, m.now)
			}
			name, kind, access := columns(prefix+name, kind, status)
			if i == m.cursor {
				line = selected.Render(name + kind + access)
			} else {
				tone := statusStyle(r.Status)
				if r.Remote && (status == "Expired" || status == "Unknown") {
					tone = statusStyle(status)
				}
				line = name + resource.Render(kind) + tone.Render(access)
			}
		} else if i == 0 && m.busy == "" {
			empty := "No matches"
			if m.manual {
				empty = "Enter a folder/account path."
			} else if m.query == "" && m.kind == "" && m.folder == "" {
				switch m.page {
				case favorites:
					empty = "Use Ctrl+F in Accounts to star an account."
				case requests:
					empty = "No pending requests."
				case sessions:
					empty = "No PAM panes in this session."
				default:
					empty = "No accessible accounts."
				}
			}
			if m.data.Error != "" && !m.manual {
				empty = m.data.Error
			}
			line = text.Render(cell(empty, left))
		}
		lines = append(lines, line)
	}
	r := m.selected()
	if !m.wide() {
		label := resourceLabel(r.Type)
		if r.ID != "" && !r.Remote {
			label = icons.label(r.Type, leftMargin, firstRow+count)
		}
		details := m.details(label)
		for i := 0; i < 2; i++ {
			s := ""
			if i < len(details) {
				s = details[i]
			}
			lines = append(lines, s)
		}
		return lines
	}
	side := []string{emphasis.Render("DETAILS")}
	label := resourceLabel(r.Type)
	large := r.ID != "" && icons.place(r.Type, leftMargin+left+3, firstRow, 2)
	if large {
		label = resources[r.Type].name
	}
	for _, s := range m.details(label) {
		inset := ""
		if large && len(side) <= 2 {
			inset = "     "
		}
		for _, line := range strings.Split(ansi.Wrap(s, width-left-3-len(inset), ""), "\n") {
			side = append(side, inset+line)
		}
	}
	for i := range lines {
		lines[i] += rule.Render(" │ ")
		if i < len(side) {
			lines[i] += side[i]
		}
	}
	return lines
}

func (m *model) action() string {
	if m.busy != "" {
		label := map[string]string{"catalog": "Loading accounts", "panes": "Checking Rex panes", "star": "Saving favorite", "open": "Opening tab", "focus": "Focusing pane", "lookup": "Checking open tabs", "reconnect": "Checking account access"}[m.busy]
		if m.motion && !m.showLogo() {
			label = m.spinner.View() + "  " + label
		}
		return heading.Render(label + "…")
	}
	if m.notice != "" {
		return warning.Render(printable(m.notice))
	}
	if m.page == requests {
		return warning.Render("Read only   Ctrl+R to refresh")
	}
	if m.page == sessions {
		if len(m.visible) == 0 {
			return text.Render("Ctrl+R Refresh")
		}
		if m.selected().Remote {
			return accent.Render(m.button() + "  Enter   Review new access")
		}
		return accent.Render(m.button() + "  Enter   Focus pane")
	}
	if m.selected().Blocked != "" {
		return danger.Bold(true).Render("Unavailable for launch")
	}
	if !m.manual && len(m.visible) == 0 {
		return text.Render("Ctrl+R Refresh   Ctrl+P Path")
	}
	choices, i := m.modes()
	return accent.Render(m.button() + "  Enter   " + choices[i])
}

func (m *model) View() tea.View {
	width := max(1, m.width-2*leftMargin)
	var icons *iconList
	if m.graphics && !m.tooSmall() {
		icons = new(iconList)
	}
	header := warning.Bold(true).Render("∞") + highlight.Render(" Infisical") + "  " + text.Render("PAM")
	if m.demo {
		header += warning.Render("  DEMO")
	}
	caption := ansi.Truncate(printable(m.data.Caption), max(0, width-lipgloss.Width(header)-6), "…")
	pad := max(1, width-lipgloss.Width(header)-lipgloss.Width(caption)-5)
	nav, _ := m.navigation(-1)
	lines := []string{header + strings.Repeat(" ", pad) + emphasis.Render(caption) + text.Render("  [x]"), nav}
	if m.form != nil {
		lines = m.formView(width, icons)
	} else if m.help {
		lines = append(lines, "", accent.Render("Keyboard shortcuts"),
			"← →       Switch views in the full browser",
			"↑ ↓       Select a row     PgUp / PgDn  Page",
			"Ctrl+T    Cycle types      Ctrl+G       Cycle folders",
			"Ctrl+U    Clear search     Ctrl+R       Reload",
			"Ctrl+F    Toggle star      Ctrl+P       Manual path",
			"Tab       Change mode      Ctrl+N       New connection",
			"Enter     Open or focus    Esc          Back",
			"Requests are read only. Press ? to return.")
	} else {
		label := "Search"
		if m.manual {
			label = "Path"
		}
		tail := m.query
		count := m.resultCount()
		if cut := lipgloss.Width(tail) - max(1, width-len(label)-len(count)-6); cut > 0 {
			tail = ansi.TruncateLeft(tail, cut, "…")
		}
		filters := strings.TrimSpace(m.kind + " " + m.folder)
		if filters != "" {
			filters = "  ·  " + printable(filters)
		}
		lines = append(lines, m.divider(width),
			accent.Render(label+"  ")+tail+"▏  "+text.Render(count)+emphasis.Render(filters), m.matchHint())
		lines = append(lines, m.table(width, icons)...)
		hints, _ := m.footer(-1)
		summary := ""
		if m.page == sessions && !m.overlay && !m.loading() {
			summary = m.sessionSummary()
		}
		if m.page == requests && !m.loading() {
			summary = "Pending approvals   ·   Auto-refresh 30s"
		}
		if m.data.Warning != "" {
			summary = printable(m.data.Warning)
		}
		action := m.action()
		if m.loading() {
			hints = "Type to search   Esc Close"
			if m.showLogo() {
				action = ""
			}
		}
		lines = append(lines, text.Render(summary), action, text.Render(hints))
	}
	if m.tooSmall() {
		lines = []string{"Enlarge pane · Esc to exit"}
	}
	lines = lines[:min(len(lines), max(0, m.height))]
	for i, line := range lines {
		lines[i] = ansi.Truncate(strings.Repeat(" ", leftMargin)+line, max(0, m.width), "…")
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	if icons != nil {
		view.Images = *icons
	}
	if m.showLogo() && m.graphics && !m.help && m.form == nil {
		view.Images = []tea.Image{{
			Image: m.mark.render(m.frame, m.motion),
			X:     leftMargin + (width-logoWidth)/2, Y: firstRow - 1 + m.logoStart(),
			Width: logoWidth, Height: len(logo),
		}}
	}
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}
