package main

import (
	"slices"
	"time"
)

// No CLI invocations, file writes or network access in demo mode.
func demoBackend() backend {
	started := time.Now()
	rows := []row{
		{ID: "1", Path: "dev/bastion", Type: "ssh", Status: "Direct", Checks: "MFA", Star: true, Template: "Linux", Maximum: 3600, Description: "Development jump host"},
		{ID: "2", Path: "dev/cache", Type: "redis", Status: "Direct", Database: true, Modes: []string{"Connect", "Proxy + Shell", "Proxy + redis-cli", "Proxy"}},
		{ID: "3", Path: "staging/reports", Type: "postgres", Status: "Approval", Database: true, Checks: "Reason", NeedsReason: true, Maximum: 1800, Modes: []string{"Connect", "Proxy + Shell", "Proxy + psql", "Proxy"}},
		{ID: "4", Path: "staging/cluster", Type: "kubernetes", Status: "Pending", Pending: true, Blocked: "Waiting for approval."},
	}
	return func(req request) response {
		switch req.Op {
		case "catalog":
			time.Sleep(550 * time.Millisecond)
			return response{Profile: "demo", Caption: "sandbox / Demo", Rows: slices.Clone(rows)}
		case "panes":
			return response{Profile: "demo", Caption: "sandbox / Demo", Rows: []row{
				{ID: "demo", Path: "dev/bastion", Type: "PAM access", Status: "Prompt"},
				{ID: "session-3", AccountID: "3", Path: "staging/reports", Remote: true, Type: "postgres", Status: "Active", Started: started.Format(time.RFC3339), Expiry: started.Add(18 * time.Minute).Format(time.RFC3339)},
			}}
		case "reconnect":
			return response{Profile: "demo", Caption: "sandbox / Demo", Rows: []row{rows[2]}}
		case "star":
			for i := range rows {
				if rows[i].ID == req.ID {
					rows[i].Star = !rows[i].Star
					return response{Star: rows[i].Star}
				}
			}
		}
		return response{}
	}
}
