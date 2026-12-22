package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func fakeAPI(t *testing.T, fn transportFunc) *api {
	return &api{ctx: t.Context(), base: "https://example.test", user: "me", identity: "scope", profile: "dev", caption: "dev / Team", client: &http.Client{Transport: fn}}
}

func TestUpgradeState(t *testing.T) {
	fields := map[string]string{"Organization": "Team (org)"}
	token := "x." + base64.RawURLEncoding.EncodeToString([]byte(`{"organizationId":"org","userId":"u"}`)) + ".y"
	got, user, err := sessionIdentity("example.test", "démo", "org", fields, token)
	if err != nil || user != "u" || got != digest(`["example.test", "d\u00e9mo", "org", null, "u"]`) {
		t.Fatal(got, user, err)
	}
	if _, _, e := sessionIdentity("example.test", "dev", "wrong", fields, token); e == nil {
		t.Fatal("accepted different scope")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if v, e := toggleStar("dev", "1"); e != nil || !v.Star || filepath.Base(favoriteFile("dev", "1")) != digest("dev\x001") {
		t.Fatal(v, e)
	}
	if v, e := toggleStar("dev", "1"); e != nil || v.Star {
		t.Fatal(v, e)
	}
}

func TestConfigPlan(t *testing.T) {
	custom := "\npam.shortcuts(\"cmd+alt+j\")\n"
	for _, existing := range []string{"", oldLua + custom, managedLua + custom} {
		got, e := configPlan(existing)
		if e != nil || strings.Count(got, managedLua) != 1 || existing != "" && got != managedLua+custom {
			t.Fatal(got, e)
		}
		if again, e := configPlan(got); e != nil || again != got {
			t.Fatal(again, e)
		}
	}
	for _, existing := range []string{"rex.bind('cmd+shift+k', 'other')", "dofile('my/infisical.lua')", oldLua + "\n" + oldLua} {
		if _, e := configPlan(existing); e == nil {
			t.Fatal("accepted ambiguous config")
		}
	}
}

func TestSessionPages(t *testing.T) {
	a := fakeAPI(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("offset") == "0" {
			return reply(200, `{"totalCount":2,"sessions":[{"id":"a","userId":"other","status":"active","accountName":"private"}]}`), nil
		}
		return reply(200, `{"totalCount":2,"sessions":[{"id":"b","userId":"me","status":"active","accountName":"db","reason":"private"}]}`), nil
	})
	rows, e := a.list(true)
	b, _ := json.Marshal(rows)
	if e != nil || len(rows) != 1 || rows[0].ID != "b" || strings.Contains(string(b), "private") {
		t.Fatal(rows, e)
	}
	for _, body := range []string{`{"accounts":[],"totalCount":1}`, `{"totalCount":0}`, `{"accounts":[]}`} {
		a := fakeAPI(t, func(*http.Request) (*http.Response, error) { return reply(200, body), nil })
		if _, e := a.list(false); e == nil {
			t.Fatal("accepted partial response", body)
		}
	}
	for _, path := range []string{"-bad", "a/b", "bad\nname"} {
		if (accountDTO{Name: path, FolderName: "-x", CanLaunch: true}).display().Blocked == "" {
			t.Fatal(path)
		}
	}
}

func TestDecisionHistory(t *testing.T) {
	a := fakeAPI(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("folderId") != "f" {
			t.Fatal(r.URL)
		}
		return reply(200, `{"totalCount":3,"requests":[
   {"requesterId":"me","accessType":"session","status":"approved","grantStatus":"expired","createdAt":"02","requestData":{"requestData":{"accountId":"a"}}},
   {"requesterId":"me","accessType":"session","status":"pending","createdAt":"01","requestData":{"requestData":{"accountId":"a"}}},
   {"requesterId":"other","accessType":"session","status":"pending","createdAt":"03","requestData":{"requestData":{"accountId":"a"}}}]}`), nil
	})
	rows := []row{{ID: "a", FolderID: "f"}}
	if !a.history(rows) || rows[0].Decision != "Expired" {
		t.Fatal(rows)
	}
}

func TestReviewOnce(t *testing.T) {
	posts := 0
	a := fakeAPI(t, func(r *http.Request) (*http.Response, error) {
		if r.Method == "GET" {
			return reply(200, `{"totalCount":1,"accounts":[{"id":"a","folderName":"demo","name":"db","canLaunch":true,"accountType":"postgres","requireReason":true,"requiresApproval":true,"maxAccessDurationSeconds":900}]}`), nil
		}
		posts++
		raw, _ := io.ReadAll(r.Body)
		if r.GetBody != nil || r.URL.Path != "/api/v1/pam/access-requests" || !strings.Contains(string(raw), `"duration":"900s"`) {
			t.Fatal(r.URL)
		}
		return nil, errors.New("private transport failure")
	})
	q := request{Op: "request", Profile: a.profile, Identity: a.identity, Caption: a.caption, ID: "a", Path: "demo/db", Type: "postgres", Checks: "Reason", Status: "Approval", Maximum: 900, Reason: "testing", Seconds: 900}
	for _, change := range []func(*request){func(q *request) { q.Identity = "elsewhere" }, func(q *request) { q.Reason = " " }, func(q *request) { q.Maximum = 0 }, func(q *request) { q.Seconds++ }, func(q *request) { q.Path = "demo/other" }} {
		bad := q
		change(&bad)
		if a.review(bad) == nil || posts != 0 {
			t.Fatal(bad)
		}
	}
	if e := a.review(q); e != unconfirmed || posts != 1 {
		t.Fatal(e, posts)
	}
	for _, code := range []int{301, 401, 403, 429, 500} {
		a := fakeAPI(t, func(*http.Request) (*http.Response, error) { return reply(code, "private"), nil })
		if _, e := a.list(false); e == nil || strings.Contains(e.Error(), "private") {
			t.Fatal(e)
		}
	}
}

func TestClientScope(t *testing.T) {
	var ports portReport
	json.Unmarshal([]byte(`{"ports":[{"pid":42,"address":"127.0.0.1","port":1001}]}`), &ports)
	if ports.endpoint(42) != "127.0.0.1:1001" || ports.endpoint(43) != "" {
		t.Fatal(ports)
	}
	ports.Ports = append(ports.Ports, ports.Ports[0])
	if ports.endpoint(42) != "" {
		t.Fatal("ambiguous endpoint")
	}
	var p process
	json.Unmarshal([]byte(`{"child":{"name":"infisical","pid":42},"last_exit":{"exit_code":0}}`), &p)
	if p.proxyPID() != 0 {
		t.Fatal("finished proxy")
	}
	if localListener("p42\nn[::1]:1255", 42) != "[::1]:1255" || localListener("p42\nn*:1255", 42) != "" || localListener("p41\nn127.0.0.1:1234", 42) != "" {
		t.Fatal("legacy port")
	}
	t.Setenv("PGPASSWORD", "private")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "private")
	for _, tool := range []string{"aws", "gcloud", "kubectl", "k9s"} {
		c, e := scopedConfig(tool, "demo/test", t.TempDir())
		if e != nil || !slices.Contains(c.env, c.file) || strings.Contains(strings.Join(c.env, " "), "=private") {
			t.Fatal(tool, e)
		}
	}
	if strings.Contains(strings.Join(clientEnv(true), " "), "=private") {
		t.Fatal("credential inherited")
	}
	for _, client := range clients {
		s := strings.Join(clientArgs(client, "127.0.0.1:1155"), " ")
		if !strings.Contains(s, "127.0.0.1") || !strings.Contains(s, "1155") {
			t.Fatal(s)
		}
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "infisical-rdp-1.rdp")
	data := "full address:s:127.0.0.1:1234\r\nusername:s:user\r\nauthentication level:i:0\r\n"
	for _, extra := range []string{"", "redirectdrives:i:1\n"} {
		if err := os.WriteFile(file, []byte(data+extra), 0600); err != nil {
			t.Fatal(err)
		}
		if (rdpFile(dir, "127.0.0.1:1234", time.Time{}) == file) != (extra == "") {
			t.Fatal("rdp file validation")
		}
	}
}

func TestSecretMetadata(t *testing.T) {
	a := fakeAPI(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" {
			t.Fatal(r.Method)
		}
		switch r.URL.Path {
		case "/api/v1/projects/proj":
			return reply(200, `{"project":{"id":"proj","name":"Demo","environments":[{"slug":"dev"}]}}`), nil
		case "/api/v2/folders":
			return reply(200, `{"folders":[{"name":"child"},{"name":".."}]}`), nil
		case "/api/v4/secrets":
			q := r.URL.Query()
			for k, v := range map[string]string{"viewSecretValue": "false", "expandSecretReferences": "false", "includePersonalOverrides": "false", "includeImports": "true", "secretPath": "/a b", "environment": "dev", "recursive": "false"} {
				if q.Get(k) != v {
					t.Fatal(q)
				}
			}
			return reply(200, `{"secrets":[{"secretKey":"URL","secretValue":"private","secretComment":"private"}],"imports":[{"environment":"dev","secretPath":"/defaults","secrets":[{"secretKey":"URL","secretValue":"private"}]}]}`), nil
		}
		t.Fatal(r.URL)
		return nil, nil
	})
	l := location{Product: "secrets", Env: "dev", Project: "proj", Path: "/a b"}
	var s snapshot
	if e := l.secretView(a, &s); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), "private") || len(s.Items) != 3 || s.Items[0].ID != "/a b/child" || s.Items[1].State != "Local" || !strings.Contains(s.Items[1].Detail, "overrides") {
		t.Fatal(string(raw))
	}
}

func TestSecretNavigation(t *testing.T) {
	m := &secretsModel{ctx: t.Context(), width: 80, height: 24}
	m.Product = "secrets"
	m.Demo = true
	m.Update(m.Init()())
	for _, name := range []string{"Checkout", "dev", "services"} {
		if m.items[0].Name != name {
			t.Fatal(m.items)
		}
		m.Update(m.enter()())
	}
	if m.Path != "/services" || !strings.Contains(m.items[0].State, "#2") {
		t.Fatal(m.items)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.Update(cmd())
	if m.Compare != "prod" || m.items[0].State != "Source differs" || !strings.Contains(m.View().Content, "dev only") {
		t.Fatal(m.items)
	}
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	if cmd != nil {
		t.Fatal("demo shell")
	}
	for _, p := range []string{"../a", "/a/../b", "/a\n"} {
		if (location{Path: p}).valid() {
			t.Fatal(p)
		}
	}
}
