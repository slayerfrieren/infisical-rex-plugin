package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestReviewFieldsAndCancel(t *testing.T) {
	m := loaded(accounts)
	m.cursor = 1
	m.data.Rows[1].NeedsReason = true
	m.data.Rows[1].Maximum = 1800
	if cmd := m.activate(true); cmd != nil || m.form.duration != "30m" {
		t.Fatal("limit")
	}
	if m.formKey("confirm", "") != nil || m.form.problem == "" {
		t.Fatal("missing reason")
	}
	m.Update(tea.PasteMsg{Content: "ticket\n123"})
	if m.form.reason != "ticket 123" {
		t.Fatal("unsafe paste")
	}
	for _, v := range []string{"1h", "0m", "-1h", "x", "60", "2h5m", "0s"} {
		m.form.duration = v
		if m.form.validate() == "" {
			t.Fatalf("accepted %q", v)
		}
	}
	m.formKey("custom", "")
	m.formKey("", "15m")
	if m.form.validate() != "" {
		t.Fatal(m.form.problem)
	}
	state, _ := json.Marshal(m.snapshot())
	if strings.Contains(string(state), "ticket") || strings.Contains(string(state), "reason") {
		t.Fatal("sensitive popup state")
	}
	m.key(press(tea.KeyEscape))
	if m.form != nil || m.busy != "" {
		t.Fatal("cancel launched a request")
	}
}

func TestLookupAndRestore(t *testing.T) {
	m := loaded(accounts)
	m.demo = false
	m.input("post")
	m.mode = "Proxy + psql"
	state := m.snapshot()
	if state == nil {
		t.Fatal("state absent")
	}
	restored := loaded(accounts)
	restored.restore(state.State)
	if restored.selected().ID != "b" || restored.mode != m.mode {
		t.Fatal("lost selection")
	}
	restored.input("gres")
	restored.restore(state.State)
	if restored.query != "postgres" {
		t.Fatal("overwrote typing during load")
	}
	m.done(result{request{Op: "lookup", Path: "test/db"}, response{Reused: true}})
	if m.form != nil || !strings.Contains(m.notice, "Focused") {
		t.Fatal("reuse should skip review")
	}
	m.done(result{request{Op: "lookup", Path: "test/db"}, response{}})
	if m.form == nil {
		t.Fatal("missing form")
	}
	m.manual = true
	if m.snapshot() != nil {
		t.Fatal("saved a manual path")
	}
}

func TestRemoteSession(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	expiry := now.Add(90 * time.Second).Format(time.RFC3339)
	if remaining(expiry, now) != "00:01:30" || remaining(expiry, now.Add(time.Hour)) != "Expired" || remaining("", now) != "Unknown" {
		t.Fatal("time left")
	}
	m := loaded(accounts)
	m.now = now
	m.page = sessions
	m.data.Rows = []row{{ID: "unique", Remote: true, AccountID: "b", Path: "test/db", Expiry: expiry, Type: "postgres"}}
	m.filter()
	if !strings.Contains(m.View().Content, "00:01:30") {
		t.Fatal(m.View().Content)
	}
	cmd := m.activate(false)
	req := cmd().(result).req
	if req.Op != "reconnect" || req.ID != "b" {
		t.Fatal(req)
	}
	m.done(result{req, response{Profile: "test", Rows: []row{sample().Rows[1]}}})
	if m.form == nil || !m.form.launch.Fresh || m.form.reason != "" {
		t.Fatal("must review fresh connection")
	}
	m.applyRefresh(refreshed{response{}, m.generation})
	if len(m.data.Rows) != 1 {
		t.Fatal("refresh replaced review")
	}
}

func TestRefreshSelection(t *testing.T) {
	m := loaded(accounts)
	m.cursor = 1
	updated := sample()
	updated.Rows = updated.Rows[1:]
	m.applyRefresh(refreshed{updated, m.generation})
	if m.selected().ID != "b" || m.cursor != 0 {
		t.Fatal("cursor drift")
	}
	m.changePage(favorites)
	m.applyRefresh(refreshed{response{}, m.generation - 1})
	if len(m.data.Rows) != 2 {
		t.Fatal("stale refresh")
	}
}

func TestMotionAndReviewFit(t *testing.T) {
	m := loaded(accounts)
	m.activate(true)
	for _, w := range []int{34, 50, 80, 120} {
		m.width = w
		m.height = 13
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != 13 || !strings.Contains(lines[11], "Connect") {
			t.Fatal("hidden confirmation")
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > w {
				t.Fatal("overflow")
			}
		}
	}
	m.form = nil
	m.height = 18
	m.busy = "catalog"
	m.motion = true
	first := m.View().Content
	m.frame += 3
	if first == m.View().Content {
		t.Fatal("motion missing")
	}
	m.motion = false
	first = m.View().Content
	m.frame += 3
	if first != m.View().Content {
		t.Fatal("reduced motion")
	}
}
