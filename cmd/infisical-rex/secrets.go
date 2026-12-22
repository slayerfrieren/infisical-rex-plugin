package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type secretPage struct {
	location
	query  string
	cursor int
}
type secretsModel struct {
	secretPage
	ctx           context.Context
	stack         []secretPage
	screen        snapshot
	items         []entry
	width, height int
	busy          bool
}
type shellClosed struct{}

func secretsBrowser(ctx context.Context, demo bool) error {
	if !demo && os.Getenv("REX_BLOCK") == "" {
		return fmt.Errorf("Open Secrets from Rex or use --demo-secrets.")
	}
	m := &secretsModel{ctx: ctx, width: 80, height: 24}
	m.Product = "secrets"
	m.Demo = demo
	_, err := tea.NewProgram(m).Run()
	return err
}
func (m *secretsModel) Init() tea.Cmd { return m.load() }
func (m *secretsModel) load() tea.Cmd {
	scope := m.location
	m.busy = true
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, 35*time.Second)
		defer cancel()
		screen, err := scope.load(ctx)
		if err != nil {
			return snapshot{Error: err.Error()}
		}
		return screen
	}
}
func (m *secretsModel) filter() {
	m.items = nil
	for _, v := range m.screen.Items {
		if strings.Contains(strings.ToLower(v.Name+" "+v.Kind+" "+v.State), strings.ToLower(m.query)) {
			m.items = append(m.items, v)
		}
	}
	m.cursor = max(0, min(m.cursor, len(m.items)-1))
}
func (m *secretsModel) enter() tea.Cmd {
	if len(m.items) == 0 {
		return nil
	}
	v := m.items[m.cursor]
	prev := m.secretPage
	switch v.Kind {
	case "Project":
		m.Project = v.ID
		m.Label = v.Name
	case "Environment":
		m.Env = v.ID
		m.Path = "/"
	case "Folder":
		m.Path = v.ID
	default:
		return nil
	}
	m.stack = append(m.stack, prev)
	m.query = ""
	m.cursor = 0
	return m.load()
}
func (m *secretsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case snapshot:
		m.busy = false
		m.screen = v
		if v.Identity != "" {
			m.Identity = v.Identity
		}
		m.filter()
	case shellClosed:
		return m, m.load()
	case tea.KeyPressMsg:
		key := v.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.busy {
			if key == "esc" {
				return m, tea.Quit
			}
			return m, nil
		}
		switch key {
		case "ctrl+r":
			return m, m.load()
		case "enter", "right":
			return m, m.enter()
		case "esc", "left":
			switch {
			case m.query != "":
				m.query = ""
			case m.Compare != "":
				m.Compare = ""
				return m, m.load()
			case len(m.stack) > 0:
				n := len(m.stack) - 1
				m.secretPage = m.stack[n]
				m.stack = m.stack[:n]
				return m, m.load()
			default:
				return m, tea.Quit
			}
		case "ctrl+e":
			if m.Env == "" || m.Compare != "" || m.Demo || m.screen.Error != "" {
				return m, nil
			}
			exe, err := os.Executable()
			if err != nil {
				return m, nil
			}
			return m, tea.ExecProcess(exec.Command(exe, "--scoped-shell", m.Identity, m.Project, m.Env, m.Path, m.Label), func(error) tea.Msg { return shellClosed{} })
		case "tab":
			if m.Env != "" && len(m.screen.Envs) > 1 {
				choices := []string{""}
				for _, e := range m.screen.Envs {
					if e != m.Env {
						choices = append(choices, e)
					}
				}
				m.Compare = choices[(slices.Index(choices, m.Compare)+1)%len(choices)]
				m.cursor = 0
				return m, m.load()
			}
		case "up":
			m.cursor--
		case "down":
			m.cursor++
		case "backspace":
			if chars := []rune(m.query); len(chars) > 0 {
				m.query = string(chars[:len(chars)-1])
			}
			m.cursor = 0
		case "ctrl+u":
			m.query = ""
			m.cursor = 0
		default:
			if v.Text != "" {
				m.query += printable(v.Text)
				m.cursor = 0
			}
		}
		m.filter()
	}
	return m, nil
}
func (m *secretsModel) View() tea.View {
	w := max(1, m.width-4)
	title := "∞ Infisical   Secrets"
	if m.Demo {
		title += "   DEMO"
	}
	lines := []string{highlight.Render(title) + "   " + emphasis.Render(m.screen.Caption), heading.Render(m.screen.Title), rule.Render(strings.Repeat("─", w))}
	switch {
	case m.busy:
		lines = append(lines, "Loading…   Esc Close")
	case m.screen.Error != "":
		lines = append(lines, danger.Render(m.screen.Error), "Ctrl+R Retry   Esc Back")
	default:
		lines = append(lines, accent.Render("Search  ")+m.query+"▏  "+fmt.Sprint(len(m.items)), "")
		name := max(12, w/2)
		start := max(0, m.cursor-max(1, m.height-12)+1)
		for i := start; i < min(len(m.items), start+max(1, m.height-12)); i++ {
			v := m.items[i]
			s := "  " + cell(v.Name, name) + cell(v.Kind, 14) + v.State
			if i == m.cursor {
				s = highlight.Render("› " + s[2:])
			}
			lines = append(lines, s)
		}
		if len(m.items) == 0 {
			lines = append(lines, "No matches")
		} else {
			item := m.items[m.cursor]
			lines = append(lines, "", emphasis.Render(item.Name))
			if item.Detail != "" {
				wrapped := strings.Split(ansi.Wrap(item.Detail, w, ""), "\n")
				lines = append(lines, wrapped[:min(2, len(wrapped))]...)
			}
		}
		hints := "↑↓ Select   Enter Open   Esc Back   ^R Refresh"
		if m.Env != "" {
			hints = "Tab Compare   Esc Back   ^R Refresh"
			if !m.Demo && m.Compare == "" {
				hints += "   ^E Shell"
			}
		}
		lines = append(lines, "", accent.Render(hints))
	}
	if m.height < 13 || w < 36 {
		lines = []string{"Enlarge pane · Esc Back"}
	}
	for i, line := range lines {
		lines[i] = "  " + ansi.Truncate(line, w, "…")
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}
