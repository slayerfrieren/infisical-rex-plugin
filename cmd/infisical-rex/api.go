package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The CLI owns authentication. Never forward its output, tokens, raw API
// bodies or transport errors to a terminal, Rex action or log.
type api struct {
	ctx                        context.Context
	client                     *http.Client
	base, token, user          string
	profile, caption, identity string
}

func cli(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "infisical", append(args, "--silent", "--log-format=plain")...).Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("Install the Infisical CLI on the Rex host.")
	}
	if err != nil {
		return "", errors.New("Check your Infisical profile and run infisical login.")
	}
	return strings.TrimSpace(string(b)), nil
}

var jwtFormat = regexp.MustCompile(`^[A-Za-z0-9_-]+\.([A-Za-z0-9_-]+)\.[A-Za-z0-9_-]+$`)

func login(ctx context.Context, q request) (*api, error) {
	var scope []string
	if q.Profile != "" {
		scope = append(scope, "--profile="+q.Profile)
	}
	if q.Org != "" {
		scope = append(scope, "--org="+q.Org)
	}
	info, err := cli(ctx, append([]string{"profile", "current"}, scope...)...)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{}
	for _, line := range strings.Split(info, "\n") {
		if k, v, ok := strings.Cut(line, ": "); ok {
			fields[k] = strings.TrimSpace(v)
		}
	}
	domain, err := url.Parse(fields["Domain"])
	if err != nil || domain.Scheme != "https" || domain.Hostname() == "" || domain.User != nil || domain.RawQuery != "" || domain.Fragment != "" || (strings.TrimRight(domain.Path, "/") != "" && strings.TrimRight(domain.Path, "/") != "/api") {
		return nil, errors.New("Listing requires an HTTPS Infisical profile.")
	}
	profile := fields["Profile"]
	if profile == "" || printable(profile) != profile || q.Profile != "" && profile != q.Profile {
		return nil, errors.New("Profile unavailable. Check infisical profile list or sign in.")
	}
	if q.Profile == "" {
		scope = append(scope, "--profile="+profile)
	}
	token, err := cli(ctx, append([]string{"user", "get", "token", "--plain"}, scope...)...)
	if err != nil {
		return nil, err
	}
	identity, user, err := sessionIdentity(domain.Host, profile, q.Org, fields, token)
	if err != nil {
		return nil, err
	}
	org := fields["Sub-organization"]
	if org == "" {
		org = fields["Organization"]
	}
	if i := strings.LastIndex(org, " ("); i >= 0 {
		org = org[:i]
	}
	client := &http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{DisableKeepAlives: false, IdleConnTimeout: 15 * time.Second, TLSHandshakeTimeout: 10 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &api{ctx: ctx, client: client, base: "https://" + domain.Host, token: token, user: user, profile: profile, caption: printable(profile + " / " + org), identity: identity}, nil
}

// Claims are a consistency check only. The server authenticates every request.
// Preserve the Python json.dumps separators and nulls used by recent.json.
func sessionIdentity(host, profile, org string, fields map[string]string, token string) (string, string, error) {
	bad := errors.New("Sign in with an Infisical user profile.")
	match := jwtFormat.FindStringSubmatch(token)
	if match == nil {
		return "", "", bad
	}
	payload, err := base64.RawURLEncoding.DecodeString(match[1])
	var c struct {
		OrganizationID, SubOrganizationID *string
		UserID                            string
	}
	if err != nil || json.Unmarshal(payload, &c) != nil || c.UserID == "" {
		return "", "", bad
	}
	for label, id := range map[string]*string{"Organization": c.OrganizationID, "Sub-organization": c.SubOrganizationID} {
		name := fields[label]
		if label == "Organization" && org != "" {
			if id == nil || *id != org || name != org && !strings.HasSuffix(name, "("+org+")") {
				return "", "", errors.New("Organization mismatch. Enter the organization ID or use its profile.")
			}
		} else if name != "" && (id == nil || !strings.HasSuffix(name, "("+*id+")")) {
			return "", "", errors.New("Profile and session scopes differ. Check infisical profile current.")
		}
	}
	var parts []string
	for _, v := range []any{host, profile, c.OrganizationID, c.SubOrganizationID, c.UserID} {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		var escaped strings.Builder
		for _, r := range strings.TrimSpace(b.String()) {
			switch {
			case r < 127:
				escaped.WriteRune(r)
			case r <= 65535:
				fmt.Fprintf(&escaped, "\\u%04x", r)
			default:
				r -= 0x10000
				fmt.Fprintf(&escaped, "\\u%04x\\u%04x", 0xd800+r/1024, 0xdc00+r%1024)
			}
		}
		parts = append(parts, escaped.String())
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte("["+strings.Join(parts, ", ")+"]"))), c.UserID, nil
}

var unconfirmed = errors.New("Submission unconfirmed. Refresh Requests before retrying.")

func (a *api) call(path string, body []byte, out any) error {
	return a.exchange("/api/v1/pam/"+path, body, out)
}

func (a *api) exchange(path string, body []byte, out any) error {
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(a.ctx, method, a.base+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("Check the Infisical profile URL.")
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.GetBody = nil
	}
	resp, err := a.client.Do(req)
	if err != nil {
		if body != nil {
			return unconfirmed
		}
		var cert *tls.CertificateVerificationError
		if errors.As(err, &cert) {
			return errors.New("TLS verification failed. Check your profile and trusted CA.")
		}
		return errors.New("Cannot reach Infisical. Check your network, VPN and profile domain.")
	}
	defer resp.Body.Close()
	code := resp.StatusCode
	if code == 401 {
		return errors.New("Session expired. Sign in again and refresh.")
	}
	if body != nil {
		switch code {
		case 400, 403, 409, 422:
			return errors.New("Request refused. Check Requests, policy, reason and duration.")
		case 200, 201:
		default:
			return unconfirmed
		}
	} else if code != 200 {
		switch {
		case code == 403:
			return errors.New("Listing denied. Check your profile and organization.")
		case code == 429:
			return errors.New("Rate limit reached. Wait before refreshing.")
		case code >= 500:
			return errors.New("Infisical unavailable. Try Ctrl+R later.")
		}
		return fmt.Errorf("List unavailable (HTTP %d).", code)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil || json.Unmarshal(b, out) != nil {
		if body != nil {
			return unconfirmed
		}
		return errors.New("Unexpected Infisical response. Check the server version.")
	}
	return nil
}

type accountDTO struct {
	ID, FolderID, FolderName, Name, AccountType, DisabledReason, AccessStatus    string
	Description, TemplateName, GrantExpiresAt                                    string
	CanLaunch, RequiresApproval, RequireReason, RequireMFA, RequireDevicePosture bool
	MaxAccessDurationSeconds                                                     int
}

func (v accountDTO) display() row {
	path := v.FolderName + "/" + v.Name
	blocked := printable(v.DisabledReason)
	if !v.CanLaunch && blocked == "" {
		blocked = "This account is visible but you do not have launch permission."
	}
	if v.FolderName == "" || v.Name == "" || strings.Contains(v.Name, "/") || strings.HasPrefix(path, "-") || printable(path) != path {
		blocked = "No usable folder/account path. Check this account in Infisical."
	}
	status := "Direct"
	switch {
	case blocked != "":
		status = "Unavailable"
	case v.AccessStatus == "pending":
		status = "Pending"
	case v.AccessStatus == "granted":
		status = "Granted"
	case v.RequiresApproval:
		status = "Approval"
	}
	var checks []string
	if v.RequireReason {
		checks = append(checks, "Reason")
	}
	if v.RequireMFA {
		checks = append(checks, "MFA")
	}
	if v.RequireDevicePosture {
		checks = append(checks, "Device check")
	}
	return row{ID: v.ID, FolderID: v.FolderID, Path: printable(path), Type: printable(v.AccountType), Status: status, Blocked: blocked, Pending: v.AccessStatus == "pending", NeedsReason: v.RequireReason, Checks: strings.Join(checks, ", "), Description: printable(v.Description), Template: printable(v.TemplateName), Maximum: v.MaxAccessDurationSeconds, Expiry: printable(v.GrantExpiresAt)}
}

type sessionDTO struct{ ID, UserID, Status, FolderName, AccountName, AccountID, AccountType, ExpiresAt, StartedAt string }
type decisionDTO struct {
	RequesterID, AccessType, Status, GrantStatus, CreatedAt string
	RequestData                                             struct{ RequestData struct{ AccountID string } }
}
type apiPage struct {
	TotalCount *int
	Accounts   []accountDTO
	Sessions   []sessionDTO
	Requests   []decisionDTO
}

func (a *api) list(remote bool) ([]row, error) {
	endpoint := "accounts/accessible?"
	if remote {
		endpoint = "sessions?status=active&"
	}
	seen := map[string]bool{}
	rows := map[string]row{}
	for offset := 0; ; {
		var p apiPage
		if err := a.call(fmt.Sprintf("%slimit=100&offset=%d", endpoint, offset), nil, &p); err != nil {
			return nil, err
		}
		before := len(seen)
		if remote {
			for _, v := range p.Sessions {
				if v.ID == "" {
					continue
				}
				seen[v.ID] = true
				if v.UserID != a.user || v.Status != "active" || a.user == "" {
					continue
				}
				rows[v.ID] = row{ID: v.ID, AccountID: v.AccountID, Remote: true, Path: printable(strings.Trim(v.FolderName+"/"+v.AccountName, "/")), Type: printable(v.AccountType), Status: "Active", Expiry: printable(v.ExpiresAt), Started: printable(v.StartedAt)}
			}
			offset += len(p.Sessions)
		} else {
			for _, v := range p.Accounts {
				if v.ID != "" {
					seen[v.ID] = true
					rows[v.ID] = v.display()
				}
			}
			offset += len(p.Accounts)
		}
		if p.TotalCount == nil || remote && p.Sessions == nil || !remote && p.Accounts == nil {
			return nil, errors.New("Incomplete PAM response. Refresh to retry.")
		}
		if offset >= *p.TotalCount {
			break
		}
		if len(seen) == before {
			return nil, errors.New("List changed while loading. Refresh to retry.")
		}
	}
	result := make([]row, 0, len(rows))
	for _, r := range rows {
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool {
		x, y := result[i], result[j]
		if remote && x.Expiry != y.Expiry {
			return y.Expiry == "" || x.Expiry != "" && x.Expiry < y.Expiry
		}
		if x.Path == y.Path {
			return x.ID < y.ID
		}
		return strings.ToLower(x.Path) < strings.ToLower(y.Path)
	})
	return result, nil
}

func (a *api) history(rows []row) bool {
	folders := map[string]bool{}
	index := map[string]*row{}
	for i, r := range rows {
		if r.FolderID != "" {
			folders[r.FolderID] = true
			index[r.ID] = &rows[i]
		}
	}
	var ids []string
	for id := range folders {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	budget, complete := 20, true
	for _, id := range ids {
		for offset := 0; ; {
			if budget == 0 {
				return false
			}
			budget--
			var p apiPage
			if a.call(fmt.Sprintf("access-requests?folderId=%s&limit=100&offset=%d", url.QueryEscape(id), offset), nil, &p) != nil || p.TotalCount == nil || p.Requests == nil {
				complete = false
				break
			}
			for _, v := range p.Requests {
				r := index[v.RequestData.RequestData.AccountID]
				if r == nil || r.FolderID != id || v.RequesterID != a.user || v.AccessType != "session" || v.CreatedAt <= r.RequestedAt {
					continue
				}
				state := map[string]string{"pending": "Pending", "open": "Pending", "approved": "Approved", "rejected": "Denied", "denied": "Denied", "cancelled": "Cancelled", "expired": "Expired"}[v.Status]
				if v.GrantStatus == "expired" {
					state = "Expired"
				} else if v.GrantStatus == "revoked" {
					state = "Revoked"
				}
				r.Decision, r.RequestedAt = state, printable(v.CreatedAt)
			}
			offset += len(p.Requests)
			if offset >= *p.TotalCount {
				break
			}
			if len(p.Requests) == 0 {
				complete = false
				break
			}
		}
	}
	return complete
}

func (a *api) submit(q request) error {
	b, _ := json.Marshal(map[string]string{"accountId": q.ID, "duration": fmt.Sprintf("%ds", q.Seconds), "reason": strings.TrimSpace(q.Reason), "accessType": "session"})
	var out struct{ Request struct{ ID string } }
	if err := a.call("access-requests", b, &out); err != nil {
		return err
	}
	if out.Request.ID == "" {
		return unconfirmed
	}
	return nil
}
