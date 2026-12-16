# How Rex and Infisical work together

## Actions and panes

The plugin uses [custom Rex actions](https://www.superlogical.com/rex/docs/customize/actions) and [Lua layouts](https://www.superlogical.com/rex/docs/reference/lua). The picker runs in an ordinary terminal block. No external block renderer or long-running background service is required.

`pam.shortcuts()` loads Quick Connect and the switcher. It also registers a [one-shot mode](https://www.superlogical.com/rex/docs/customize/key-modes). The prefix defaults to Cmd+Shift+K. Change it if it conflicts with another binding.

## Quick Connect

An action invoked from a key or palette uses [rex.ui.pick](https://www.superlogical.com/rex/docs/customize/custom-ui) when available. Rows show account paths, types, suggested layouts, approval state and checks. The native picker omits unavailable accounts. The full browser shows disabled reasons and supports manual paths.

On older servers, the plugin floats a terminal over the originating pane. CLI launches always use this overlay. A failed or empty catalog, more than 2,000 items or an unsupported prompt also falls back to the overlay. Cancelling the native prompt ends the action. The overlay closes after opening a named tab. It never enters text into the originating shell.

PostgreSQL, MySQL, MS SQL, MongoDB, ClickHouse and Redis default to Proxy + Shell. Tab overrides the suggestion in the overlay. Connection prompts always run in the new tab. Database clients are not started automatically.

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
