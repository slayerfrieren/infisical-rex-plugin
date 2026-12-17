# Contributing

Open an issue to describe the workflow, the Rex server and client versions, the Infisical CLI version and the expected behavior. Use made-up organizations and account names. For sensitive reports, see [Security](SECURITY.md).

## Local development

Clone the repository, create a branch, and run the checks below from the repository root. Python 3.9 or newer, Bash, ShellCheck and Rex are sufficient for the tests. The tests require no Infisical login.

```sh
python3 -m unittest discover -s tests -v
shellcheck pam.sh environment.sh
rex config check ./infisical.lua
rex config check ./quick.lua
```

The integration suite starts an isolated Rex server using a temporary socket and a fake CLI. It drives real terminal blocks. The native picker test supplies a simulated Mac selection. A local session with a real workspace is unnecessary. Run tests only from a trusted checkout, since Rex reads your shell startup files.

## Where to make a change

- `infisical.lua` registers actions, creates tab layouts and binds the one-shot mode.
- `quick.lua` handles native picker requests and floating overlays.
- `browser.py` renders the terminal interface. `accounts.py` reads the catalog, `favorites.py` stores local stars and `rex_tabs.py` reads Rex pane metadata.
- `db_client.py` resolves the adjacent proxy and starts a supported database client.
- `pam.sh` and `environment.sh` hand off to the CLI after the user reviews the scope.

Cover changes with fictional fixtures. Preserve Ctrl+C and Escape behavior and test arguments containing spaces. Avoid logging CLI output, reading terminal contents in production or passing credentials through Rex. In the pull request, describe what you tested, which Rex versions you used and whether the change affects configuration or local storage.
