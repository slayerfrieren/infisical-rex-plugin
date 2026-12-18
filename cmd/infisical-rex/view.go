package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	mint     = lipgloss.NewStyle().Foreground(lipgloss.Color("#63E6CB")).Bold(true)
	violet   = lipgloss.NewStyle().Foreground(lipgloss.Color("#BAA7FF")).Bold(true)
	muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("#93A7C1"))
	amber    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFCA80"))
	selected = lipgloss.NewStyle().Background(lipgloss.Color("#153D48")).Foreground(lipgloss.Color("#97FBE9")).Bold(true)
)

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

func (m *model) details() []string {
	r := m.selected()
	if r.ID == "" {
		return nil
	}
	if m.page == sessions {
		if r.Remote {
			return []string{r.Path, "Time left   " + remaining(r.Expiry, m.now), r.Type, "Started  " + localStamp(r.Started), "Expires  " + localStamp(r.Expiry), "", "Session " + r.ID, "Reconnect requests fresh access."}
		}
		if !m.wide() {
			return []string{r.Type + " · " + r.Path, r.Endpoint}
		}
		return []string{r.Path, r.Type + " · " + r.Status, r.Endpoint, "Local process status only"}
	}
	checks := r.Checks
	if checks == "" {
		checks = "None listed"
	}
	info := r.Description
	if r.Blocked != "" {
		info = r.Blocked
	}
	if !m.wide() {
		if r.Blocked == "" {
			info = "Checks   " + checks
		}
		return []string{r.Type + " · " + r.Path, info}
	}
	detail := []string{r.Path, icon(r.Type) + " " + r.Type + "  " + r.Template, "", "Access   " + r.Status, "Checks   " + checks}
	if r.Maximum > 0 {
		detail = append(detail, fmt.Sprintf("Limit    %d min", r.Maximum/60))
	}
	if r.Expiry != "" {
		detail = append(detail, "Grant    "+remaining(r.Expiry, m.now))
	}
	return append(detail, "", info)
}

func (m *model) table(width int) []string {
	if m.loading() {
		lines := make([]string, max(0, m.height-8))
		if m.motion && m.height >= 18 && !m.overlay {
			art := crystal(m.frame)
			start := (len(lines) - len(art)) / 2
			pad := strings.Repeat(" ", max(0, (width-25)/2))
			for i, part := range art {
				lines[start+i] = pad + part
			}
		}
		return lines
	}
	left := m.listWidth()
	typ := 0
	if left >= 45 {
		typ = 13
	}
	nameWidth := max(1, left-typ-13)
	render := func(name, kind, access string) string {
		return cell(name, nameWidth) + cell(kind, typ) + cell(access, 13)
	}
	title, state := "ACCOUNT", "ACCESS"
	if m.page == sessions {
		title, state = "PANE / ACCOUNT", "STATE / LEFT"
	}
	lines := []string{muted.Render(render(title, "TYPE", state))}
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
			kind, status := r.Type, r.Status
			if r.Remote {
				kind = "PAM " + kind
				status = remaining(r.Expiry, m.now)
			}
			if typ > 0 && m.page != sessions {
				kind = icon(kind) + " " + kind
			}
			line = render(prefix+name, kind, status)
			if i == m.cursor {
				line = selected.Render(line)
			} else if r.Blocked != "" {
				line = muted.Render(line)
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
			line = muted.Render(cell(empty, left))
		}
		lines = append(lines, line)
	}
	details := m.details()
	if !m.wide() {
		for i := 0; i < 2; i++ {
			s := ""
			if i < len(details) {
				s = details[i]
			}
			lines = append(lines, muted.Render(printable(s)))
		}
		return lines
	}
	side := []string{violet.Render("DETAILS")}
	for _, s := range details {
		side = append(side, strings.Split(ansi.Wrap(printable(s), width-left-3, ""), "\n")...)
	}
	for i := range lines {
		lines[i] += muted.Render(" │ ")
		if i < len(side) {
			lines[i] += side[i]
		}
	}
	return lines
}

func (m *model) action() string {
	if m.busy != "" {
		label := map[string]string{"catalog": "Loading accounts", "panes": "Checking Rex panes", "star": "Saving favorite", "open": "Opening tab", "focus": "Focusing pane", "lookup": "Checking open tabs", "reconnect": "Checking account access"}[m.busy]
		if m.motion && (!m.loading() || m.height < 18 || m.overlay) {
			label = m.spinner.View() + "  " + label
		}
		return mint.Render(label)
	}
	if m.notice != "" {
		return amber.Render(printable(m.notice))
	}
	if m.page == requests {
		return amber.Render("Read only   Ctrl+R to refresh")
	}
	if m.page == sessions {
		if len(m.visible) == 0 {
			return muted.Render("Ctrl+R Refresh")
		}
		if m.selected().Remote {
			return mint.Render(m.button() + "  Enter   Review new access")
		}
		return mint.Render(m.button() + "  Enter   Focus pane")
	}
	if m.selected().Blocked != "" {
		return amber.Render("Unavailable for launch")
	}
	if !m.manual && len(m.visible) == 0 {
		return muted.Render("Ctrl+R Refresh   Ctrl+P Path")
	}
	choices, i := m.modes()
	return mint.Render(m.button() + "  Enter   " + choices[i])
}

func (m *model) View() tea.View {
	width := max(1, m.width-2*leftMargin)
	header := mint.Render("// INFISICAL") + "  " + muted.Render("PAM")
	if m.demo {
		header += amber.Render("  DEMO")
	}
	caption := ansi.Truncate(printable(m.data.Caption), max(0, width-lipgloss.Width(header)-6), "…")
	pad := max(1, width-lipgloss.Width(header)-lipgloss.Width(caption)-5)
	nav, _ := m.navigation(-1)
	lines := []string{header + strings.Repeat(" ", pad) + violet.Render(caption) + muted.Render("  [x]"), nav}
	if m.form != nil {
		lines = m.formView(width)
	} else if m.help {
		lines = append(lines, "", mint.Render("Keyboard shortcuts"),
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
		if cut := lipgloss.Width(tail) - max(1, width-23); cut > 0 {
			tail = ansi.TruncateLeft(tail, cut, "…")
		}
		filters := strings.TrimSpace(m.kind + " " + m.folder)
		if filters != "" {
			filters = "  ·  " + printable(filters)
		}
		lines = append(lines, m.divider(width),
			mint.Render(label+"  ")+tail+"▏  "+muted.Render(fmt.Sprintf("%d / %d", len(m.visible), len(m.data.Rows)))+violet.Render(filters), "")
		lines = append(lines, m.table(width)...)
		hints, _ := m.footer(-1)
		summary := ""
		if m.page == sessions && !m.overlay && !m.loading() {
			summary = m.sessionSummary()
		}
		if m.page == requests && !m.loading() {
			summary = "Pending approvals   ·   Auto-refresh 30s"
		}
		if m.data.Warning != "" {
			summary = m.data.Warning
		}
		lines = append(lines, muted.Render(summary), m.action(), muted.Render(hints))
	}
	if m.tooSmall() {
		lines = []string{"Enlarge pane · Esc to exit"}
	}
	lines = lines[:min(len(lines), max(0, m.height))]
	for i, line := range lines {
		lines[i] = ansi.Truncate(strings.Repeat(" ", leftMargin)+line, max(0, m.width), "…")
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}
