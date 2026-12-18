# Infisical for Rex

Search Infisical PAM accounts, start connections and switch between them without leaving [Rex](https://www.superlogical.com/rex). The plugin combines Rex palette actions and floating panes with a keyboard-driven terminal browser. It also includes a separate environment shell for linked Infisical projects.

Community project for macOS. Requires Rex, the [Infisical CLI](https://infisical.com/docs/cli/reference), Python 3.9+ with curses and Bash. No Python packages to install. Build the optional Go browser with Go 1.26 or newer.

```text
 ∞ Infisical  PAM                                           sandbox / Demo
 ← [Accounts]  Sessions  Requests  Favorites →

 Search  postgres▏  2 / 5
 Matched type · postgres
 ACCOUNT                   TYPE             ACCESS       │ DETAILS
 › ★ staging/reports       ▤ PostgreSQL     Direct       │ staging/reports
   production/analytics    ▤ PostgreSQL     Approval     │ ▤ PostgreSQL  Reporting
                                                         │
                                                         │ Access   Direct
                                                         │ Checks   MFA

 Enter   Connect
 Tab Mode  ? Help  Esc Back  ^F Star  ^N New  ^T Type  ^G Folder  ^R Refresh
```

## Try the Go browser offline

From a checkout, run `go run ./cmd/infisical-rex --demo`. The first build downloads Go dependencies. The demo uses fictional accounts and in-memory favorites. It works without Rex or an Infisical login and never opens a connection.

## Install

Clone on the host running your Rex server. Review the code before loading it. The plugin runs with your user's permissions.

```sh
git clone https://github.com/slayerfrieren/infisical-rex-plugin.git ~/infisical-rex-plugin
infisical profile current
infisical pam access --help
```

To use the Bubble Tea browser in Rex, build it in the checkout on the Rex host.

```sh
cd ~/infisical-rex-plugin
go build -trimpath -o bin/infisical-rex ./cmd/infisical-rex
```

Rebuild after updating the checkout and run `rex config check && rex config reload` to refresh the Lua actions. New browser panes use this binary when present. Move it out of `bin/` to return to curses. Python still handles the catalog, the one-shot picker and connection helpers.

If necessary, sign in with `infisical login`. Confirm your profile and organization. PAM starts in your home directory, so a profile binding in another directory will not follow you.

Add these lines once to `~/.config/rex/init.lua` or your custom Rex config.

```lua
local pam = dofile(os.getenv("HOME") .. "/infisical-rex-plugin/infisical.lua")
pam.shortcuts("cmd+shift+k")
```

Run `rex config check && rex config reload`. Verify the actions with `rex actions | grep infisical`. To change the prefix, edit the shortcut string. Omit the second line for basic palette actions only.

## Open a focused popup

To open the browser directly over the current Rex pane, replace the `pam.shortcuts` line above with these two lines and reload the config.

```lua
pam.shortcuts("cmd+alt+k")
rex.bind("cmd+shift+k", "infisical_pam_popup")
```

Press **⌘⇧K** and start typing. The popup closes after opening a connection or focusing a session. **Esc** clears search and filters before dismissing the popup. **⌘⌥K**, then **B** still opens a persistent browser tab. The palette action is **Infisical PAM · Floating browser**.

## Keyboard shortcuts

For the default setup, press **⌘⇧K**, release it, then press one letter. With the popup setup, use **⌘⌥K** for these shortcuts. Esc cancels. Each shortcut leaves the mode automatically. All six actions are also searchable under **Infisical** in the Rex palette when shortcuts are enabled.

| Key | Action | Behavior |
|---|---|---|
| A | Quick Connect | Search in a native picker or floating browser. SSH opens in a terminal. Common databases get a proxy and shell side by side. |
| B | Browse accounts | Keep a searchable list in its own tab and open connections in other tabs. |
| S | Switch tabs | Focus a PAM terminal in this Rex session, including prompts and finished tabs. |
| R | My pending requests | Read-only list of visible accounts with a pending session request. Ctrl+R refreshes. |
| F | Favorites | Browse accounts starred with Ctrl+F in the active profile. |
| E | Environment shell | Choose a linked project directory, environment and folder. Type `open` to start Bash with the selected secrets. |

### Go browser

Open the floating browser or Browse accounts. Use **←** and **→** to switch between Accounts, Sessions, Requests and Favorites. Each view remembers its own search, filters, selection and mode while the browser stays open. Browse accounts focuses its existing live tab. The popup refocuses the layer in the current window and restores the last account view after reopening.

Start typing while the catalog loads. Search checks the account path, type, access status, template and description. The line below Search explains matches outside the selected account’s path. Requests counts only pending accounts and Favorites counts only starred accounts.

The Go browser uses your Rex theme’s ANSI palette. A small arrow and bold text mark the selected account. Wide tables show folders separately and the Details panel shows the full path. In smaller panes, the table shortens the folder first to keep account names readable.

Rex displays bundled resource logos in the Type column, Details and access review. The [resource marks](cmd/infisical-rex/icons/README.md) retain their own colors and load offline. Terminals without Kitty graphics use text symbols beside the same resource names.

During loading, a Lissajous curve traces the infinity mark in Infisical Volt (`#E6F256`). The small header symbol and the text fallback on terminals without Kitty graphics use your theme’s yellow.

- Click a view or a row. The scroll wheel moves the selection. Inspect the details, then click **[Open]** to connect or **[Focus]** to switch to an existing pane. Selecting a row alone never launches a connection.
- Click **Tab Mode** to change how an account opens. The other visible footer shortcuts are clickable too. **[x]** closes the browser or dismisses help.
- **Ctrl+T** cycles resource types. **Ctrl+G** cycles folders in account views. Combine both with search. Esc clears the query, then filters.
- **?** shows shortcuts. Set `INFISICAL_REX_REDUCED_MOTION=1` in the Rex host environment for a static Infisical mark and no spinner or view transitions.
- **Ctrl+R** fetches a fresh snapshot and clears filters. A live process alone does not establish an active grant.

### Sessions and approvals

**Sessions** combines two sources. Choose **Focus** on a local Rex pane to return to it. For an active Infisical session, the dashboard shows the remaining time from the server expiry. **Reconnect** checks the account and starts a fresh review. It leaves the original session alone. A database reconnect suggests Proxy + Shell. Only the signed-in user's active sessions visible to that user appear. If listing is unavailable, local panes still work.

The Sessions and read-only Requests views refresh every 30 seconds while open. Requests shows accounts with pending approval. Use Accounts to check for a grant. Expiring account grants and session countdowns are separate. Switch tabs (**S**) is local only.

### Connecting

Try **B** and type part of a path, type, template or access status. For example, `postgres approval` filters for PostgreSQL accounts requiring approval. Move with the arrow keys or Page Up and Page Down. Widen the pane for account details.

| Key | Action |
|---|---|
| Enter | Return to a matching open tab or start a connection |
| Ctrl+N | Start a separate connection from Browse, Favorites or floating Quick Connect |
| Tab | Cycle Connect, Proxy + Shell, a supported database client and Proxy |
| Ctrl+F | Star or unstar a selected account |
| Ctrl+R | Reload the current view |
| Ctrl+P | Toggle manual path entry, including when account discovery fails |
| Ctrl+U | Clear input |
| Esc | Clear the search, leave manual entry or close the browser |

Quick Connect, Browse and Favorites remember the most recently opened tab for each profile, account and mode in this Rex session. Enter can return you to an unfinished prompt. Use **Ctrl+N** for a different duration or a second session. Manual paths always open a new tab. Reloading the Rex config clears this memory.

In the Go browser, choose an account and press Enter to reuse a matching connection or open **Review access**. The default duration is one hour or the account limit if shorter. Click a preset, or choose Edit for a custom duration such as `1h15m`. Use Tab or Shift+Tab to move between duration, audit reason and confirmation. In the reason field, Enter moves to confirmation. Press Enter again to submit, or click Connect or Request access. Esc cancels the review.

The browser checks the selected account and policy again before launch. Infisical handles authentication, approvals and MFA through the interactive CLI. Keep the connection tab open for any prompts. Quick Connect, manual paths and the curses fallback keep the original in-tab prompts.

The **Connect**, **Start SSH proxy** and **Proxy + Shell** palette actions open a picker inside the connection tab. For a proxy, wait for the CLI's instructions and use your own client. The right-hand shell is independent. Closing it does not stop the proxy. Stop the proxy explicitly when finished.

### Database clients

In **B**, select a PostgreSQL, Redis or MongoDB account and press **Tab** twice from Connect. Check for **Proxy + psql**, **Proxy + redis-cli** or **Proxy + mongosh**, then press **Enter**. In native Quick Connect, select the row with the client in its subtitle. The default database choice remains Proxy + Shell.

Install the client on the Rex host. Complete the prompts in the left pane. The right pane waits up to ten minutes for the local listener and then starts the client. Ctrl+C in the right pane cancels the wait. End the proxy separately in the left pane when done.

The PostgreSQL shortcut opens the `postgres` database. Use Proxy + Shell if you need a different initial database, custom flags or another client. If the client fails, check the proxy pane before starting another request.

### Environment shell

Use a trusted directory linked by `.infisical.yaml` or `.infisical.json`. This flow uses the project's CLI context. It defaults to `dev` and `/`. The shell and its children receive the selected secrets. Avoid printing the environment. Exit the shell and stop any background processes when finished.

### Optional saved actions

In addition to local stars, you can declare named palette actions in your private Rex config. Add these after the import and reload.

```lua
pam.favorite("bastion", "Dev bastion", {
  path = "servers/dev-bastion", duration = "30m",
})
pam.favorite("reporting", "Reporting database", {
  path = "databases/reporting", profile = "sandbox", org = "example",
  workspace = true, port = 15432,
})
```

Use a unique lowercase identifier with digits or underscores. The IDs `accounts`, `favorites`, `requests`, `popup`, `proxy` and `workspace` are reserved. Use `target` for a multi-host account, `proxy = true` for one proxy pane or `workspace = true` for a proxy and shell. Omit `port` for automatic assignment.

### From a Rex terminal

```sh
rex do -b "$REX_BLOCK" infisical_pam_accounts
rex do -b "$REX_BLOCK" infisical_pam path=servers/dev-bastion duration=30m
rex do -b "$REX_BLOCK" infisical_pam path=databases/reporting workspace=true
rex do -b "$REX_BLOCK" infisical_pam path=databases/reporting client=psql
```

## Compatibility and privacy

The browser uses the CLI's signed-in user token in memory for the paginated `GET /api/v1/pam/accounts/accessible` endpoint. Listing needs an HTTPS profile and a compatible Infisical deployment. The CLI handles the connection. Stars use empty files named by a hash of the profile and account ID in `$XDG_CONFIG_HOME/infisical-rex/favorites` (default `~/.config/infisical-rex/favorites`).

Use a private Rex session. Account metadata and terminal content may be visible to connected clients. See [Security](SECURITY.md) before using real infrastructure.

Tested on macOS with Rex build `2db882` and 1.0.1. CLI 0.44.13 was used for discovery. Access and environment injection tests use fictional data. See [Rex integration notes](REX-UX.md) for feature detection and limitations.

To uninstall, remove the Lua import and related config lines, check and reload Rex, then remove the checkout. Local stars are independent of the checkout.

[Contributing](CONTRIBUTING.md) · [MIT License](LICENSE)
