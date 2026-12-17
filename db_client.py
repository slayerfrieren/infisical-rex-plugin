"""Start a local database client beside one explicitly selected PAM proxy."""
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parent))
import accounts
import rex_tabs

CLIENTS = {"postgres": "psql", "redis": "redis-cli", "mongodb": "mongosh"}


def local_listener(pid):
    """Compatibility for macOS Rex servers without the terminal ports method."""
    result = subprocess.run(
        ["/usr/sbin/lsof", "-nP", "-a", "-p", str(pid), "-iTCP", "-sTCP:LISTEN", "-Fn"],
        stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=3,
    )
    if result.returncode:
        return ""
    lines = result.stdout.splitlines()
    if [s for s in lines if s.startswith("p")] != [f"p{pid}"]:
        return ""
    names = [s[1:] for s in lines if s.startswith("n")]
    if len(names) != 1:
        return ""
    match = re.fullmatch(r"(127\.0\.0\.1|\[::1\]):([0-9]{1,5})", names[0])
    return names[0] if match and 0 < int(match[2]) <= 65535 else ""


def wait_for_proxy(session, block, timeout=600):
    def call(method):
        return rex_tabs.rex("block", "call", "-s", session, "-b", block, method)

    def process():
        report = call("process")
        if report.get("last_exit") is not None:
            raise accounts.CatalogError("PAM stopped before the client could start.")
        child = report.get("child") or {}
        pid = child.get("pid")
        if child.get("name") == "infisical" and type(pid) is int and pid > 0:
            return pid

    deadline = time.monotonic() + timeout
    legacy = False
    while time.monotonic() < deadline:
        pid = process()
        if pid:
            if not legacy:
                try:
                    address = rex_tabs.endpoint(call("ports"), pid)
                except accounts.CatalogError:
                    if sys.platform != "darwin":
                        raise
                    legacy = True
            if legacy:
                address = local_listener(pid)
            if address:
                if process() != pid:
                    raise accounts.CatalogError("The PAM process changed.")
                return address
        time.sleep(0.75)
    raise accounts.CatalogError("Timed out waiting for a single local PAM listener.")


def command(client, address):
    host, port = address.rsplit(":", 1)
    tcp = ["-h", host.strip("[]"), "-p", port]
    if client == "psql":
        return [client, "-X", "-w", *tcp, "-d", "postgres"]
    if client == "redis-cli":
        return [client, *tcp]
    if client == "mongosh":
        return [client, "--norc", f"mongodb://{address}/?directConnection=true"]
    raise ValueError("Unsupported client")


def environment():
    keep = {"HOME", "PATH", "LANG", "TERM", "COLORTERM", "TMPDIR"}
    env = {k: v for k, v in os.environ.items() if k in keep or k.startswith("LC_")}
    env["PGPASSFILE"] = os.devnull
    return env


def proxy_block(session, own_id):
    """Resolve the original two-pane layout once. Focus may already have moved."""
    view = rex_tabs.rex("session", "inspect", session, "--json")
    for window in view["windows"]:
        for layer in window["layers"]:
            blocks = layer["blocks"]
            if len(blocks) != 2 or not any(b["block_id"] == own_id for b in blocks):
                continue
            for block in blocks:
                if block["block_id"] != own_id and block.get("label") == "PAM proxy":
                    return block["block_id"]
    raise accounts.CatalogError("Cannot identify this client's proxy.")


def main(client):
    if client not in CLIENTS.values():
        raise SystemExit("Unsupported client.")
    executable = shutil.which(client)
    if not executable:
        raise SystemExit(f"Install {client} on this Rex host or choose Proxy + Shell.")
    print(f"Waiting for PAM in the left pane. Ctrl+C stops waiting for {client}.", flush=True)
    try:
        own_id = os.environ["REX_BLOCK"]
        session = rex_tabs.rex("block", "inspect", own_id, "--json")["session_id"]
        block = proxy_block(session, own_id)
        address = wait_for_proxy(session, block)
        os.execve(executable, command(client, address), environment())
    except KeyboardInterrupt:
        raise SystemExit("Cancelled. Check the proxy pane separately.")
    except accounts.CatalogError as exc:
        raise SystemExit(str(exc) + " Check the proxy pane.")
    except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError):
        raise SystemExit("Could not start the client. Check the proxy pane.")


if __name__ == "__main__":
    main(*sys.argv[1:])
