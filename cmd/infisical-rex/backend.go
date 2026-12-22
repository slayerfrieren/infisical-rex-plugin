package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

var openAPI = login
var clients = map[string]string{"postgres": "psql", "redis": "redis-cli", "mysql": "mysql", "mongodb": "mongosh"}
var helpers = map[string][]string{"kubernetes": {"kubectl", "k9s"}, "aws-iam": {"aws"}, "gcp-service-account": {"gcloud"}}
var required = map[string]string{"azure-cli": "az", "gcp-service-account": "gcloud"}

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func favoriteFile(profile, id string) string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "infisical-rex", "favorites", digest(profile+"\x00"+id))
}
func toggleStar(profile, id string) (response, error) {
	p := favoriteFile(profile, id)
	failure := errors.New("Could not save favorite. Check your config directory.")
	if p == "" || profile == "" || id == "" || os.MkdirAll(filepath.Dir(p), 0700) != nil {
		return response{}, failure
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) && os.Remove(p) == nil {
		return response{}, nil
	}
	if err != nil || f.Close() != nil {
		return response{}, failure
	}
	return response{Star: true}, nil
}
func installedTools() []string {
	tools := []string{}
	for _, name := range []string{"aws", "az", "gcloud", "k9s", "kubectl", "mongosh", "mysql", "psql", "redis-cli"} {
		if _, err := exec.LookPath(name); err == nil {
			tools = append(tools, name)
		}
	}
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("/usr/bin/open"); err == nil {
			tools = append(tools, "RDP")
		}
	}
	return tools
}
func modesFor(kind string) []string {
	if tools := helpers[kind]; tools != nil {
		m := []string{"Connect"}
		for _, v := range tools {
			m = append(m, "Scoped "+v)
		}
		return m
	}
	if kind == "windows" || kind == "windows-ad" {
		if runtime.GOOS == "darwin" {
			return []string{"Connect", "Proxy + RDP"}
		}
		return []string{"Connect"}
	}
	if kind == "azure-cli" {
		return []string{"Connect"}
	}
	if client := clients[kind]; client != "" {
		return []string{"Connect", "Proxy + Shell", "Proxy + " + client, "Proxy"}
	}
	return basicModes
}
func database(kind string) bool {
	return clients[kind] != "" || slices.Contains([]string{"mssql", "snowflake", "clickhouse", "oracledb", "cockroachdb"}, kind)
}

func catalog(ctx context.Context, q request) (response, error) {
	a, err := openAPI(ctx, q)
	if err != nil {
		return response{}, err
	}
	defer a.client.CloseIdleConnections()
	rows, err := a.list(false)
	if err != nil {
		return response{}, err
	}
	res := response{Profile: a.profile, Caption: a.caption, Identity: a.identity, Installed: installedTools()}
	if q.Op == "reconnect" {
		r, e := currentAccount(a, q, rows)
		if e != nil {
			return response{}, e
		}
		rows = []row{r}
	}
	if q.History && !a.history(rows) {
		res.Warning = "Partial request history · current grants still shown"
	}
	if q.Activity {
		res.Active, err = a.list(true)
		if err != nil && res.Warning == "" {
			res.Warning = "Activity unavailable · local indicators only"
		}
	}
	panes := map[string]string{}
	if q.Op != "menu" {
		for _, p := range registry(ctx) {
			if p.Scope == a.identity && panes[p.Account] == "" {
				panes[p.Account] = p.Block
			}
		}
	}
	counts := map[string]int{}
	for _, r := range res.Active {
		counts[r.AccountID]++
	}
	cockroach := false
	for i := range rows {
		r := &rows[i]
		fi, e := os.Stat(favoriteFile(a.profile, r.ID))
		r.Star = e == nil && fi.Mode().IsRegular()
		r.Modes = modesFor(r.Type)
		r.Database = database(r.Type)
		r.Pane = panes[r.ID]
		r.Active = counts[r.ID]
		cockroach = cockroach || r.Type == "cockroachdb"
	}
	if cockroach {
		ver, _ := cli(ctx, "--version")
		res.UnsupportedCockroach = strings.Contains(ver, "0.44.13")
	}
	if q.Restore {
		res.State = popupState(ctx, a.profile, a.caption, a.identity, nil)
	}
	res.Rows = rows
	return res, nil
}
func currentAccount(a *api, q request, rows []row) (row, error) {
	if q.Identity != a.identity || q.Profile != a.profile || q.Caption != a.caption {
		return row{}, errors.New("Profile changed. Refresh before continuing.")
	}
	for _, r := range rows {
		if r.ID == q.ID && r.Path == q.Path && r.Blocked == "" && !r.Pending {
			return r, nil
		}
	}
	return row{}, errors.New("Account changed or unavailable. Refresh Accounts.")
}
func (a *api) review(q request) error {
	rows, err := a.list(false)
	if err != nil {
		return err
	}
	r, err := currentAccount(a, q, rows)
	if err != nil {
		return err
	}
	if q.Type != r.Type || q.Checks != r.Checks || q.Status != r.Status || q.Maximum != r.Maximum || r.Status == "Granted" && decision(r, time.Now()) == "Expired" {
		return errors.New("Access requirements changed. Refresh Accounts.")
	}
	if r.NeedsReason && strings.TrimSpace(q.Reason) == "" {
		return errors.New("An audit reason is required.")
	}
	if q.Op == "request" {
		if r.Status != "Approval" || q.Seconds <= 0 || r.Maximum > 0 && q.Seconds > int64(r.Maximum) {
			return errors.New("Check approval requirements and duration.")
		}
		return a.submit(q)
	}
	if r.Status == "Approval" {
		return errors.New("Submit an access request first.")
	}
	if problem := (&wizard{account: r, duration: q.Duration}).durationError(); problem != "" {
		return errors.New(problem)
	}
	return nil
}
func optionsFor(q request) map[string]any {
	opts := map[string]any{"path": q.Path}
	for k, v := range map[string]string{"profile": q.Profile, "org": q.Org, "account_id": q.ID, "scope": q.Identity, "target": q.Target} {
		if v != "" {
			opts[k] = v
		}
	}
	switch q.Mode {
	case "Proxy + Shell":
		opts["workspace"] = true
	case "Proxy":
		opts["proxy"] = true
	default:
		if v, ok := strings.CutPrefix(q.Mode, "Scoped "); ok {
			opts["helper"] = v
		}
		if v, ok := strings.CutPrefix(q.Mode, "Proxy + "); ok {
			opts["client"] = v
		}
	}
	if q.Fresh {
		opts["fresh"] = true
	}
	return opts
}
func launch(ctx context.Context, q request) (response, error) {
	if !slices.Contains(modesFor(q.Type), q.Mode) {
		return response{}, errors.New("Choose a supported connection mode.")
	}
	opts := optionsFor(q)
	if q.Op == "lookup" {
		opts["lookup"] = true
	} else {
		if q.Duration != "" {
			a, err := openAPI(ctx, q)
			if err != nil {
				return response{}, err
			}
			defer a.client.CloseIdleConnections()
			if err = a.review(q); err != nil {
				return response{}, err
			}
			opts["duration"] = q.Duration
			opts["reviewed"] = true
			if q.Reason != "" {
				opts["reason"] = q.Reason
			}
		}
		tools := installedTools()
		for _, v := range []any{opts["helper"], opts["client"], required[q.Type]} {
			if tool, ok := v.(string); ok && tool != "" && !slices.Contains(tools, tool) {
				return response{}, fmt.Errorf("Install %s or change mode with Tab.", tool)
			}
		}
	}
	res, err := action(ctx, "infisical_pam", opts)
	return response{Reused: res.Reused, Pane: res.Block}, err
}
func menu(ctx context.Context) error {
	data, err := catalog(ctx, request{Op: "menu"})
	if err != nil {
		return err
	}
	items := []map[string]string{}
	targets := map[string]any{}
	for _, r := range data.Rows {
		if r.Blocked != "" || r.Pending || r.Type == "cockroachdb" && data.UnsupportedCockroach {
			continue
		}
		choices := []string{}
		for _, tool := range helpers[r.Type] {
			if slices.Contains(data.Installed, tool) {
				choices = append(choices, "Scoped "+tool)
			}
		}
		if r.Database {
			choices = append(choices, "Proxy + Shell")
		} else {
			choices = append(choices, "Connect")
		}
		if c := clients[r.Type]; c != "" && slices.Contains(data.Installed, c) {
			choices = append(choices, "Proxy + "+c)
		}
		detail := r.Status
		if r.Checks != "" {
			detail += " · " + r.Checks
		}
		for _, mode := range choices {
			id := strconv.Itoa(len(items) + 1)
			targets[id] = optionsFor(request{Path: r.Path, Mode: mode, Profile: data.Profile, Identity: data.Identity, ID: r.ID})
			items = append(items, map[string]string{"id": id, "title": r.Path, "subtitle": r.Type + " · " + mode, "detail": detail})
		}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"caption": data.Caption, "items": items, "targets": targets})
}
func dispatch(ctx context.Context, q request) (response, error) {
	switch q.Op {
	case "open", "lookup":
		return launch(ctx, q)
	case "reconnect", "catalog":
		return catalog(ctx, q)
	case "panes":
		return dashboardPanes(ctx, q)
	case "stop":
		return response{}, stopManaged(ctx, q)
	case "request":
		a, err := openAPI(ctx, q)
		if err != nil {
			return response{}, err
		}
		defer a.client.CloseIdleConnections()
		return response{}, a.review(q)
	case "star":
		return toggleStar(q.Profile, q.ID)
	case "save":
		popupState(ctx, q.Profile, q.Caption, q.Identity, q.State)
		return response{}, nil
	case "focus":
		return focusPane(ctx, q), nil
	}
	return response{}, errors.New("Unknown operation.")
}
func liveBackend(parent context.Context) backend {
	return func(q request) response {
		ctx, cancel := context.WithTimeout(parent, 45*time.Second)
		defer cancel()
		res, err := dispatch(ctx, q)
		if err != nil {
			res.Error = err.Error()
			if ctx.Err() != nil {
				res.Error = "Operation timed out. Check Requests and Rex before retrying."
			}
		}
		return res
	}
}
