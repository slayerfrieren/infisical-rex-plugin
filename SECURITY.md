# Security

Report a suspected vulnerability privately to the repository maintainer through GitHub private vulnerability reporting if available. If the private option is unavailable, ask for a private contact route without posting technical details. Never attach credentials, terminal captures, access reasons, real account paths or organization identifiers to public issues.

## Trust boundaries

- Install from a reviewed checkout. Rex loads Lua from that directory and launches Python and Bash there. Use a trusted Rex host, login shell, PATH and Infisical profile. Review changes before reloading.
- Use private sessions. Anyone who can view or control the session may see terminal output, picker contents, profile names, account paths, tab labels and audit reasons. A connected Rex app can receive a native picker prompt. Rex may retain terminal history.
- The browser reads a user token from the CLI in memory to list accessible accounts and active sessions. The sessions endpoint may return other users’ session metadata. Python filters the response to the signed-in user and omits audit reasons, addresses and actor details before sending rows to Go. It sends the token to the CLI profile's HTTPS API, refuses redirects and does not store the token. The CLI handles authentication, PAM authorization and session creation.
- Environment shell injects secrets into a new interactive Bash process and its descendants. Only use trusted projects, environments and folders. Environment variables can change how programs execute. Do not print the environment or run untrusted commands. End the shell and any background processes when finished.
- The review form passes audit reasons to Rex and the CLI as launch arguments. They may be visible in process listings or Rex metadata. Never enter credentials in search or reason fields. Popup navigation can include the search query. Manual paths and review fields are excluded from that cache.
- Rex holds a bounded list of recent account identifiers, paths, profile names, launch options and block IDs in Lua memory until a config reload. Focus can return you to an existing privileged terminal.
- The optional client pane uses a local listener owned by the selected proxy process. A process check cannot prevent a port from changing hands between inspection and connection. Only use a trusted host. The helper passes a limited environment and disables the PostgreSQL password file. Clients can still use local configuration and record command history. Check Infisical for authoritative access status. End proxies explicitly when finished.
