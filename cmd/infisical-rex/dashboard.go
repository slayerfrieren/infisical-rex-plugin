package main

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Each page keeps just its navigation while the browser stays open.
func (m *model) currentState() *browserState {
	mode := m.mode
	if m.modeID != "" && m.modeID != m.selected().ID {
		mode = ""
	}
	return &browserState{Types: m.types, Recent: m.recent, Page: m.page, ID: m.selected().ID, Query: m.query, Kind: m.kind, Folder: m.folder, Mode: mode}
}

func (m *model) setData(data response) {
	// A local-only pane listing has no Infisical identity.
	if data.Profile != "" {
		scope := data.Profile + "\x00" + data.Caption + "\x00" + data.Identity
		if m.scope != "" && m.scope != scope {
			m.contexts = [quick]*browserState{}
			m.reload = nil
			if !m.loading() {
				m.clear()
			}
		}
		m.scope = scope
	}
	m.data = data
}

func (m *model) resumePage() {
	state := m.contexts[m.page]
	m.contexts[m.page] = nil
	if state == nil || m.query != "" {
		m.filter()
		return
	}
	m.restoreSelection(state)
}

// Only the account browser's navigation survives a popup. A form, manual
// path, reason or credential never becomes part of the saved state.
func (m *model) snapshot() *request {
	if m.manual || m.page == sessions || m.data.Profile == "" || m.loading() || len(m.query) > 512 {
		return nil
	}
	return &request{Op: "save", Identity: m.data.Identity, Profile: m.data.Profile, Caption: m.data.Caption, State: m.currentState()}
}

func (m *model) restore(state *browserState) {
	if state == nil || m.query != "" || (state.Page != accounts && state.Page != favorites && state.Page != requests) {
		m.filter()
		return
	}
	m.restoreSelection(state)
}

func (m *model) restoreSelection(state *browserState) {
	m.page = state.Page
	m.modeID = state.ID
	m.types, m.recent = state.Types, state.Recent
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
	alert := m.expiryAlert()
	if m.choice != nil || m.overlay || m.manual || m.form != nil || m.help || m.busy != "" ||
		m.refreshing || now.Before(m.nextRefresh) {
		return tea.Batch(tick(), alert)
	}
	req := request{Op: "catalog"}
	if m.page == sessions {
		req.Op = "panes"
		req.Dashboard = true
	}
	req = m.scoped(req)
	m.refreshing = true
	service, generation := m.service, m.generation
	return tea.Batch(tick(), alert, func() tea.Msg { return refreshed{service(req), generation} })
}

func (m *model) applyRefresh(msg refreshed) {
	m.refreshing = false
	m.nextRefresh = time.Now().Add(30 * time.Second)
	if msg.generation != m.generation || m.busy != "" || m.form != nil || m.choice != nil || m.manual {
		return
	}
	id, scope := m.selected().ID, m.scope
	if msg.data.Error != "" {
		m.data.Warning = "Stale data · " + printable(msg.data.Error)
		return
	}
	m.setData(msg.data)
	m.filter()
	if m.data.Profile == "" || m.scope == scope {
		m.selectID(id)
	}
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
