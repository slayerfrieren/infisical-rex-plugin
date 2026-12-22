[← Infisical for Rex](../README.md) · [Install](../README.md#install) · [Security](../SECURITY.md)

# User guide

[Shortcuts](#keyboard-shortcuts) · [Browser](#go-browser) · [Connections](#connecting) · [Sessions and approvals](#sessions-and-approvals) · [Workspaces](#resource-workspaces) · [Maintenance](#maintenance)

## Keyboard shortcuts

With the [README setup](../README.md#install), **⌘⇧K** opens the floating browser directly. For the shortcuts below, press **⌘⌥K**, release it, then press one letter. Esc cancels. You can also find the actions under **Infisical** in the Rex palette.

| Key | Action | Behavior |
|---|---|---|
| A | Quick Connect | Search in a native picker or floating browser. SSH opens in a terminal. Common databases get a proxy and shell side by side. |
| B | Browse accounts | Keep a searchable list in its own tab and open connections in other tabs. |
| S | Switch tabs | Focus a PAM terminal in this Rex session, including prompts and finished tabs. |
| R | My access requests | Review decisions and connect to a granted account. Ctrl+R refreshes. |
| F | Favorites | Browse accounts starred with Ctrl+F in the active profile. |
| K | Secrets | Browse key names and sources, compare environments and open a scoped shell. |
| E | Environment shell | Choose a linked project directory, environment and folder. Type `open` to start Bash with the selected secrets. |

## Go browser

Open the floating browser or choose **Browse accounts**. Use **←** and **→** to switch between Accounts, Sessions, Requests and Favorites. Each view remembers its own search, filters, selection and mode while the browser stays open. Choosing **Browse accounts** again focuses its existing tab. The popup refocuses in the current window. It closes when you open a connection or focus a session and restores the last account view when you reopen it.

Start typing while the catalog loads. Search checks the account path, type, access status, template and description. The line below Search explains matches outside the selected account’s path. Literal matches appear before fuzzy path and type matches. Try `pstgrs` for PostgreSQL.

### Appearance

The Go browser uses your Rex theme’s ANSI palette. A small arrow and bold text mark the selected account. Wide tables show folders separately and the Details panel shows the full path. In smaller panes, the table shortens the folder first to keep account names readable.

Rex displays bundled resource logos in the Type column, Details and access review. The [resource marks](../cmd/infisical-rex/icons/README.md) retain their own colors and load offline. Terminals without Kitty graphics use text symbols beside the same resource names.

During loading, a Lissajous curve traces the infinity mark in Infisical Volt (`#E6F256`). The small header symbol and the text fallback on terminals without Kitty graphics use your theme’s yellow.

### Mouse and keyboard

- Click a view or a row. The scroll wheel moves the selection. Inspect the details, then click **[Open]** to connect or **[Focus]** to switch to an existing pane. Selecting a row alone never launches a connection.
- Click **Tab Mode** to change how an account opens. The other visible footer shortcuts are clickable too. **[x]** closes the browser or dismisses help.
- **Ctrl+T** cycles resource types. **Ctrl+G** cycles folders in account views. Combine both with search.
- **?** shows shortcuts. Set `INFISICAL_REX_REDUCED_MOTION=1` in the Rex host environment for a static Infisical mark and no spinner or view transitions.
- **Ctrl+R** refreshes in place. It preserves filters, mode and the selected ID where available. **Esc** clears the query, then filters.
- **Ctrl+B** opens the folder and type picker. Use arrows and Space or click to select one folder and any number of types. Press Enter to apply.
- **Ctrl+Y** toggles recent launches in Accounts or Favorites. The most recent tab launch or reuse comes first. An opened tab can still be waiting for authentication.

### Profiles and sign-in

- **Ctrl+O** switches profile and optional organization ID for this browser instance. Tab changes fields, Ctrl+U clears a field and Enter applies. Blank fields follow the CLI defaults. Use `infisical profile list` for names and a dedicated profile for a sub-organization.
- **Ctrl+L**, then Enter opens interactive CLI login and refreshes after success. Only sign in on a trusted Rex host.

## Sessions and approvals

### Focus or reconnect

**Sessions** combines two sources. Choose **Focus** on a local Rex pane to return to it. For an active Infisical session, the dashboard shows the remaining time from the server expiry. **Reconnect** checks the account and starts a fresh review. It leaves the original session alone. Reconnect suggests your last available mode for that account. Only the signed-in user's active sessions visible to that user appear. If listing is unavailable, local panes still work.

The full browser refreshes every 30 seconds while idle. **●** marks an open Rex pane or active server session. Check Details for each source. **Ctrl+J** focuses a known local pane. **Running** indicates an Infisical process, **Listening** adds a verified local endpoint and **Active PAM** counts server sessions. The lightweight switcher (**S**) is local only.

In Sessions, use **Ctrl+E** to request copying a loopback endpoint through the terminal clipboard. Press **Ctrl+W**, then Enter to interrupt a managed proxy after rechecking the pane and process. This can disconnect other clients using the proxy. The browser never terminates a server session by account name.

### Request access

For **Approval** accounts, confirm **Request access** to submit a session request directly to Infisical. The browser stays open on Requests. Check Requests before retrying an uncertain submission. The list shows the latest available decision per visible account for the signed-in user, including denied, cancelled and expired requests where permitted. History reads at most 20 pages per refresh. Pending and current grant status come from the account catalog, even when history is unavailable.

A current grant shows **✓** and its remaining time when available. Press **Enter** to review a new connection. Approval alone never opens a session. While the browser is open, it alerts on observed pending-to-granted changes and within five minutes of grant or session expiry. macOS notifications depend on host permissions. Set `INFISICAL_REX_NOTIFICATIONS=0` to keep only the browser message and terminal bell.

## Connecting

Open **Browse accounts** with **⌘⌥K**, then **B**. Type part of a path, type, template or access status. For example, `postgres approval` filters for PostgreSQL accounts requiring approval. Move with the arrow keys or Page Up and Page Down. Widen the pane for account details.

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

The browser checks the selected account and policy again before launch. The CLI handles interactive authentication, MFA and session creation. Keep the connection tab open for any prompts. Quick Connect and manual paths keep the original in-tab prompts.

The **Connect**, **Start SSH proxy** and **Proxy + Shell** palette actions open a picker inside the connection tab. For a proxy, wait for the CLI's instructions and use your own client. The right-hand shell is independent. Closing it does not stop the proxy. Stop the proxy explicitly when finished.

## Resource workspaces

**Tab** changes the suggested mode before review. The full Go browser prefers the last available mode used for this account, then an installed client. Check the mode before connecting. The quick picker keeps its simpler flow.

See [supported resources and clients](../README.md#resource-workspaces) for the full list.

### Database clients

Complete prompts in the left pane for paired clients. The client waits up to ten minutes for a verified local listener. Exiting a paired database client interrupts its original proxy. Check Sessions after cancellation, abrupt pane closure or a failed handoff. Stop independent proxies explicitly. PostgreSQL defaults to the `postgres` database. Choose Proxy + Shell for different database settings.

### Windows and Windows AD

Choose **Proxy + RDP** to open the matching CLI-generated file with the default macOS RDP client. For Windows AD, use **Ctrl+T** in the connection review to set a target. Stop the proxy when you finish.

### Kubernetes and cloud shells

Kubernetes uses a temporary kubeconfig. AWS IAM and Google Cloud service accounts use private temporary configuration. For Azure, the Infisical CLI handles `az` login and the interactive shell.

Scoped workspaces use a temporary home for the interactive shell. Save work elsewhere. Exiting the shell ends the helper and removes its temporary directory. Plain Connect delegates configuration and cleanup to the installed CLI. This may affect your regular client configuration.

## Secrets

Use **Infisical · Browse secrets** in the palette. Select a project, environment and folder with **Enter**. Type to filter, **Ctrl+U** clears the search, **Ctrl+R** refreshes and **Esc** returns one step at a time. The project list uses the CLI's current user profile. Reopen Secrets after changing profiles.

The browser requests key names and metadata with values, reference expansion and personal overrides disabled. A local definition wins, then the last visible import, then earlier imports. Select a key to see its source and any visible definitions it overrides. Numbered import rows show the order returned by the API. Permissions may hide other sources.

**Tab** cycles through other environments at the same path. **Both** means the key and displayed source match. **Source differs** includes changes in import position, environment or path. Neither status compares secret values. A missing or inaccessible folder can produce an error. Press **Esc** to leave comparison.

**Ctrl+E** in a single folder asks you to confirm the profile, project, environment and path. Type `open` only if you trust that scope. The CLI starts Bash with the folder's secrets, including imports under its normal resolution rules. This can include personal overrides and expanded references absent from the browser. The demo disables shell launches.

## Native blocks (preview)

On Rex builds supporting Lua plugins (tested with 1.1.0-preview.2), add `pam.native()` after the import and reload Rex. Older builds keep the standard actions. Native blocks are optional and leave the popup shortcut intact.

Try a fixture in an existing Rex session with `rex do infisical_native_pam demo=true` or `rex do infisical_native_secrets demo=true`. The palette's **Native Accounts**, **Favorites**, **Requests**, **Sessions** and **Secrets** actions use your active profile by default. Directly created explorer blocks default to demo data unless given `demo=false`.

- Type to filter, use arrows to select, **Ctrl+D** to open a following inspector, **Ctrl+R** to refresh and **Esc** to go back. Reopen the inspector after a plugin reload.
- **Enter** on an eligible account opens a separate Go review pane. It checks identity and account again. An approved request still needs review. Refresh the list after submitting. Use the standard browser to change favorites, switch profiles or manage local panes. Native Sessions shows a snapshot of your active server sessions.
- In Secrets use **Enter** for navigation, **Tab** to compare and **Ctrl+E** for the confirmed shell. The native views are keyboard driven.

To opt into structured reads for palette-created blocks, use `pam.native({agents = true})` **in place of** `pam.native()`. For example, in an existing private Rex session, run the following.

```sh
rex do infisical_native_secrets demo=true --json
rex block call -b "BLOCK_ID" selection
```

Replace `BLOCK_ID` with the returned ID. All explorers support `selection`. Accounts, Requests and Favorites expose `account_details`, Sessions exposes `session_status`, and Secrets exposes `provenance` on a selected key and `compare` during comparison. These methods read the cached selection only. No method launches, changes selection, submits access, or retrieves values. An operator who can create blocks can also set the `agents` option directly. Treat Rex control access as privileged.

## Environment shell

Press **⌘⌥K**, then **E**. Use a trusted directory linked by `.infisical.yaml` or `.infisical.json`. This flow uses the project's CLI context. It defaults to `dev` and `/`. Review the selection and type `open` to start Bash. The shell and its children receive the selected secrets. Avoid printing the environment. Exit the shell and stop any background processes when finished.

## Optional saved actions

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

## From a Rex terminal

Run these examples individually in a Rex block. Replace the fictional paths with your own. The last three commands start connection workflows.

```sh
rex do -b "$REX_BLOCK" infisical_pam_accounts
rex do -b "$REX_BLOCK" infisical_pam path=servers/dev-bastion duration=30m
rex do -b "$REX_BLOCK" infisical_pam path=databases/reporting workspace=true
rex do -b "$REX_BLOCK" infisical_pam path=databases/reporting client=psql
```

## Maintenance

### Change the shortcuts

To use **⌘⇧K** as a prefix instead of opening the popup, replace both binding lines in the [install example](../README.md#2-bind-the-popup) with `pam.shortcuts("cmd+shift+k")`. For example, press **⌘⇧K**, then **B** for Browse accounts. Keep only the `dofile` line if you just want the basic palette actions. The quick picker, switcher and floating browser require `pam.shortcuts`.

### Update the plugin

For a managed install, review the updated checkout and rerun `./install.sh --source`. Once a release exists, `./install.sh` downloads the latest macOS build and verifies SHA-256 against the release manifest. Use `./install.sh --tag vX.Y.Z` with a published version to pin or roll back. Run `rex config check && rex config reload` after switching versions.

The installer keeps builds in `~/.local/share/infisical-rex/` and switches the `current` symlink. The optional `--configure` updates the exact old README import in the default config or adds the default bindings to a fresh setup. It leaves unfamiliar imports and conflicting default shortcuts for manual review. If needed, restore the printed `init.lua.before-infisical-*` backup after reviewing any newer edits. Protect backups like your Rex config.

To continue loading directly from a checkout with the old import, rebuild before reloading.

```sh
cd ~/infisical-rex-plugin
go build -trimpath -o bin/infisical-rex ./cmd/infisical-rex
rex config check && rex config reload
rex actions | grep infisical
```

Close and reopen the browser to use the new binary. Reloading clears Rex’s in-memory tab tracking. Keep the binary and Lua files from the same build. The Go executable is required for all browsers and helpers.

### Troubleshoot

| Symptom | What to check |
| --- | --- |
| The shortcut does nothing | Run `rex actions \| grep infisical`. Check the Lua import path, key conflicts and output from `rex config check`. |
| The account list is empty | Verify the signed-in profile and organization from your home directory. Listing requires an HTTPS profile and a deployment with the accessible accounts API. Use **Ctrl+L** to sign in again or **Ctrl+P** to enter a known path manually. |
| The browser looks different | Check for the built executable at `bin/infisical-rex`. The Go browser adapts to pane width and uses text symbols when Kitty graphics are unavailable. |
| A client is missing | Make sure the client is installed on the Rex host and available on its PATH. Use **Tab** to choose a different mode. |

Tested on macOS with Rex build `2db882` and Rex 1.0.1. The discovery checks used Infisical CLI 0.44.13. See the [Rex integration notes](../REX-UX.md) for feature detection and limitations.

### Privacy and local data

Use a private Rex session. Connected clients can see account metadata and terminal contents. The browser uses the CLI user token in memory to list accounts, requests and sessions and to submit confirmed requests. Never enter credentials in search or audit reasons. See [Security](../SECURITY.md) for trust boundaries.

| Data | Location |
| --- | --- |
| Stars | Empty files named by a hash of the profile and account ID in `~/.config/infisical-rex/favorites/` |
| Recent launches and preferred modes | Up to 100 hashed identifiers with modes and timestamps in `~/Library/Application Support/infisical-rex/recent.json` on macOS |

If you set `XDG_CONFIG_HOME`, both use its `infisical-rex/` directory. Close the browser before removing local data.

### Uninstall

End your connections and stop independent proxies. Remove the Lua import, bindings and saved actions from your Rex config, run `rex config check && rex config reload`, then remove the managed install directory or the checkout you used. Stars and recent launches are stored separately.
