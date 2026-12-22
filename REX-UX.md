# How Rex and Infisical work together

## Actions and panes

The plugin uses [custom Rex actions](https://www.superlogical.com/rex/docs/customize/actions) and [Lua layouts](https://www.superlogical.com/rex/docs/reference/lua). The picker runs in an ordinary terminal block. No external block renderer or long-running background service is required.

`pam.shortcuts()` loads Quick Connect and the switcher. It also registers a [one-shot mode](https://www.superlogical.com/rex/docs/customize/key-modes). The prefix defaults to Cmd+Shift+K. Change it if it conflicts with another binding.

## Browser runtime

Lua launches `bin/infisical-rex` directly. The full browser, floating popup, one-shot picker, standalone views, tab switcher and portable Secrets explorer use Bubble Tea. The native Mac picker consumes a Go-generated menu. One Go runtime owns profile discovery, HTTPS requests, local history, launch validation, client pairing and cleanup. It resolves the Rex session through the current block when `REX_SESSION` is missing.

[Native blocks](docs/guide.md#native-blocks-preview) are a separate opt-in integration tested on 1.1.0-preview.2. The plugin runtime handles drawing, search and navigation. A short-lived Go process receives a navigation object on stdin and returns a metadata snapshot. Browser selections feed a sibling inspector through ephemeral block caches. An eligible PAM selection opens the existing Bubble Tea review in a split. The review reloads the catalog before showing an account. The plugin delegates authentication and interactive sessions to the CLI.

The browser accepts search input during discovery and ignores launch keys while an operation is pending. Animation stops when the operation completes. Narrow terminals show compact details below the list. A pane at least 80 columns by 18 rows shows the side panel.

## Floating browser

The optional `infisical_pam_popup` action creates a focused layer in the window that owns the triggering block. A second invocation returns to the tracked popup in that window. On close, the Go browser can save navigation from Accounts, Requests or Favorites in Rex Lua memory. It uses the Rex session and a hash of the profile, organization caption and account identity scope. Typing during discovery takes precedence over the previous search. The cache holds up to 32 scopes and resets on config reload. Enter or a mouse action dismisses the popup only after a successful open or focus. The regular browser tab stays open after the same operation. Without a current pane the action falls back to Browse accounts.

Bubble Tea enables mouse tracking only while the Go browser is running. Mouse actions use the same selection, filtering and launch checks as keyboard input. Tests send terminal mouse reports into a private Rex session and check the focused block without targeting input at a specific pane.

## Quick Connect

An action invoked from a key or palette uses [rex.ui.pick](https://www.superlogical.com/rex/docs/customize/custom-ui) when available. Rows show account paths, types, suggested layouts, approval state and checks. The native picker omits unavailable accounts. The full browser shows disabled reasons and supports manual paths.

On older servers, the plugin floats a terminal over the originating pane. CLI launches always use this overlay. A failed or empty catalog, more than 2,000 items or an unsupported prompt also falls back to the overlay. Cancelling the native prompt ends the action. The overlay closes after opening a named tab. It never enters text into the originating shell.

PostgreSQL, MySQL, MS SQL, MongoDB, ClickHouse and Redis default to Proxy + Shell. Tab overrides the suggestion in the overlay. PostgreSQL, MySQL, Redis and MongoDB also offer an explicit client choice. The native picker shows that choice as another row. A new request always prompts in the proxy or access tab.

## Returning to a connection

Lua tracks up to 128 recent launches in memory. A match requires the same session, profile, account ID, path, mode and supplied connection options. Duration entered later in a prompt is outside this lookup. A new launch with Ctrl+N replaces the remembered entry and leaves the previous tab open. Use the switcher to reach earlier tabs.

Rex checks for a live process in each associated pane before focusing the access or proxy pane. A missing or finished pane triggers a new layout. Manual paths, unscoped actions and tabs opened before a config reload do not participate.

## Database handoff

Both panes start in a single horizontal layout, including when Rex creates a new session. The client helper finds the proxy alongside its own block, then follows that exact block ID even if focus moves. It starts the selected client only after finding one loopback listener owned by the Infisical child and rechecking the PID. The helper uses Rex terminal port metadata when available and falls back to a PID-scoped macOS `lsof` query if the call fails. A listener by itself does not confirm a grant or database readiness.

## Review and session dashboard

The Go browser first requests a lookup-only action, which cannot create a connection. If no matching pane exists, a review form collects duration and reason. Ctrl+N goes directly to review. The Go backend rechecks account identity, profile, access flags and duration cap against the latest catalog before handing approved inputs to the launcher. Approval-only reviews submit a session request to `POST /api/v1/pam/access-requests` with the revalidated account ID and duration in seconds. They never open a terminal. The CLI handles MFA during connection.

Requests reads the [PAM access request API](https://github.com/Infisical/infisical/blob/main/backend/src/ee/routes/v1/pam-routers/pam-access-request-router.ts) by folder and filters by requester, access type and visible account ID. The client treats the current catalog grant as authoritative. Decisions can still be visible after grants expire. No background service runs after closing the browser.

The [Infisical CLI 0.44.13 handlers](https://github.com/Infisical/cli/tree/v0.44.13/packages/pam/local) define the workspace handoffs. The CLI owns credential material. The workspace runner scopes configuration locations before invoking it. Database helpers recheck the proxy PID before sending an interrupt. Independent shells and remote sessions are never closed automatically by account match.

The full Sessions view lists local blocks and polls the active sessions API. It filters the API response by user ID before returning display fields to Go. Sessions are keyed by ID. Two sessions on the same account stay distinct. CLI process names cannot establish a remote session ID, so the dashboard shows the two sources separately. Reconnect resolves a remote account by ID and path, checks scope and starts a new review. Refresh results from an earlier view are ignored.

## Switcher

The switcher reads the layout of the current session and looks for terminal blocks labeled `PAM access` or `PAM proxy`. It uses the full block ID to focus the selected pane. Renaming a block can remove it from the switcher. Other panes with the same labels may also appear.

Process status comes from Rex. Prompt indicates the launcher is waiting for input. Running indicates an Infisical process. Finished indicates Rex retained a pane after exit. None proves that PAM access has been granted. The switcher can show a single loopback listener owned by the Infisical process on builds with the ports API. The plugin does not parse terminal output.

## Tested versions

| Capability | Rex build 2db882, API 7 | Rex 1.0.1, API 31 |
|---|---|---|
| Lua actions, terminal layouts and floating layers | Yes | Yes |
| Native picker API | Absent | Available |
| Terminal listener metadata | Absent | Available |
| Lua plugin declaration via rex.plugin | Absent | Absent |

Check the running server as well as the client. An updated app can remain connected to an older server. See the [server API](https://www.superlogical.com/rex/docs/reference/api) and [Rex changelog](https://www.superlogical.com/rex/changelog).

The test suite drives actual Rex terminals on temporary servers. It uses a simulated selection for the Mac picker and a fake CLI for access and shell injection. Real privileged connections and physical shortcut input require separate testing.
