package main

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Only the account browser's navigation survives a popup. A form, manual
// path, reason or credential never becomes part of the saved state.
func (m *model) snapshot() *request {
	if m.manual || m.page == sessions || m.data.Profile == "" || m.loading() || len(m.query) > 512 {
		return nil
	}
	state := &browserState{Page: m.page, ID: m.selected().ID, Query: m.query, Kind: m.kind, Folder: m.folder, Mode: m.mode}
	return &request{Op: "save", Profile: m.data.Profile, Caption: m.data.Caption, State: state}
}

func (m *model) restore(state *browserState) {
	if state == nil || m.query != "" || (state.Page != accounts && state.Page != favorites && state.Page != requests) {
		return
	}
	m.page = state.Page
	m.query, m.kind, m.folder, m.mode = printable(state.Query), printable(state.Kind), printable(state.Folder), state.Mode
	m.filter()
	m.selectID(state.ID)
}

func (m *model) selectID(id string) {
	for i, index := range m.visible {
		if m.data.Rows[index].ID == id {
			m.cursor = i
			break
		}
	}
	m.scrollToCursor()
}

func remaining(expiry string, now time.Time) string {
	until, err := time.Parse(time.RFC3339, expiry)
	if err != nil {
		return "Unknown"
	}
	if !until.After(now) {
		return "Expired"
	}
	seconds := int(until.Sub(now).Round(time.Second) / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds%3600/60, seconds%60)
}

type clockTick time.Time
type refreshed struct {
	data       response
	generation int
}

func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return clockTick(t) }) }

// Refresh in the background without losing the current selection. Drop a
// stale response if navigation, a review or an explicit reload intervened.
func (m *model) onTick(now time.Time) tea.Cmd {
	m.now = now
	if (m.page != sessions && m.page != requests) || m.overlay || m.form != nil || m.help || m.busy != "" ||
		m.refreshing || now.Before(m.nextRefresh) {
		return tick()
	}
	req := request{Op: "catalog"}
	if m.page == sessions {
		req.Op = "panes"
		req.Dashboard = true
	}
	m.refreshing = true
	service, generation := m.service, m.generation
	return tea.Batch(tick(), func() tea.Msg { return refreshed{service(req), generation} })
}

func (m *model) applyRefresh(msg refreshed) {
	m.refreshing = false
	m.nextRefresh = time.Now().Add(30 * time.Second)
	if msg.generation != m.generation || m.busy != "" || m.form != nil {
		return
	}
	id := m.selected().ID
	if msg.data.Error != "" {
		m.data.Warning = "Refresh failed · Ctrl+R to retry"
		return
	}
	m.data = msg.data
	m.filter()
	m.selectID(id)
}

func localStamp(raw string) string {
	stamp, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "Unknown"
	}
	return stamp.Local().Format("Jan 02 15:04 MST")
}

func (m *model) sessionSummary() string {
	local, active := 0, 0
	for _, r := range m.data.Rows {
		if !r.Remote {
			local++
		} else if remaining(r.Expiry, m.now) != "Expired" {
			active++
		}
	}
	return fmt.Sprintf("Rex panes  %d   ·   Active PAM  %d   ·   Auto-refresh 30s", local, active)
}
