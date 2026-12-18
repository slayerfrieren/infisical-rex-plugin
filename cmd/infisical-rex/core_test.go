package main

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestPreferredClientAndScopedHistory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := loaded(accounts)
	m.demo = false
	m.readHistory()
	m.data.Installed = []string{"psql"}
	m.cursor = 1
	if !strings.Contains(m.action(), "Proxy + psql") {
		t.Fatal("didn't suggest installed client")
	}
	m.data.Installed = []string{}
	if !strings.Contains(m.action(), "Proxy + Shell") {
		t.Fatal("missing client not detected")
	}
	m.remember(request{ID: "b", Mode: "Proxy", Path: "private/name", Reason: "sensitive info"})
	b, err := os.ReadFile(m.historyFile)
	if err != nil || strings.Contains(string(b), "private") || strings.Contains(string(b), "sensitive") {
		t.Fatal("unexpected history")
	}
	n := loaded(accounts)
	n.demo = false
	n.readHistory()
	n.key(ctrl('y'))
	if len(n.visible) != 1 || n.selected().ID != "b" {
		t.Fatal("recency")
	}
	modes, i := n.modes()
	if modes[i] != "Proxy" {
		t.Fatal("lost preferred mode")
	}
	n.setData(response{Profile: "other", Rows: sample().Rows})
	if n.pref("b").At != 0 {
		t.Fatal("crossed profiles")
	}
}
func TestFiltersScopeAndRefresh(t *testing.T) {
	m := loaded(accounts)
	m.key(ctrl('b'))
	m.choice.cursor = len(m.choice.folders) + 1
	m.pickKey("space", "")
	m.pickKey("down", "")
	m.pickKey("space", "")
	m.pickKey("enter", "")
	if len(m.types) != 2 || len(m.visible) != 3 {
		t.Fatal("multiple types")
	}
	m.input("bstn")
	if len(m.visible) != 1 || m.selected().ID != "a" {
		t.Fatal("fuzzy")
	}
	m.key(ctrl('u'))
	m.input("test")
	m.key(press(tea.KeyDown))
	cmd := m.key(ctrl('r'))
	r := cmd().(result)
	r.data = sample()
	r.data.Rows[1], r.data.Rows[2] = r.data.Rows[2], r.data.Rows[1]
	m.done(r)
	if m.selected().ID != "c" || m.query != "test" || len(m.types) != 2 {
		t.Fatal("refresh lost navigation")
	}
	m.key(ctrl('o'))
	m.pickKey("", "other")
	m.pickKey("tab", "")
	m.pickKey("", "org-id")
	cmd = m.pickKey("enter", "")
	req := cmd().(result).req
	if req.Profile != "other" || req.Org != "org-id" || m.query != "" || len(m.types) > 0 {
		t.Fatal("scope change")
	}
}
func TestRequestLifecycle(t *testing.T) {
	m := loaded(accounts)
	m.cursor = 1
	m.activate(false)
	m.formKey("custom", "")
	m.formKey("", "1h15m")
	cmd := m.formKey("confirm", "")
	result := cmd().(result)
	if result.req.Op != "request" || result.req.Seconds != 4500 {
		t.Fatal("request")
	}
	m.done(result)
	if !m.selected().Pending || m.activate(false) != nil || m.form != nil {
		t.Fatal("duplicate pending request")
	}
	prev := m.data
	data := sample()
	data.Rows[1].Status = "Granted"
	data.Rows[1].Expiry = m.now.Add(3 * time.Minute).Format(time.RFC3339)
	m.setData(data)
	m.alerts(prev)
	if !strings.Contains(m.notice, "granted") {
		t.Fatal("no notification")
	}
	m.changePage(requests)
	m.selectID("b")
	m.activate(false)
	if m.form == nil || m.form.launch.Op != "open" {
		t.Fatal("grant should open review")
	}
	m.form = nil
	m.expiryAlert()
	if !strings.Contains(m.notice, "expires") {
		t.Fatal("no warning")
	}
	m.notice = ""
	m.expiryAlert()
	if m.notice != "" {
		t.Fatal("duplicate alert")
	}
	m.now = m.now.Add(4 * time.Minute)
	if m.requestReady(m.selected()) {
		t.Fatal("expired grant")
	}
}
func TestProxyControls(t *testing.T) {
	m := loaded(sessions)
	m.data.Rows = []row{{ID: "pane", PID: 42, Managed: true, Endpoint: "127.0.0.1:1234"}}
	m.filter()
	if m.key(ctrl('e')) == nil {
		t.Fatal("copy")
	}
	if m.key(ctrl('w')) != nil || m.choice == nil {
		t.Fatal("stop needs confirmation")
	}
	m.pickKey("esc", "")
	m.key(ctrl('w'))
	r := m.pickKey("enter", "")().(result)
	if r.req.PID != 42 || r.req.ID != "pane" || r.req.Op != "stop" {
		t.Fatal("wrong target")
	}
}
