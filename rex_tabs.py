"""List PAM terminal panes in the current Rex session without reading terminal text."""
import json
import subprocess

import accounts


def rex(*args):
    result = subprocess.run(["rex", "--autostart=false", *args], stdin=subprocess.DEVNULL,
                            text=True, capture_output=True, timeout=5)
    if result.returncode:
        raise accounts.CatalogError("Could not reach this Rex pane. Press Ctrl+R to refresh.")
    return json.loads(result.stdout) if result.stdout.strip() else {}


def endpoint(report, pid):
    if report.get("truncated") or not pid:
        return ""
    listeners = [item for item in report.get("ports") or [] if item.get("pid") == pid]
    if len(listeners) != 1:
        return ""
    item = listeners[0]
    host = {"127.0.0.1": "127.0.0.1", "::1": "[::1]"}.get(item.get("address"))
    port = item.get("port")
    return f"{host}:{port}" if host and type(port) is int and 0 < port <= 65535 else ""


def describe(session, block, details=None):
    def call(method):
        return rex("block", "call", "-s", session, "-b", block, method)

    process = call("process")
    if process.get("last_exit") is not None:
        return "Finished", ""
    child = process.get("child") or {}
    if child.get("name") == "infisical":
        try:
            address = endpoint(call("ports"), child.get("pid"))
        except accounts.CatalogError:  # Older Rex builds have no ports method.
            address = ""
        if details is not None:
            details["pid"] = child.get("pid")
        return ("Listening" if address else "Running"), address
    records = call("program_status").get("records") or []
    if any(r.get("app") == "infisical" and r.get("state") == "blocked" for r in records):
        return "Prompt", ""
    return "Open", ""


def listing(session):
    rows = []
    view = rex("session", "inspect", session, "--json")
    for window in view["windows"]:
        for layer in window["layers"]:
            for block in layer["blocks"]:
                if block.get("label") not in ("PAM access", "PAM proxy"):
                    continue
                bid = block["block_id"]
                try:
                    details = {}
                    state, address = describe(session, bid, details)
                except accounts.CatalogError:
                    continue  # Closed while we were reading the layout.
                title = accounts.clean(window["label"]).removeprefix("PAM · ")
                rows.append({"path": title, "type": block["label"], "status": state,
                             "endpoint": address, "id": bid, **details})
    return rows


def focus(session, block):
    # Use the full ID so identical labels and renamed tabs are unambiguous.
    rex("focus", "-s", session, block)


def stop_proxy(session, block, pid):
    proc = rex("block", "call", "-s", session, "-b", block, "process")
    child = proc.get("child") or {}
    if (proc.get("last_exit") is not None or child.get("name") != "infisical"
            or not pid or child.get("pid") != pid):
        raise accounts.CatalogError("Proxy changed. Refresh Sessions.")
    rex("send-key", "-s", session, "-b", block, "ctrl+c")
