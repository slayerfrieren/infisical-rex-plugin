<h1 align="center">Infisical for Rex</h1>

<p align="center">
  Explore secret keys, request PAM access, and open a connection in <a href="https://www.superlogical.com/rex">Rex</a>.
</p>

<p align="center">
  <a href="#try-the-demo">Demo</a> ·
  <a href="#install">Install</a> ·
  <a href="#keyboard-shortcuts">Shortcuts</a> ·
  <a href="#resource-workspaces">Clients</a> ·
  <a href="docs/guide.md">Guide</a>
</p>

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/pam-browser.png">
  <img src="docs/pam-browser.gif" alt="The PAM browser loads and filters fictional accounts by postgres. The user requests 15 minutes of access to prod/reports, enters an audit reason, and sees the request marked Pending.">
</picture>

Press <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>K</kbd> to open a floating browser over your current pane. Type to search, check the access policy, and choose a client. Rex opens the connection in a named tab so you can pick up where you left off.

## Try the demo

With **Go 1.26+**, you can explore the browser without Rex or an Infisical login.

```sh
git clone https://github.com/slayerfrieren/infisical-rex-plugin.git ~/infisical-rex-plugin
```

```sh
cd ~/infisical-rex-plugin
go run ./cmd/infisical-rex --demo
```

Type `postgres approval` and press <kbd>Enter</kbd> to preview the access review. The first build downloads dependencies. The demo uses fictional accounts, keeps stars in memory, and never submits a request or opens a connection.

For an offline tour of Secrets, run `go run ./cmd/infisical-rex --demo-secrets`. Open **Checkout → dev**, select **CACHE_URL** to see which import wins, then press **Tab** to compare with prod.

## Install

This community plugin runs on **macOS** with [Rex](https://www.superlogical.com/rex) and the [Infisical CLI](https://infisical.com/docs/cli/reference). The Go executable includes the Lua integration. Building from source requires Go 1.26+. Python is no longer a runtime dependency.

### 1. Install from source

Start with the [clone command](#try-the-demo). Review the checkout and [security notes](SECURITY.md) before installing.

```sh
cd ~/infisical-rex-plugin
./install.sh --source --configure
```

The installer checks the proposed default Rex config and backs up an existing file before changing it. It recognizes the previous README import and preserves your shortcuts and favorites. If you used `--configure`, continue to [reload Rex](#3-reload-rex).

**Custom config or shortcuts?** Omit `--configure` to install without editing Rex. Follow step 2. See [updates and rollback](docs/guide.md#maintenance) for checkout users and prebuilt releases once published.

### 2. Bind the popup

Add the following once in your Rex config, replacing any previous plugin import. Keep your own bindings if you already have them.

```lua
local pam = dofile(os.getenv("HOME") .. "/.local/share/infisical-rex/current/infisical.lua")
pam.shortcuts("cmd+alt+k")
rex.bind("cmd+shift+k", "infisical_pam_popup")
```

### 3. Reload Rex

```sh
rex config check && rex config reload
```

Check your profile with `(cd ~ && infisical profile current)`. If needed, run `infisical login`. Press **⌘⇧K** or choose **Infisical PAM · Floating browser** from the palette. Prefer a persistent browser tab? Press **⌘⌥K**, release, then press **B**.

## Keyboard shortcuts

| In the browser | Action |
| --- | --- |
| <kbd>←</kbd> <kbd>→</kbd> | Switch between Accounts, Sessions, Requests, and Favorites |
| <kbd>↑</kbd> <kbd>↓</kbd> | Select an account and see its policy |
| <kbd>Ctrl</kbd> + <kbd>B</kbd> | Filter by folder and resource types |
| <kbd>Ctrl</kbd> + <kbd>F</kbd> / <kbd>Ctrl</kbd> + <kbd>Y</kbd> | Star an account / show recent launches |
| <kbd>Tab</kbd> | Change connection mode |
| <kbd>Enter</kbd> | Return to a matching tab or review access |
| <kbd>Ctrl</kbd> + <kbd>N</kbd> | Start a separate connection |
| <kbd>?</kbd> / <kbd>Esc</kbd> | Show help / go back |

You can also click tabs, scroll through accounts, and click **[Open]**. Selecting a row alone never starts a connection.

**Need approval?** Review the duration and reason, then confirm **Request access**. Follow the decision in **Requests**. Once granted, press <kbd>Enter</kbd> to review the connection. Approval never starts a session automatically.

**Already connected?** Open **Sessions** to focus a pane, check time remaining, or stop a managed proxy. [Learn how local panes and PAM sessions differ →](docs/guide.md#sessions-and-approvals)

## Secrets

Press **⌘⌥K**, release, then press **K**. Choose a project, environment and folder. Search by key, inspect import sources, and compare which keys appear in two environments. The browser requests metadata with values hidden. A separate **Ctrl+E** flow asks you to confirm before launching a shell with secrets.

[Secrets guide](docs/guide.md#secrets) · [Optional native Rex blocks and read-only methods](docs/guide.md#native-blocks-preview)

## Resource workspaces

The Go browser suggests your last available mode for each account. Use <kbd>Tab</kbd> to choose another before connecting.

| Resource | What opens in Rex |
| --- | --- |
| SSH | Interactive shell or local proxy |
| PostgreSQL, MySQL, MongoDB, Redis | Proxy alongside `psql`, `mysql`, `mongosh`, or `redis-cli` when installed |
| SQL Server, Oracle DB, ClickHouse, Snowflake | Proxy and a shell for your own client |
| Kubernetes | Scoped `kubectl` shell or `k9s` |
| AWS IAM, GCP service account | Scoped `aws` or `gcloud` shell |
| Azure CLI | Interactive Azure shell through the Infisical CLI |
| Windows, Windows AD | Proxy with handoff to your macOS RDP client |
| CockroachDB | Discovery only with Infisical CLI 0.44.13 |

Exiting a paired database client interrupts its proxy. **Stop standalone proxies and RDP proxies explicitly.** [Client setup and cleanup →](docs/guide.md#resource-workspaces)

## More ways to use Rex

- [Set up saved actions](docs/guide.md#optional-saved-actions) for accounts you use often.
- [Open an environment shell](docs/guide.md#environment-shell) with secrets from a linked Infisical project.
- [Switch profiles, filter accounts, and customize the browser](docs/guide.md#go-browser).
- [Update, troubleshoot, or uninstall the plugin](docs/guide.md#maintenance).

---

[Contributing](CONTRIBUTING.md) · [Rex integration](REX-UX.md) · [Security](SECURITY.md) · [Resource marks](cmd/infisical-rex/icons/README.md) · [MIT license](LICENSE)
