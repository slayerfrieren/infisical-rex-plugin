package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Only navigation inputs are accepted from a block. No commands, URLs,
// write operations or arbitrary flags are part of the snapshot protocol.
type location struct {
	Product, Project, Label, Env, Path, Compare, Identity string
	Demo                                                  bool
}
type entry struct {
	Name, Kind, State, Detail, ID, Expiry, Checks string
	Limit                                         int
}
type snapshot struct {
	Title, Caption, Identity, Error string
	Items                           []entry
	Envs                            []string
}

func (l location) valid() bool {
	for _, x := range []string{l.Project, l.Label, l.Env, l.Path, l.Compare, l.Identity} {
		if printable(x) != x || len(x) > 1024 {
			return false
		}
	}
	return (l.Project == "" || !strings.ContainsAny(l.Project, "/\\") && l.Project != "." && l.Project != "..") &&
		(l.Path == "" || strings.HasPrefix(l.Path, "/") && path.Clean(l.Path) == l.Path)
}
func (l location) load(ctx context.Context) (snapshot, error) {
	if !l.valid() || !slices.Contains([]string{"pam", "requests", "favorites", "sessions", "secrets"}, l.Product) {
		return snapshot{}, errors.New("Invalid navigation scope.")
	}
	var a *api
	var err error
	result := snapshot{Caption: "Demo", Identity: "demo", Items: []entry{}}
	if !l.Demo {
		a, err = openAPI(ctx, request{})
		if err != nil {
			return snapshot{}, err
		}
		defer a.client.CloseIdleConnections()
		result.Caption, result.Identity = a.caption, a.identity
	}
	if l.Identity != "" && l.Identity != result.Identity {
		return snapshot{}, errors.New("Profile changed. Reopen the browser.")
	}
	switch l.Product {
	case "pam", "sessions", "requests", "favorites":
		remote := l.Product == "sessions"
		result.Title = "PAM accounts"
		op := "catalog"
		if remote {
			result.Title = "Active sessions"
			op = "panes"
		}
		var rows []row
		if l.Demo {
			rows = demoBackend()(request{Op: op}).Rows
		} else {
			rows, err = a.list(remote)
		}
		if err != nil {
			return snapshot{}, err
		}
		switch l.Product {
		case "requests":
			result.Title = "Access requests"
			if !l.Demo && !a.history(rows) {
				result.Title += " · Partial history"
			}
		case "favorites":
			result.Title = "Favorites"
		}
		now := time.Now()
		for _, r := range rows {
			if l.Product == "requests" {
				r.Status = decision(r, now)
				if r.Status == "" {
					continue
				}
			} else if l.Product == "favorites" {
				if !l.Demo {
					fi, e := os.Stat(favoriteFile(a.profile, r.ID))
					r.Star = e == nil && fi.Mode().IsRegular()
				}
				if !r.Star {
					continue
				}
			}
			if remote && !r.Remote {
				continue
			}
			if r.Status == "Granted" && decision(r, now) == "Expired" {
				r.Status = "Expired"
			}
			detail := r.Blocked
			if detail == "" {
				detail = r.Template
			}
			result.Items = append(result.Items, entry{Name: r.Path, ID: r.ID, Kind: resourceLabel(r.Type), State: r.Status, Checks: r.Checks, Detail: detail, Limit: r.Maximum, Expiry: r.Expiry})
		}
	case "secrets":
		err = l.secretView(a, &result)
	default:
		err = errors.New("Unknown view.")
	}
	return result, err
}

func nativeSnapshot(ctx context.Context) error {
	var l location
	if json.NewDecoder(io.LimitReader(os.Stdin, 16384)).Decode(&l) != nil {
		return errors.New("Invalid navigation request.")
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	s, err := l.load(ctx)
	if err != nil {
		s = snapshot{Error: err.Error()}
	}
	return json.NewEncoder(os.Stdout).Encode(s)
}

// Limit decoding to key metadata. Never deserialize values, comments,
// custom metadata, actor information or connection credentials into the UI.
type secretKey struct {
	SecretKey, UpdatedAt string
	Version              int
}
type importedKeys struct {
	Environment, SecretPath string
	Secrets                 []secretKey
}
type keyList struct {
	Secrets []secretKey
	Imports []importedKeys
}
type projectInfo struct {
	ID, Name, Type string
	Environments   []struct{ Slug string }
}

func (l location) keys(a *api, env string) (keyList, error) {
	if l.Demo {
		list := keyList{Secrets: []secretKey{{SecretKey: "DATABASE_URL", Version: 3}}, Imports: []importedKeys{
			{Environment: "shared", SecretPath: "/defaults", Secrets: []secretKey{{SecretKey: "LOG_LEVEL"}, {SecretKey: "CACHE_URL"}, {SecretKey: "DATABASE_URL"}}},
			{Environment: env, SecretPath: "/platform", Secrets: []secretKey{{SecretKey: "CACHE_URL"}}},
		}}
		if env == "dev" {
			list.Secrets = append(list.Secrets, secretKey{SecretKey: "DEBUG", Version: 1})
		} else {
			list.Secrets = append(list.Secrets, secretKey{SecretKey: "METRICS_URL", Version: 2})
		}
		return list, nil
	}
	q := url.Values{"projectId": {l.Project}, "environment": {env}, "secretPath": {l.Path}, "recursive": {"false"}, "includeImports": {"true"}, "includePersonalOverrides": {"false"}, "viewSecretValue": {"false"}, "expandSecretReferences": {"false"}}
	var list keyList
	err := a.exchange("/api/v4/secrets?"+q.Encode(), nil, &list)
	if err == nil && list.Secrets == nil {
		err = errors.New("Incomplete secret listing.")
	}
	return list, err
}

// As in the CLI, local keys win, then imports from last to first.
// Retain the other visible sources to explain an override.
func (k keyList) providers() map[string]entry {
	entries := map[string]entry{}
	add := func(key secretKey, source string) {
		if key.SecretKey == "" || key.SecretKey != printable(key.SecretKey) {
			return
		}
		e, found := entries[key.SecretKey]
		if found {
			e.Detail += " · overrides " + source
		} else {
			e = entry{Name: key.SecretKey, Kind: "Key", State: source, Detail: "Source " + source}
			if key.Version > 0 {
				e.Detail += fmt.Sprintf(" · v%d", key.Version)
			}
			if key.UpdatedAt != "" {
				e.Detail += " · " + printable(key.UpdatedAt)
			}
		}
		entries[key.SecretKey] = e
	}
	for _, v := range k.Secrets {
		add(v, "Local")
	}
	for i := len(k.Imports) - 1; i >= 0; i-- {
		origin := k.Imports[i]
		source := fmt.Sprintf("#%d %s", i+1, printable(origin.Environment+":"+origin.SecretPath))
		for _, v := range origin.Secrets {
			add(v, source)
		}
	}
	return entries
}
func compareKeys(first, second map[string]entry, left, right string) []entry {
	var rows []entry
	for key, v := range first {
		if w, ok := second[key]; ok {
			if v.State == w.State {
				v.State = "Both"
			} else {
				v.State = "Source differs"
			}
			v.Detail = left + " · " + v.Detail + " / " + right + " · " + w.Detail
		} else {
			v.State = left + " only"
		}
		rows = append(rows, v)
	}
	for key, w := range second {
		if _, ok := first[key]; !ok {
			w.State = right + " only"
			rows = append(rows, w)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}
func (l location) project(a *api) (projectInfo, error) {
	if l.Demo {
		return projectInfo{ID: "example", Name: "Checkout", Environments: []struct{ Slug string }{{"dev"}, {"prod"}}}, nil
	}
	var data struct{ Project projectInfo }
	if err := a.exchange("/api/v1/projects/"+url.PathEscape(l.Project), nil, &data); err != nil {
		return projectInfo{}, err
	}
	p := data.Project
	if p.ID != l.Project || p.Type != "" && p.Type != "secret-manager" {
		return projectInfo{}, errors.New("Project changed. Reopen Secrets.")
	}
	return p, nil
}
func (l location) secretView(a *api, s *snapshot) error {
	if l.Project == "" {
		s.Title = "Secrets · Projects"
		var list struct{ Projects []projectInfo }
		if l.Demo {
			list.Projects = []projectInfo{{ID: "example", Name: "Checkout"}}
		} else if err := a.exchange("/api/v1/projects?type=secret-manager", nil, &list); err != nil {
			return err
		}
		for _, p := range list.Projects {
			if p.ID != "" && (location{Project: p.ID}).valid() && (p.Type == "" || p.Type == "secret-manager") {
				s.Items = append(s.Items, entry{Kind: "Project", Name: printable(p.Name), ID: p.ID, State: "Environments"})
			}
		}
		return nil
	}
	p, err := l.project(a)
	if err != nil {
		return err
	}
	s.Title = printable(p.Name)
	for _, v := range p.Environments {
		if v.Slug == "" || printable(v.Slug) != v.Slug {
			continue
		}
		s.Envs = append(s.Envs, v.Slug)
		if l.Env == "" {
			s.Items = append(s.Items, entry{Name: v.Slug, ID: v.Slug, Kind: "Environment", State: "Browse"})
		}
	}
	if l.Env == "" {
		return nil
	}
	if !slices.Contains(s.Envs, l.Env) || l.Compare != "" && !slices.Contains(s.Envs, l.Compare) {
		return errors.New("Environment unavailable.")
	}
	if l.Path == "" {
		l.Path = "/"
	}
	s.Title += " · " + l.Env + " " + l.Path
	left, err := l.keys(a, l.Env)
	if err != nil {
		return err
	}
	if l.Compare != "" {
		right, e := l.keys(a, l.Compare)
		if e != nil {
			return e
		}
		s.Title += " ↔ " + l.Compare
		s.Items = compareKeys(left.providers(), right.providers(), l.Env, l.Compare)
		return nil
	}
	var folders struct{ Folders []struct{ Name string } }
	if l.Demo {
		if l.Path == "/" {
			folders.Folders = append(folders.Folders, struct{ Name string }{"services"})
		}
	} else {
		q := url.Values{"projectId": {p.ID}, "environment": {l.Env}, "path": {l.Path}, "recursive": {"false"}}
		if err = a.exchange("/api/v2/folders?"+q.Encode(), nil, &folders); err != nil {
			return err
		}
	}
	for _, v := range folders.Folders {
		if v.Name == "" || v.Name == "." || v.Name == ".." || strings.Contains(v.Name, "/") || printable(v.Name) != v.Name {
			continue
		}
		s.Items = append(s.Items, entry{Name: v.Name, Kind: "Folder", State: "Browse", ID: path.Join(l.Path, v.Name)})
	}
	for _, v := range left.providers() {
		s.Items = append(s.Items, v)
	}
	sort.Slice(s.Items, func(i, j int) bool {
		x, y := s.Items[i], s.Items[j]
		if x.Kind != y.Kind {
			return x.Kind == "Folder"
		}
		return x.Name < y.Name
	})
	for i, v := range left.Imports {
		s.Items = append(s.Items, entry{Name: printable(v.Environment + ":" + v.SecretPath), Kind: "Import", State: fmt.Sprintf("#%d", i+1), Detail: fmt.Sprintf("%d visible keys · later imports take priority", len(v.Secrets))})
	}
	return nil
}

func selectedShell(ctx context.Context, l location) error {
	if l.Demo || l.Compare != "" || !l.valid() || l.Env == "" || l.Project == "" || l.Identity == "" || l.Path == "" || strings.ContainsAny(l.Path, ",\"") {
		return errors.New("Select one valid folder first.")
	}
	if os.Getenv("INFISICAL_TOKEN") != "" {
		return errors.New("Unset INFISICAL_TOKEN before using a user-scoped shell.")
	}
	a, err := openAPI(ctx, request{})
	if err != nil {
		return err
	}
	defer a.client.CloseIdleConnections()
	if l.Identity != a.identity {
		return errors.New("Login changed. Reopen Secrets.")
	}
	p, err := l.project(a)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(p.Environments, func(e struct{ Slug string }) bool { return e.Slug == l.Env }) {
		return errors.New("Unknown environment.")
	}
	fmt.Printf("\n  %s\n  Project  %s (%s)\n  Scope    %s  %s\n  Bash and its children will receive secrets. Only continue for a trusted project.\n", a.caption, printable(p.Name), p.ID, l.Env, l.Path)
	answer, err := startPrompts().read("Type open to continue", "")
	if err != nil || answer != "open" {
		fmt.Print(status("idle"))
		return err
	}
	check, err := openAPI(ctx, request{Profile: a.profile})
	if err != nil {
		return err
	}
	check.client.CloseIdleConnections()
	if check.identity != l.Identity {
		return errors.New("Login changed. Reopen Secrets.")
	}
	return runCLI("run", "--profile="+a.profile, "--projectId="+p.ID, "--env="+l.Env, "--path="+l.Path, "--", "/bin/bash", "--noprofile", "--norc", "-i")
}

// A native block only identifies a selection. Re-read before opening the
// interactive review. A stale selection must never fall back to row zero.
func reviewSelection(ctx context.Context, identity, id, accountPath string, demo bool) error {
	service := liveBackend(ctx)
	if demo {
		service = demoBackend()
	} else if os.Getenv("REX_BLOCK") == "" {
		return errors.New("Open the review from Rex.")
	}
	data := service(request{Op: "catalog"})
	if data.Error != "" {
		return errors.New(data.Error)
	}
	if !demo && (identity == "" || identity != data.Identity) {
		return errors.New("Login changed. Refresh accounts.")
	}
	m := newModel(accounts, service, demo)
	m.setData(data)
	m.filter()
	m.selectID(id)
	r := m.selected()
	if id == "" || r.ID != id || r.Path != accountPath || r.Pending || r.Blocked != "" || decision(r, time.Now()) == "Expired" || r.Type == "cockroachdb" && data.UnsupportedCockroach {
		return errors.New("Account unavailable. Refresh accounts.")
	}
	m.activate(true)
	if m.form == nil {
		return errors.New("Cannot review this account.")
	}
	m.reviewOnly = true
	_, err := tea.NewProgram(m).Run()
	return err
}
