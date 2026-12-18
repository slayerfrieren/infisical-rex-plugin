package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Local history contains only a scoped digest, last mode and timestamp.
// A launch means the pane opened, not that authentication succeeded.
type preference struct {
	Key, Mode string
	At        int64
}

func (m *model) prefKey(id string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(m.scope+"\x00"+id)))
}

func (m *model) pref(id string) preference {
	if len(m.history) == 0 {
		return preference{}
	}
	k := m.prefKey(id)
	for _, p := range m.history {
		if p.Key == k {
			return p
		}
	}
	return preference{}
}

func (m *model) readHistory() {
	if m.demo {
		return
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		base = dir
	}
	m.historyFile = filepath.Join(base, "infisical-rex", "recent.json")
	b, err := os.ReadFile(m.historyFile)
	var items []preference
	if err == nil && json.Unmarshal(b, &items) == nil {
		m.history = items[:min(100, len(items))]
	}
}

func (m *model) remember(req request) {
	if req.ID == "" || req.Mode == "" || m.scope == "" {
		return
	}
	key := m.prefKey(req.ID)
	items := slices.DeleteFunc(m.history, func(p preference) bool { return p.Key == key })
	m.history = append([]preference{{key, req.Mode, time.Now().UnixNano()}}, items[:min(99, len(items))]...)
	if m.demo || m.historyFile == "" {
		return
	}
	dir := filepath.Dir(m.historyFile)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".recent-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(m.history)
	if f.Close() == nil && err == nil {
		_ = os.Rename(f.Name(), m.historyFile)
	}
}

func (m *model) preferred(r row, installed []string) string {
	available := func(mode string) bool {
		if !slices.Contains(r.Modes, mode) {
			return false
		}
		if mode == "Proxy + Shell" || mode == "Connect" || mode == "Proxy" {
			return true
		}
		return installed == nil || slices.Contains(installed, strings.TrimPrefix(strings.TrimPrefix(mode, "Proxy + "), "Scoped "))
	}
	if prev := m.pref(r.ID).Mode; available(prev) {
		return prev
	}
	if installed != nil {
		for _, mode := range r.Modes {
			if (strings.HasPrefix(mode, "Scoped ") || strings.HasPrefix(mode, "Proxy + ") && mode != "Proxy + Shell") && available(mode) {
				return mode
			}
		}
		if r.Database && available("Proxy + Shell") {
			return "Proxy + Shell"
		}
	}
	return ""
}

func decision(r row, now time.Time) string {
	if r.Pending {
		return "Pending"
	}
	if r.Status == "Granted" {
		if remaining(r.Expiry, now) == "Expired" {
			return "Expired"
		}
		return "Granted"
	}
	return r.Decision
}

func (m *model) requestReady(r row) bool {
	return decision(r, m.now) == "Granted" && r.Blocked == "" && r.ID != ""
}

func (m *model) scoped(req request) request {
	req.Org = m.org
	if req.Profile == "" {
		req.Profile = m.profile
	}
	if req.Op == "catalog" || req.Op == "panes" {
		req.History = m.page == requests
		req.Activity = req.Op == "catalog" && !m.overlay
	} else {
		req.Identity = m.data.Identity
	}
	return req
}

func (m *model) alerts(previous response) tea.Cmd {
	if previous.Identity != m.data.Identity || previous.Profile != m.data.Profile {
		return nil
	}
	old := map[string]bool{}
	for _, r := range previous.Rows {
		if r.Pending {
			old[r.ID] = true
		}
	}
	for _, r := range m.data.Rows {
		if old[r.ID] && m.requestReady(r) {
			return m.notify("Access granted · open Requests")
		}
	}
	return nil
}

func (m *model) notify(message string) tea.Cmd {
	m.notice = message
	if m.demo {
		return nil
	}
	// Bell and Rex program status carry no account names or reasons.
	bell := tea.Raw("\a" + status("blocked:kind=question"))
	if runtime.GOOS != "darwin" || os.Getenv("INFISICAL_REX_NOTIFICATIONS") == "0" {
		return bell
	}
	// Fixed text only. A notification can appear on a locked screen.
	script := `display notification "PAM access expires soon" with title "Infisical for Rex"`
	if strings.HasPrefix(message, "Access granted") {
		script = `display notification "PAM access granted" with title "Infisical for Rex"`
	}
	return tea.Batch(bell, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script).Run()
		return nil
	})
}

func (m *model) expiryAlert() tea.Cmd {
	if m.form != nil || m.busy != "" || m.choice != nil {
		return nil
	}
	for _, rows := range [][]row{m.data.Rows, m.data.Active} {
		for _, r := range rows {
			if !r.Remote && r.Status != "Granted" {
				continue
			}
			until, err := time.Parse(time.RFC3339, r.Expiry)
			if err != nil || !until.After(m.now) || until.Sub(m.now) > 5*time.Minute {
				continue
			}
			key := m.scope + r.ID + r.Expiry
			if m.warned[key] {
				continue
			}
			if m.warned == nil {
				m.warned = map[string]bool{}
			}
			m.warned[key] = true
			what := "Grant"
			if r.Remote {
				what = "Session"
			}
			return m.notify(what + " expires in " + remaining(r.Expiry, m.now) + " · " + printable(r.Path))
		}
	}
	return nil
}

// Use the Rex CLI directly for pane navigation. Scope the operation to
// the browser's own session even on hosts without REX_SESSION.
func focusPane(ctx context.Context, req request) response {
	failed := response{Error: "Pane unavailable · refresh Sessions"}
	data, err := exec.CommandContext(ctx, "rex", "--autostart=false", "block", "inspect", os.Getenv("REX_BLOCK"), "--json").Output()
	var current struct {
		ID string `json:"session_id"`
	}
	if err != nil || json.Unmarshal(data, &current) != nil || current.ID == "" || req.ID == "" || strings.HasPrefix(req.ID, "-") || req.Session != "" && current.ID != req.Session {
		return failed
	}
	if exec.CommandContext(ctx, "rex", "--autostart=false", "focus", "-s", current.ID, req.ID).Run() != nil {
		return failed
	}
	return response{}
}
