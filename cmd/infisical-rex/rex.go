package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type pane struct {
	ID    string `json:"block_id"`
	Label string
}
type layout struct {
	Windows []struct {
		Label  string
		Layers []struct{ Blocks []pane }
	}
}
type process struct {
	Child struct {
		Name string
		PID  int
	}
	Exit json.RawMessage `json:"last_exit"`
}

func (p process) finished() bool { return len(p.Exit) > 0 && string(p.Exit) != "null" }
func (p process) proxyPID() int {
	if p.finished() || p.Child.Name != "infisical" || p.Child.PID <= 0 {
		return 0
	}
	return p.Child.PID
}

type portReport struct {
	Truncated bool
	Ports     []struct {
		PID, Port int
		Address   string
	}
}

func (r portReport) endpoint(pid int) string {
	if r.Truncated || pid <= 0 {
		return ""
	}
	addr := ""
	for _, p := range r.Ports {
		if p.PID != pid {
			continue
		}
		if addr != "" || p.Port <= 0 || p.Port > 65535 || p.Address != "127.0.0.1" && p.Address != "::1" {
			return ""
		}
		addr = net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
	}
	return addr
}

type record struct {
	Session, Scope, Account, Block string
	Proxy                          bool
}
type actionResult struct {
	Records []record
	State   string
	Reused  bool
	Block   string `json:"block_id"`
}

func rex(ctx context.Context, input, out any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "rex", append([]string{"--autostart=false"}, args...)...)
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		cmd.Stdin = bytes.NewReader(b)
	}
	data, err := cmd.Output()
	if err != nil || out != nil && json.Unmarshal(data, out) != nil {
		return errors.New("Could not reach this Rex pane. Check rex actions and refresh.")
	}
	return nil
}
func action(ctx context.Context, name string, opts map[string]any) (actionResult, error) {
	var result actionResult
	err := rex(ctx, opts, &result, "do", "-b", os.Getenv("REX_BLOCK"), name, "--args", "-", "--json")
	return result, err
}
func registry(ctx context.Context) []record {
	data, _ := action(ctx, "infisical_managed", map[string]any{})
	return data.Records
}
func sessionID(ctx context.Context) (string, error) {
	var s struct {
		ID string `json:"session_id"`
	}
	if rex(ctx, nil, &s, "block", "inspect", os.Getenv("REX_BLOCK"), "--json") != nil || s.ID == "" {
		return "", errors.New("Could not identify the Rex session.")
	}
	return s.ID, nil
}
func describe(ctx context.Context, session, id, method string, out any) error {
	return rex(ctx, nil, out, "block", "call", "-s", session, "-b", id, method)
}
func stopProxy(ctx context.Context, session, id string, pid int) error {
	var proc process
	if pid <= 0 || describe(ctx, session, id, "process", &proc) != nil || proc.proxyPID() != pid {
		return errors.New("Proxy changed. Refresh Sessions.")
	}
	return rex(ctx, nil, nil, "send-key", "-s", session, "-b", id, "ctrl+c")
}
func readLayout(ctx context.Context, session string) (layout, error) {
	var l layout
	err := rex(ctx, nil, &l, "session", "inspect", session, "--json")
	return l, err
}
func localPanes(ctx context.Context, session string) ([]row, error) {
	l, err := readLayout(ctx, session)
	if err != nil {
		return nil, err
	}
	var rows []row
	for _, w := range l.Windows {
		for _, layer := range w.Layers {
			for _, b := range layer.Blocks {
				if b.Label != "PAM access" && b.Label != "PAM proxy" {
					continue
				}
				var proc process
				if describe(ctx, session, b.ID, "process", &proc) != nil {
					continue
				}
				r := row{ID: b.ID, Path: printable(strings.TrimPrefix(w.Label, "PAM · ")), Type: b.Label, Status: "Open", PID: proc.proxyPID()}
				switch {
				case proc.finished():
					r.Status = "Finished"
				case r.PID > 0:
					r.Status = "Running"
					var ports portReport
					if describe(ctx, session, b.ID, "ports", &ports) == nil {
						r.Endpoint = ports.endpoint(r.PID)
						if r.Endpoint != "" {
							r.Status = "Listening"
						}
					}
				default:
					var report struct{ Records []struct{ App, State string } }
					if describe(ctx, session, b.ID, "program_status", &report) == nil {
						for _, v := range report.Records {
							if v.App == "infisical" && v.State == "blocked" {
								r.Status = "Prompt"
							}
						}
					}
				}
				rows = append(rows, r)
			}
		}
	}
	return rows, nil
}
func stopManaged(ctx context.Context, q request) error {
	session, err := sessionID(ctx)
	if err == nil && session == q.Session && q.Identity != "" {
		for _, p := range registry(ctx) {
			if p.Proxy && p.Session == session && p.Scope == q.Identity && p.Block == q.ID {
				return stopProxy(ctx, session, q.ID, q.PID)
			}
		}
	}
	return errors.New("Proxy is no longer managed. Refresh Sessions.")
}
func dashboardPanes(ctx context.Context, q request) (response, error) {
	session, err := sessionID(ctx)
	if err != nil {
		return response{}, err
	}
	rows, err := localPanes(ctx, session)
	if err != nil {
		return response{}, err
	}
	res := response{Rows: rows, Session: session, Caption: "Current Rex session"}
	if !q.Dashboard {
		return res, nil
	}
	a, err := openAPI(ctx, q)
	if err == nil {
		defer a.client.CloseIdleConnections()
		if remote, e := a.list(true); e == nil {
			res.Profile, res.Caption, res.Identity = a.profile, a.caption, a.identity
			for _, p := range registry(ctx) {
				if p.Session == session && p.Proxy && p.Scope == a.identity {
					for i, r := range rows {
						if r.ID == p.Block && r.Type == "PAM proxy" {
							rows[i].Managed = true
						}
					}
				}
			}
			res.Rows = append(rows, remote...)
			return res, nil
		}
	}
	res.Warning = "PAM session list unavailable · local panes only"
	return res, nil
}
func popupState(ctx context.Context, profile, caption, identity string, state *browserState) *browserState {
	opts := map[string]any{"scope": digest(profile + "\x00" + caption + "\x00" + identity)}
	if state != nil {
		data, _ := json.Marshal(state)
		opts["state"] = string(data)
	}
	res, err := action(ctx, "infisical_browser_state", opts)
	var saved browserState
	if err != nil || json.Unmarshal([]byte(res.State), &saved) != nil {
		return nil
	}
	return &saved
}

func proxyPeer(l layout, id string) (string, error) {
	for _, w := range l.Windows {
		for _, layer := range w.Layers {
			if len(layer.Blocks) != 2 {
				continue
			}
			for i, b := range layer.Blocks {
				other := layer.Blocks[1-i]
				if b.ID == id && other.ID != id && other.Label == "PAM proxy" {
					return other.ID, nil
				}
			}
		}
	}
	return "", fmt.Errorf("Cannot identify this client's proxy.")
}
