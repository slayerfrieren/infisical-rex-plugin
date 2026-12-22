# Contributing

Open an issue to describe the workflow, the Rex server and client versions, the Infisical CLI version and the expected behavior. Use made-up organizations and account names. For sensitive reports, see [Security](SECURITY.md).

## Local development

Clone the repository, create a branch, and run the checks below from the repository root. Use Go 1.26+ and ShellCheck. The optional Rex integration suite uses Python 3.9+ and Bash for the test harness. No Infisical login is required.

```sh
go test ./...
go vet ./...
go build -trimpath -o bin/infisical-rex ./cmd/infisical-rex
python3 -m unittest discover -s tests -v
shellcheck install.sh scripts/package.sh
rex config check ./infisical.lua
rex config check ./quick.lua
```

On the Rex preview, set `REQUIRE_NATIVE=1` to require the Lua block test. Stable builds skip that test. The integration suite starts an isolated Rex server using a temporary socket and a fake CLI. It drives real terminal blocks. The native picker test supplies a simulated Mac selection. A local session with a real workspace is unnecessary. Run tests only from a trusted checkout, since Rex reads your shell startup files.

## Where to make a change

- `infisical.lua` registers actions, creates tab layouts and binds the one-shot mode.
- `quick.lua` handles native picker requests and floating overlays.
- `cmd/infisical-rex` contains the Bubble Tea browser and offline demo. Run `bin/infisical-rex --demo` after building.
- `api.go`, `backend.go` and `rex.go` handle profile discovery, HTTPS reads, access checks and Rex actions.
- `launch.go` and `clients.go` start CLI processes and paired workspaces.
- `explorer.go` builds metadata snapshots for `secrets.go` and the optional preview plugin in `infisical_blocks.lua`.
- `assets.go` embeds Lua and license files. `install.go` stages complete builds and handles optional config migration.

Cover changes with fictional fixtures. Preserve Ctrl+C and Escape behavior and test arguments containing spaces. Avoid logging CLI output, reading terminal contents in production or passing credentials through Rex. In the pull request, describe what you tested, which Rex versions you used and whether the change affects configuration or local storage.

## Releases

Run `scripts/package.sh v0.0.0` for a local packaging smoke test. The script cross-compiles macOS arm64 and amd64 binaries, embeds the version and writes checksums to `dist/`. CI builds the artifacts without publishing. After merging, maintainers can push a reviewed `vMAJOR.MINOR.PATCH` tag to trigger the release workflow. A separate job verifies the checksums before publishing a GitHub release. The workflow does not sign or notarize downloads.
