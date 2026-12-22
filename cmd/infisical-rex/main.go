package main

import (
	"context"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
)

type row struct {
	FolderID                                                                         string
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

var version = "dev"

func run() error {
	args := os.Args[1:]
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if len(args) == 0 {
		return fmt.Errorf("start from Rex or use --demo")
	}
	switch args[0] {
	case "--install":
		if len(args) == 1 || len(args) == 2 && args[1] == "--configure" {
			return install(len(args) == 2)
		}
	case "--version":
		fmt.Println("infisical-rex", version)
		return nil
	case "--native":
		return nativeSnapshot(ctx)
	case "--secrets", "--demo-secrets":
		return secretsBrowser(ctx, args[0] == "--demo-secrets")
	case "--scoped-shell":
		if len(args) == 6 {
			return selectedShell(ctx, location{Identity: args[1], Project: args[2], Env: args[3], Path: args[4], Label: args[5]})
		}
	case "--review", "--demo-review":
		if len(args) == 4 {
			return reviewSelection(ctx, args[1], args[2], args[3], args[0] == "--demo-review")
		}
	case "--menu":
		ctx, timeout := context.WithTimeout(ctx, 12*time.Second)
		defer timeout()
		return menu(ctx)
	case "--environment":
		return environmentShell()
	case "--access":
		if len(args) >= 3 {
			return access(ctx, args[1], args[2], args[3:])
		}
	case "--client":
		if len(args) == 2 {
			return databaseClient(ctx, args[1])
		}
	}
	if len(args) != 1 {
		return fmt.Errorf("unexpected arguments")
	}
	view, ok := views[args[0]]
	if !ok {
		return fmt.Errorf("unknown view")
	}
	service := liveBackend(ctx)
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
	_, err := tea.NewProgram(browser).Run()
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
