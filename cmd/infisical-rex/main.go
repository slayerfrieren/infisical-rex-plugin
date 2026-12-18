// The browser owns terminal rendering and input. The existing plugin owns
// account discovery, favorites, Rex actions and all authentication.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
)

type row struct {
	Pane, Decision, RequestedAt                                                      string
	PID, Active                                                                      int
	Managed                                                                          bool
	ID, Path, Type, Status, Checks, Template, Description, Expiry, Blocked, Endpoint string
	Maximum                                                                          int
	AccountID, Started                                                               string
	Remote, NeedsReason                                                              bool
	Pending, Star, Database                                                          bool
	Modes                                                                            []string
}

type browserState struct {
	Types                         []string
	Recent                        bool
	Page                          page
	ID, Query, Kind, Folder, Mode string
}

type request struct {
	Identity  string        `json:"identity,omitempty"`
	Org       string        `json:"org,omitempty"`
	Target    string        `json:"target,omitempty"`
	History   bool          `json:"history,omitempty"`
	Activity  bool          `json:"activity,omitempty"`
	PID       int           `json:"pid,omitempty"`
	Seconds   int64         `json:"seconds,omitempty"`
	Status    string        `json:"status,omitempty"`
	Checks    string        `json:"checks,omitempty"`
	Maximum   int           `json:"maximum,omitempty"`
	Caption   string        `json:"caption,omitempty"`
	State     *browserState `json:"state,omitempty"`
	Restore   bool          `json:"restore,omitempty"`
	Dashboard bool          `json:"dashboard,omitempty"`
	Duration  string        `json:"duration,omitempty"`
	Reason    string        `json:"reason,omitempty"`
	Op        string        `json:"op"`
	Profile   string        `json:"profile,omitempty"`
	Session   string        `json:"session,omitempty"`
	ID        string        `json:"id,omitempty"`
	Path      string        `json:"path,omitempty"`
	Type      string        `json:"type,omitempty"`
	Mode      string        `json:"mode,omitempty"`
	Fresh     bool          `json:"fresh,omitempty"`
}

type response struct {
	UnsupportedCockroach             bool
	Installed                        []string
	Active                           []row
	Identity, Pane                   string
	State                            *browserState
	Warning                          string
	Profile, Caption, Session, Error string
	Rows                             []row
	Reused, Star                     bool
}

type result struct {
	req  request
	data response
}

type backend func(request) response

func bridge(ctx context.Context, file string) backend {
	return func(req request) response {
		deadline, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		if req.Op == "focus" {
			return focusPane(deadline, req)
		}
		input, _ := json.Marshal(req)
		cmd := exec.CommandContext(deadline, "python3", "-I", "-B", file, "--bridge")
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.Output()
		var data response
		if deadline.Err() != nil {
			return response{Error: "Operation timed out. Check Requests and Rex before retrying."}
		}
		if err != nil || json.Unmarshal(out, &data) != nil {
			return response{Error: "Operation failed. Check Rex before retrying."}
		}
		return data
	}
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("start the browser from Rex or use --demo")
	}
	view, ok := views[os.Args[1]]
	if !ok {
		return fmt.Errorf("unknown view")
	}
	file, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := bridge(ctx, filepath.Join(filepath.Dir(file), "..", "browser.py"))
	demo := os.Args[1] == "--demo"
	if demo {
		service = demoBackend()
	} else {
		if os.Getenv("REX_BLOCK") == "" {
			return fmt.Errorf("open this view in Rex")
		}
		defer fmt.Print(status("clear"))
	}
	browser := newModel(view, service, demo)
	browser.readHistory()
	browser.popup = os.Args[1] == "--popup"
	_, err = tea.NewProgram(browser).Run()
	if err == nil && browser.popup && !demo {
		if state := browser.snapshot(); state != nil {
			service(*state)
		}
	}
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
