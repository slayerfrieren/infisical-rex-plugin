package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Use the rendered terminal cells so a change in spacing exercises the hit tests.
func clickLabel(t *testing.T, m *model, y int, label string) tea.Cmd {
	t.Helper()
	view := m.View()
	if view.MouseMode != tea.MouseModeCellMotion {
		t.Fatal("mouse capture disabled")
	}
	line := ansi.Strip(strings.Split(view.Content, "\n")[y])
	before, _, ok := strings.Cut(line, label)
	if !ok {
		t.Fatalf("%q missing on line %q", label, line)
	}
	_, cmd := m.Update(tea.MouseClickMsg{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft})
	return cmd
}

func TestPopupMouseLaunch(t *testing.T) {
	m := loaded(accounts)
	m.popup = true
	if clickLabel(t, m, 7, "test/db") != nil || m.selected().ID != "b" {
		t.Fatal("click should only select")
	}
	clickLabel(t, m, m.height-1, "Tab Mode")
	if !strings.Contains(m.action(), "Proxy + Shell") {
		t.Fatal(m.action())
	}
	if cmd := clickLabel(t, m, m.height-2, "Open"); cmd != nil || m.form == nil {
		t.Fatal("missing review")
	}
	clickLabel(t, m, 5, "15m")
	cmd := clickLabel(t, m, 11, "Request access")
	if cmd == nil {
		t.Fatal("missing launch")
	}
	r := cmd().(result)
	if r.req.Op != "request" || r.req.Seconds != 900 || r.req.ID != "b" || r.req.Mode != "Proxy + Shell" || r.req.Duration != "15m" {
		t.Fatal(r.req)
	}
	if m.click(tea.MouseClickMsg{X: 3, Y: m.height - 2, Button: tea.MouseLeft}) != nil {
		t.Fatal("duplicate launch")
	}
	if m.done(result{r.req, response{Error: "failed"}}) != nil {
		t.Fatal("failed launch closed popup")
	}
	if m.done(r) != nil || !m.selected().Pending {
		t.Fatal("request should stay open and show pending")
	}
}

func TestMouseNavigationAndGuardrails(t *testing.T) {
	m := loaded(accounts)
	m.popup = true
	clickLabel(t, m, 1, "Favorites")
	if m.page != favorites || len(m.visible) != 1 {
		t.Fatal("favorites")
	}
	clickLabel(t, m, 1, "Requests")
	if m.page != requests || m.button() != "" {
		t.Fatal("request should be read only")
	}
	clickLabel(t, m, 1, "Accounts")
	clickLabel(t, m, 8, "test/pending")
	if m.button() != "" {
		t.Fatal("blocked row has a launch target")
	}
	clickLabel(t, m, 6, "test/pending")
	if m.selected().ID != "c" {
		t.Fatal("details changed selection")
	}
	if clickLabel(t, m, 0, "[x]") == nil {
		t.Fatal("close control")
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 15})
	clickLabel(t, m, 1, "Fav")
	if m.page != favorites {
		t.Fatal("compact tabs")
	}
}

func TestMouseScrollAndResize(t *testing.T) {
	m := loaded(accounts)
	m.Update(tea.WindowSizeMsg{Width: 50, Height: 13})
	for range 2 {
		m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	if m.offset != 1 || m.selected().ID != "c" {
		t.Fatal("scroll into view")
	}
	clickLabel(t, m, 6, "test/db")
	if m.selected().ID != "b" || m.offset != 1 {
		t.Fatal("click moved the viewport")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if m.offset != 0 {
		t.Fatal("resize")
	}
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.selected().ID != "a" {
		t.Fatal("scroll up")
	}
	m.help = true
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.selected().ID != "a" {
		t.Fatal("scrolled under help")
	}
}
