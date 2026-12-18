package main

import (
	"os/exec"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type picker struct {
	title, action, folder, profile, org string
	target                              row
	folders, kinds, types               []string
	cursor                              int
}
type loginFinished struct{ err error }

func (m *model) chooseScope() {
	m.choice = &picker{title: "Switch profile / organization", action: "scope", profile: m.profile, org: m.org}
}
func (m *model) chooseFilters() {
	p := &picker{title: "Folders & resource types", action: "filters", folder: m.folder, types: slices.Clone(m.types)}
	if m.kind != "" {
		p.types = []string{m.kind}
	}
	folders, kinds := map[string]bool{}, map[string]bool{}
	for _, r := range m.data.Rows {
		if folder := folderOf(r); folder != "" && m.page != sessions {
			folders[folder] = true
		}
		if r.Type != "" {
			kinds[r.Type] = true
		}
	}
	for k := range folders {
		p.folders = append(p.folders, k)
	}
	for k := range kinds {
		p.kinds = append(p.kinds, k)
	}
	slices.Sort(p.folders)
	slices.Sort(p.kinds)
	m.choice = p
}

func (m *model) pickKey(key, value string) tea.Cmd {
	p := m.choice
	if key == "esc" {
		m.choice = nil
		return nil
	}
	switch p.action {
	case "login", "stop":
		if key != "enter" {
			return nil
		}
		m.choice = nil
		if p.action == "login" {
			args := []string{"login"}
			if profile := m.loginProfile(); profile != "" {
				args = append(args, "--profile="+profile)
			}
			return tea.ExecProcess(exec.Command("infisical", args...), func(err error) tea.Msg { return loginFinished{err} })
		}
		return m.start(request{Op: "stop", ID: p.target.ID, PID: p.target.PID, Session: m.data.Session})
	case "scope":
		field := &p.profile
		if p.cursor == 1 {
			field = &p.org
		}
		switch key {
		case "tab", "shift+tab", "up", "down":
			p.cursor = 1 - p.cursor
		case "ctrl+u":
			*field = ""
		case "backspace", "ctrl+h":
			_, n := utf8.DecodeLastRuneInString(*field)
			*field = (*field)[:len(*field)-n]
		case "enter":
			m.profile, m.org = strings.TrimSpace(p.profile), strings.TrimSpace(p.org)
			m.choice = nil
			m.contexts = [quick]*browserState{}
			m.scope = ""
			m.clear()
			m.page = accounts
			return m.load()
		default:
			if len(*field)+len(value) <= 128 {
				*field += printable(value)
			}
		}
	case "filters":
		last := len(p.folders) + len(p.kinds)
		switch key {
		case "up":
			p.cursor = max(0, p.cursor-1)
		case "down":
			p.cursor = min(last, p.cursor+1)
		case "pgup":
			p.cursor = max(0, p.cursor-m.height+6)
		case "pgdown":
			p.cursor = min(last, p.cursor+m.height-6)
		case "space", " ":
			if p.cursor == 0 {
				p.types = nil
				p.folder = ""
			} else if p.cursor <= len(p.folders) {
				f := p.folders[p.cursor-1]
				if p.folder == f {
					p.folder = ""
				} else {
					p.folder = f
				}
			} else {
				k := p.kinds[p.cursor-1-len(p.folders)]
				if i := slices.Index(p.types, k); i >= 0 {
					p.types = slices.Delete(p.types, i, i+1)
				} else {
					p.types = append(p.types, k)
				}
			}
		case "enter":
			m.choice = nil
			m.kind, m.folder, m.types = "", p.folder, p.types
			id := m.selected().ID
			m.cursor = 0
			m.filter()
			m.selectID(id)
		}
	}
	return nil
}
func (m *model) loginProfile() string {
	if m.profile != "" {
		return m.profile
	}
	return m.data.Profile
}
func (m *model) pickerView(width int) []string {
	p := m.choice
	lines := []string{highlight.Render(p.title), ""}
	switch p.action {
	case "login":
		lines = append(lines, "Opens interactive Infisical login", "Profile  "+m.loginProfile(), "Enter Continue   Esc Cancel")
	case "stop":
		lines = append(lines, printable(p.target.Path), printable(p.target.Endpoint), "", "Interrupt this proxy and its connections?", "Enter Stop proxy   Esc Cancel")
	case "scope":
		for i, line := range []string{"Profile  " + p.profile, "Org ID   " + p.org} {
			if i == p.cursor {
				line = highlight.Render(line + "▏")
			}
			lines = append(lines, line)
		}
		lines = append(lines, "", "Blank uses CLI defaults. No global change.", "Use a profile for sub-organizations.", "Tab Field   Ctrl+U Clear", "Enter Switch   Esc Cancel")
	case "filters":
		lines = append(lines, "Space Toggle   Enter Apply   Esc Back", "")
		count := m.height - len(lines) - 1
		start := max(0, p.cursor-count+1)
		for i := start; i <= min(start+count-1, len(p.folders)+len(p.kinds)); i++ {
			name, checked := "Clear filters", false
			if i > 0 && i <= len(p.folders) {
				v := p.folders[i-1]
				name, checked = "Folder  "+v, p.folder == v
			}
			if i > len(p.folders) {
				k := p.kinds[i-len(p.folders)-1]
				name, checked = "Type    "+resourceLabel(k), slices.Contains(p.types, k)
			}
			mark := "[ ] "
			if checked {
				mark = "[x] "
			}
			if i == 0 {
				mark = "    "
			}
			line := mark + printable(name)
			if i == p.cursor {
				line = highlight.Render("› " + line)
			} else {
				line = "  " + line
			}
			lines = append(lines, ansi.Truncate(line, width, "…"))
		}
	}
	return lines
}
