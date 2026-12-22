package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
}

// The isolated Rex tests launch a go test -c binary. Production builds
// never include this entry point or the synthetic transport.
func TestMain(m *testing.M) {
	if os.Getenv("REX_TEST_FIXTURE") != "1" {
		os.Exit(m.Run())
	}
	openAPI = func(ctx context.Context, q request) (*api, error) {
		client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/api/v1/projects":
				return reply(200, `{"projects":[{"id":"demo","name":"Checkout","type":"secret-manager"}]}`), nil
			case "/api/v1/projects/demo":
				return reply(200, `{"project":{"id":"demo","name":"Checkout","environments":[{"slug":"dev"},{"slug":"prod"}]}}`), nil
			case "/api/v2/folders":
				return reply(200, `{"folders":[]}`), nil
			case "/api/v4/secrets":
				return reply(200, `{"secrets":[{"secretKey":"CACHE_URL","secretValue":"must-stay-hidden"}]}`), nil
			}
			if r.URL.Path == "/api/v1/pam/sessions" {
				return reply(200, `{"sessions":[],"totalCount":0}`), nil
			}
			if r.URL.Path != "/api/v1/pam/accounts/accessible" {
				return reply(403, ""), nil
			}
			return reply(200, `{"totalCount":3,"accounts":[
    {"id":"a","folderName":"demo","name":"bastion","canLaunch":true,"accountType":"ssh","templateName":"Linux","requireMfa":true},
    {"id":"b","folderName":"demo","name":"db","canLaunch":true,"accountType":"postgres","templateName":"PostgreSQL","maxAccessDurationSeconds":1800,"requireReason":true},
    {"id":"c","folderName":"demo","name":"locked","accountType":"mysql","accessStatus":"pending"}]}`), nil
		})}
		return &api{ctx: ctx, client: client, base: "https://example.test", profile: "sandbox", caption: "sandbox / Testing", user: "me", identity: "fixture"}, nil
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
