package main

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPageNavigationState(t *testing.T) {
	m := loaded(accounts)
	m.input("test")
	m.key(press(tea.KeyDown))
	m.changePage(sessions)
	panes := response{Rows: []row{{ID: "one", Path: "test/pane"}}}
	m.done(result{request{Op: "panes"}, panes})
	m.input("pane")
	m.changePage(requests)
	data := sample()
	data.Rows[1], data.Rows[2] = data.Rows[2], data.Rows[1]
	m.done(result{request{Op: "catalog"}, data})
	if m.resultCount() != "1 pending" || m.query != "" {
		t.Fatal(m.resultCount(), m.query)
	}
	m.input("missing")
	if m.resultCount() != "0 / 1 pending" {
		t.Fatal(m.resultCount())
	}
	m.changePage(favorites)
	m.input("demo")
	m.key(ctrl('t'))
	m.key(ctrl('g'))
	m.key(press(tea.KeyTab))
	m.changePage(accounts)
	if m.query != "test" || m.selected().ID != "c" {
		t.Fatal("lost selection after reordering")
	}
	m.changePage(favorites)
	if m.query != "demo" || m.kind != "ssh" || m.folder != "demo" || m.mode != "Proxy + Shell" || m.resultCount() != "1 / 1 starred" {
		t.Fatal(m.currentState(), m.resultCount())
	}
	m.changePage(requests)
	if m.query != "missing" || m.selected().ID != "" {
		t.Fatal("lost empty search")
	}
	m.key(ctrl('u'))
	data.Rows[1].Pending = false
	m.applyRefresh(refreshed{data, m.generation})
	if m.resultCount() != "0 pending" || !strings.Contains(m.View().Content, "No pending requests") {
		t.Fatal(m.View().Content)
	}
	m.changePage(sessions)
	m.done(result{request{Op: "panes"}, panes})
	if m.query != "pane" || m.selected().ID != "one" {
		t.Fatal(m.currentState())
	}
	m.changePage(accounts)
	m.input("new")
	m.done(result{request{Op: "catalog"}, data})
	if m.query != "new" {
		t.Fatal("replaced typing during discovery")
	}
	m.changePage(sessions)
	m.done(result{request{Op: "panes"}, response{Profile: "other"}})
	m.changePage(favorites)
	m.done(result{request{Op: "catalog"}, response{Profile: "other"}})
	if m.query != "" || m.kind != "" || m.mode != "" {
		t.Fatal("restored navigation across profiles")
	}
}

func TestSearchExplainsMetadata(t *testing.T) {
	m := loaded(accounts)
	m.data.Rows[1].Template = "Linux cluster"
	m.data.Rows[1].Description = strings.Repeat("long ", 40) + "界Jump\033]52;hidden\a"
	for query, expected := range map[string]string{
		"test/db": "", "DB Post": "type · postgres", "test LINUX": "template · Linux cluster",
		"db approval": "access · Approval", "界jump": "界Jump", "postgresql": "PostgreSQL",
	} {
		m.clear()
		m.input(query)
		hint := ansi.Strip(m.matchHint())
		if m.selected().ID != "b" || !strings.Contains(hint, expected) || (expected == "" && hint != "") || strings.Contains(m.View().Content, "\033]52") {
			t.Errorf("%q: %q", query, hint)
		}
		if !strings.Contains(ansi.Strip(strings.Split(m.View().Content, "\n")[4]), expected) {
			t.Errorf("match hidden for %q", query)
		}
	}
}

func TestResourceSpacing(t *testing.T) {
	m := loaded(accounts)
	for _, width := range []int{49, 80, 110, 166} {
		m.width = width
		for _, kind := range []string{"clickhouse", "kubernetes", "windows-ad", "postgres"} {
			m.data.Rows[0].Type = kind
			m.data.Rows[0].Status = "Unavailable"
			line := ansi.Strip(m.table(width - 2*leftMargin)[1])
			if !strings.Contains(line, resourceLabel(kind)+"  ") || !strings.Contains(line, "  Unavailable") {
				t.Fatalf("%d: %s", width, line)
			}
		}
	}
}

func TestLogoAndTransition(t *testing.T) {
	m := loaded(accounts)
	m.motion = true
	m.busy = "catalog"
	m.width, m.height = 34, 18
	first := m.View().Content
	for frame := range 90 {
		m.frame = frame
		v := m.View().Content
		if ansi.Strip(v) != ansi.Strip(first) || strings.Count(v, "Loading accounts") != 1 {
			t.Fatal("logo shifted", frame)
		}
	}
	m.busy = ""
	m.transition(nil)
	m.transition(nil)
	if m.advanceSweep(sweepTick{m.sweepID - 1, m.sweepStart.Add(50 * time.Millisecond)}) != nil {
		t.Fatal("stale transition restarted")
	}
	m.advanceSweep(sweepTick{m.sweepID, m.sweepStart.Add(170 * time.Millisecond)})
	if m.sweep != .5 || ansi.StringWidth(m.divider(73)) != 73 {
		t.Fatal("invalid midpoint")
	}
	if m.advanceSweep(sweepTick{m.sweepID, m.sweepStart.Add(time.Second)}) != nil || m.sweep != 0 {
		t.Fatal("transition didn't stop")
	}
}

func TestValidationFocus(t *testing.T) {
	m := loaded(accounts)
	m.review(row{NeedsReason: true, Maximum: 1800}, request{})
	m.form.duration = "2h"
	m.form.field = 2
	m.formKey("enter", "")
	if m.form.field != 0 || !strings.Contains(m.formView(80)[6], "Maximum duration") {
		t.Fatal("missing inline duration error")
	}
	m.formKey("15m", "")
	m.formKey("confirm", "")
	if m.form.field != 1 || !strings.Contains(m.formView(80)[9], "reason is required") {
		t.Fatal("missing inline reason error")
	}
	m.formKey("", "ticket")
	m.formKey("enter", "")
	if !strings.Contains(m.formView(80)[10], "15m  ·  ticket") || m.busy != "" {
		t.Fatal("missing review")
	}
}
