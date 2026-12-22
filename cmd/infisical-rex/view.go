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
	case "Direct", "Granted", "Active", "Running", "Listening", "Approved":
		return accent
	case "Approval", "Prompt":
		return warning.Bold(true)
	case "Pending":
		return emphasis
	case "Unavailable", "Expired", "Denied", "Revoked":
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
	status := r.Status
	if m.page == requests {
		status = decision(r, m.now)
	}
	state := statusStyle(status).Render(printable(status))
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
	if r.Pane != "" {
		detail = append(detail, field("Rex", "Open · Ctrl+J focus"))
	}
	if r.Active > 0 {
		detail = append(detail, field("Sessions", fmt.Sprint(r.Active)+" active"))
	}
	if m.page == requests && r.RequestedAt != "" {
		detail = append(detail, field("Requested", localStamp(r.RequestedAt)))
	}
	if r.Maximum > 0 {
		detail = append(detail, field("Limit", fmt.Sprintf("%d min", r.Maximum/60)))
	}
	if r.Expiry != "" {
		detail = append(detail, field("Grant", remaining(r.Expiry, m.now)))
	}
	return append(detail, "", info)
}

// Widths include gutters. Keep them independent of the visible rows so
// scrolling, searching and changing folders never move the columns.
type tableColumns struct{ name, folder, kind, access int }

func columnsFor(width int, p page) tableColumns {
	c := tableColumns{access: len("Unavailable")}
	if p == sessions {
		c.access = len("STATE / LEFT")
	}
	if width >= 45 {
		// Two cells for the mark, one space, CockroachDB and a gutter.
		c.kind = min(20, 16+(width-45)/5)
	}
	if width >= 76 {
		c.access += 2
		if p != sessions {
			c.folder = width / 4
		}
	}
	c.name = width - c.folder - c.kind - c.access
	return c
}

func column(value string, width int) string {
	if width == 0 {
		return ""
	}
	return cell(value, width-2) + "  "
}

func (c tableColumns) header(p page) string {
	title, state := "ACCOUNT", "ACCESS"
	if p == sessions {
		title, state = "PANE / ACCOUNT", "STATE / LEFT"
	}
	return heading.Render(column("  "+title, c.name) + column("FOLDER", c.folder) +
		column("TYPE", c.kind) + cell(state, c.access))
}

func (c tableColumns) account(r row, p page) (string, string) {
	star := ""
	if r.Star {
		star = "★ "
	}
	if folder := folderOf(r); folder != "" && p != sessions {
		base := r.Path[len(folder)+1:]
		if c.folder > 0 {
			return star + base, folder
		}
		// Keep the distinguishing part of a long path in compact panes.
		// Reserve the selection marker, gutter, star and slash first.
		room := c.name - 2 - 2 - ansi.StringWidth(star) - 1
		prefix := ansi.Truncate(printable(folder), max(1, room-ansi.StringWidth(printable(base))), "…")
		return star + prefix + "/" + base, ""
	}
	return star + r.Path, ""
}

func (m *model) table(width int, icons *iconList) []string {
	if m.loading() {
		return m.loadingPanel(width)
	}
	left := m.listWidth()
	cols := columnsFor(left, m.page)
	lines := []string{cols.header(m.page)}
	count := m.capacity()
	start := m.offset
	for i := start; i < start+count; i++ {
		line := strings.Repeat(" ", left)
		if i < len(m.visible) {
			r := m.data.Rows[m.visible[i]]
			name, folder := cols.account(r, m.page)
			kind, status := "", r.Status
			if m.page == requests {
				status = decision(r, m.now)
			}
			if status == "Granted" && decision(r, m.now) == "Expired" {
				status = "Expired"
			}
			if status == "Granted" && r.Expiry != "" {
				status = "✓ " + remaining(r.Expiry, m.now)
			}
			if r.Pane != "" || r.Active > 0 {
				name = "● " + name
			}
			if cols.kind > 0 {
				kind = icons.label(r.Type, leftMargin+cols.name+cols.folder, firstRow+i-start)
			}
			if r.Remote {
				if icons == nil || resourceLogos()[resources[r.Type].asset] == nil {
					kind = "PAM " + r.Type
				}
				status = remaining(r.Expiry, m.now)
			}
			tone := statusStyle(r.Status)
			if m.page == requests {
				tone = statusStyle(decision(r, m.now))
			}
			if r.Remote && (status == "Expired" || status == "Unknown") {
				tone = statusStyle(status)
			}
			prefix, primary, secondary := "  ", text, rule
			if i == m.cursor {
				prefix, primary, secondary = selected.Render("›")+" ", highlight, text
			}
			line = prefix + primary.Render(column(name, cols.name-2))
			if cols.folder > 0 {
				line += secondary.Render(column(folder, cols.folder))
			}
			line += primary.Render(column(kind, cols.kind)) + tone.Bold(i == m.cursor).Render(cell(status, cols.access))
		} else if i == 0 && m.busy == "" {
			empty := "No matches"
			if m.recent {
				empty = "No recent matches · Ctrl+Y to return"
			} else if m.manual {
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
		label := map[string]string{"stop": "Stopping proxy", "request": "Submitting request", "catalog": "Loading accounts", "panes": "Checking Rex panes", "star": "Saving favorite", "open": "Opening tab", "focus": "Focusing pane", "lookup": "Checking open tabs", "reconnect": "Checking account access"}[m.busy]
		if m.motion && !m.showLogo() {
			label = m.spinner.View() + "  " + label
		}
		return heading.Render(label + "…")
	}

	if (m.page == requests && !m.requestReady(m.selected())) || (m.selected().Pending && m.selected().Blocked == "") {
		return warning.Render("Read only   Ctrl+R to refresh")
	}
	if m.page == sessions {
		if len(m.visible) == 0 {
			return text.Render("Ctrl+R Refresh")
		}
		if m.selected().Remote {
			return accent.Render(m.button() + "  Enter   Review new access")
		}
		hint := ""
		if m.selected().Endpoint != "" {
			hint += "  ^E Copy"
		}
		if m.selected().Managed && m.selected().PID > 0 {
			hint += "  ^W Stop"
		}
		return accent.Render(m.button() + "  Enter   Focus pane" + hint)
	}
	if m.selected().Blocked != "" {
		return danger.Bold(true).Render("Unavailable for launch")
	}
	if !m.manual && len(m.visible) == 0 {
		return text.Render("Ctrl+R Refresh   Ctrl+P Path")
	}
	choices, i := m.modes()
	hint := ""
	if m.selected().Pane != "" {
		hint = "   ^J Focus"
	}
	return accent.Render(m.button() + "  Enter   " + choices[i] + hint)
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
	if m.choice != nil {
		lines = m.pickerView(width)
	} else if m.form != nil {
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
			"Ctrl+B   Folder & multi-type filters",
			"Ctrl+Y   Recent launches   Ctrl+J Focus",
			"Ctrl+O   Profile / org     Ctrl+L Login",
			"Ctrl+E   Copy listener     Ctrl+W Stop proxy",
			"Requests · Enter reviews a current grant",
			"● Open pane or active session  ✓ Grant left")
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
		if len(m.types) > 0 {
			filters = strings.Join(m.types, ", ") + " " + filters
		}
		if m.recent {
			filters = "Recent  " + filters
		}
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
			summary = "Latest request per account · auto-refresh 30s"
		}
		if m.data.Warning != "" {
			summary = warning.Render(printable(m.data.Warning))
		}
		if m.notice != "" {
			summary = warning.Render(printable(m.notice))
		}
		action := m.action()
		if m.loading() {
			hints = "Type to search   Esc Close"
			if m.showLogo() {
				action = ""
			}
		}
		lines = append(lines, summary, action, text.Render(hints))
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
