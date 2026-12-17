package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func sample() response {
	return response{Profile: "test", Rows: []row{
		{ID: "a", Path: "demo/bastion", Type: "ssh", Status: "Direct", Star: true},
		{ID: "b", Path: "test/db", Type: "postgres", Status: "Approval", Database: true, Modes: []string{"Connect", "Proxy + Shell", "Proxy + psql", "Proxy"}},
		{ID: "c", Path: "test/pending", Type: "ssh", Status: "Pending", Pending: true, Blocked: "Unavailable"},
	}}
}

func loaded(p page) *model {
	m := newModel(p, func(request) response { return response{} }, true)
	m.motion = false
	m.done(result{request{Op: "catalog"}, sample()})
	return m
}

func ctrl(k rune) tea.KeyPressMsg  { return tea.KeyPressMsg{Code: k, Mod: tea.ModCtrl} }
func press(k rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: k} }

func TestFilterAndNavigate(t *testing.T) {
	m := loaded(accounts)
	m.key(ctrl('g'))
	if m.folder != "demo" || len(m.visible) != 1 {
		t.Fatal("folder")
	}
	m.key(ctrl('g'))
	m.key(ctrl('t'))
	if m.selected().ID != "c" || len(m.visible) != 1 {
		t.Fatal("combined filters")
	}
	m.key(press(tea.KeyEscape))
	m.key(press(tea.KeyLeft))
	if m.page != favorites || len(m.visible) != 1 || m.selected().ID != "a" {
		t.Fatal("favorites")
	}
	m.key(press(tea.KeyLeft))
	if m.page != requests || m.selected().ID != "c" {
		t.Fatal("pending requests")
	}
	m.data.Rows[2].Blocked = ""
	if m.activate(false) != nil || m.activate(true) != nil || m.key(ctrl('f')) != nil {
		t.Fatal("requests must be read only")
	}
}

func TestQuickClientAndFresh(t *testing.T) {
	m := loaded(quick)
	m.input("approval post")
	if !strings.Contains(m.action(), "Proxy + Shell") {
		t.Fatal(m.action())
	}
	m.key(press(tea.KeyTab))
	cmd := m.key(ctrl('n'))
	if cmd == nil {
		t.Fatal("missing launch")
	}
	r := cmd().(result)
	if r.req != (request{Op: "open", Profile: "test", ID: "b", Path: "test/db", Type: "postgres", Mode: "Proxy + psql", Fresh: true}) {
		t.Fatal(r.req)
	}
	if m.key(press(tea.KeyEnter)) != nil {
		t.Fatal("duplicate launch")
	}
	if m.done(r) == nil {
		t.Fatal("overlay should close")
	}
}

func TestBlockedAndManual(t *testing.T) {
	m := loaded(accounts)
	m.input("pending")
	if m.activate(false) != nil || m.activate(true) != nil {
		t.Fatal("blocked launch")
	}
	m.key(ctrl('p'))
	m.input("-flag/abc")
	if m.activate(false) != nil {
		t.Fatal("flag was accepted")
	}
	m.key(ctrl('u'))
	m.input("demo/read only")
	req := m.activate(false)().(result).req
	if req.ID != "" || req.Path != "demo/read only" || req.Mode != "Connect" {
		t.Fatal(req)
	}
}

func TestSearchWhileLoading(t *testing.T) {
	m := loaded(accounts)
	m.load()
	m.Update(tea.PasteMsg{Content: "post"})
	m.key(tea.KeyPressMsg{Code: 'g', Text: "g"})
	if m.key(press(tea.KeyEnter)) != nil {
		t.Fatal("launch while loading")
	}
	m.done(result{request{Op: "catalog"}, sample()})
	if m.query != "postg" || m.selected().ID != "b" {
		t.Fatal(m.query)
	}
	m.load()
	m.done(result{request{Op: "catalog"}, response{Error: "Access denied"}})
	if len(m.visible) != 0 || m.activate(false) != nil {
		t.Fatal("stale data after error")
	}
}

func TestSessionFocus(t *testing.T) {
	m := loaded(accounts)
	m.key(press(tea.KeyRight))
	if m.busy != "panes" || len(m.data.Rows) != 0 {
		t.Fatal("stale accounts")
	}
	m.done(result{request{Op: "panes"}, response{Session: "sid", Rows: []row{{ID: "bid", Path: "demo/db"}}}})
	if m.activate(true) != nil {
		t.Fatal("sessions cannot launch")
	}
	r := m.activate(false)().(result)
	if r.req.Op != "focus" || r.req.ID != "bid" || r.req.Session != "sid" {
		t.Fatal(r.req)
	}
	if m.done(r) != nil {
		t.Fatal("full browser should stay open")
	}
}

func TestRenderingBoundsAndControls(t *testing.T) {
	m := loaded(accounts)
	m.data.Rows[0].Path = "demo/界面\033]52;stuff\a" + strings.Repeat("x", 120)
	m.data.Rows[0].Description = "x\n\033[1;5H"
	for _, w := range []int{0, 10, 34, 58, 79, 80, 105, 160} {
		for _, h := range []int{0, 5, 13, 17, 18, 24, 44} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})
			for _, busy := range []string{"", "catalog"} {
				m.busy = busy
				m.motion = true
				content := m.View().Content
				if strings.Contains(content, "\033]52") || strings.Contains(content, "\033[1;5H") {
					t.Fatal("injected escape")
				}
				if content != "" && strings.Count(content, "\n") >= h {
					t.Fatalf("height at %dx%d", w, h)
				}
				for _, line := range strings.Split(content, "\n") {
					if ansi.StringWidth(line) > w {
						t.Fatalf("line too wide at %dx%d: %q", w, h, line)
					}
				}
			}
		}
	}
}

func TestTinyPaneCannotLaunch(t *testing.T) {
	m := loaded(accounts)
	m.Update(tea.WindowSizeMsg{Width: 32, Height: 10})
	if m.key(press(tea.KeyEnter)) != nil || m.key(ctrl('n')) != nil || m.key(ctrl('f')) != nil {
		t.Fatal("action on hidden selection")
	}
	if m.key(press(tea.KeyEscape)) == nil {
		t.Fatal("cannot exit small pane")
	}
}
