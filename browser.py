"""Infisical account browser for Rex terminal blocks."""
import curses as c
import hashlib
import http.client
import json
import os
from pathlib import Path
import subprocess
import shutil
import sys
import textwrap

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))  # python -I excludes the working directory
import accounts
from db_client import CLIENTS
import favorites
import rex_tabs

MODES = ("Connect", "Proxy + Shell", "Proxy")
HELPERS = {"kubernetes": ("kubectl", "k9s"), "aws-iam": ("aws",), "gcp-service-account": ("gcloud",)}
REQUIRED = {"azure-cli": "az", "gcp-service-account": "gcloud"}
TOOLS = set(CLIENTS.values()) | set(REQUIRED.values()) | {h for group in HELPERS.values() for h in group}
DATABASES = {"oracledb", "snowflake", "cockroachdb", "postgres", "mysql", "mssql", "mongodb", "clickhouse", "redis"}
ERRORS = (OSError, subprocess.SubprocessError, http.client.HTTPException, ValueError, KeyError, TypeError)


def installed_tools():
    tools = [tool for tool in TOOLS if shutil.which(tool)]
    if sys.platform == "darwin" and os.access("/usr/bin/open", os.X_OK):
        tools.append("RDP")
    return tools


def modes(row):
    if row and row["type"] in HELPERS:
        return ("Connect", *("Scoped " + tool for tool in HELPERS[row["type"]]))
    if row and row["type"] in ("windows", "windows-ad"):
        return ("Connect", "Proxy + RDP") if sys.platform == "darwin" else ("Connect",)
    if row and row["type"] == "azure-cli":
        return ("Connect",)
    client = CLIENTS.get(row["type"]) if row else None
    return ("Connect", "Proxy + Shell", "Proxy + " + client, "Proxy") if client else MODES


def launch_options(path, mode, profile, row=None):
    options = {"path": path}
    if profile:
        options["profile"] = profile
    if row:
        options["account_id"] = row["id"]
    if mode == "Proxy + Shell":
        options["workspace"] = True
    elif mode == "Proxy":
        options["proxy"] = True
    elif mode == "Proxy + RDP":
        options["client"] = "RDP"
    elif mode.startswith("Scoped "):
        options["helper"] = mode.split()[1]
    elif mode != "Connect":
        options["client"] = CLIENTS[row["type"]]
    return options


def quick_menu():
    """Only pass picker labels and routing hints to Rex, never CLI output."""
    meta = {}
    profile, caption, rows = accounts.load([], dashboard=meta)
    items, targets = [], {}
    for row in rows:
        if row["blocked"] or row["pending"]:
            continue
        choices = [MODES[int(row["type"] in DATABASES)]]
        if row["type"] in HELPERS:
            choices = ["Scoped " + t for t in HELPERS[row["type"]] if t in installed_tools()] + ["Connect"]
        if row["type"] in CLIENTS and CLIENTS[row["type"]] in installed_tools():
            choices.append("Proxy + " + CLIENTS[row["type"]])
        detail = " · ".join(filter(None, [row["status"], row["checks"]]))
        for mode in choices:
            key = str(len(items) + 1)
            targets[key] = launch_options(row["path"], mode, profile, row)
            if meta.get("identity"):
                targets[key]["scope"] = meta["identity"]
            items.append(dict(id=key, title=row["path"], subtitle=row["type"] + " · " + mode, detail=detail))
    return dict(caption=caption, items=items, targets=targets)


def status(state):
    sys.stdout.write(f"\033]7501;state={state}:app=infisical\033\\")
    sys.stdout.flush()


def new_tab(options, action="infisical_pam"):
    result = subprocess.run(
        ["rex", "--autostart=false", "do", "-b", os.environ["REX_BLOCK"],
         action, "--args", "-", "--json"],
        input=json.dumps(options), text=True, capture_output=True, timeout=12,
    )
    if result.returncode:
        raise accounts.CatalogError("Rex could not open a tab. Check rex actions and the session.")
    return json.loads(result.stdout)


def colors():
    if not c.has_colors():
        return c.A_BOLD, c.A_DIM, c.A_REVERSE, c.A_BOLD, c.A_BOLD
    c.start_color()
    c.use_default_colors()
    for n, (fg, bg) in enumerate([(c.COLOR_CYAN, -1), (c.COLOR_BLUE, -1),
                                 (c.COLOR_BLACK, c.COLOR_CYAN), (c.COLOR_GREEN, -1),
                                 (c.COLOR_YELLOW, -1)], 1):
        c.init_pair(n, fg, bg)
    return tuple(c.color_pair(n) for n in range(1, 6))


def browse(win, view, flags, session=None):
    quick = view == "--quick"
    persistent = view != "--pick"
    tabs = view == "--tabs"
    requests = view == "--requests"
    starred = view == "--favorites"
    heading = {"--tabs": "Open tabs", "--favorites": "Favorites",
               "--requests": "My pending", "--quick": "Quick connect"}.get(view, "Accounts")
    c.curs_set(0)
    if hasattr(c, "set_escdelay"):
        c.set_escdelay(50)
    accent, border, active, green, yellow = colors()
    mode = None if quick else ("Proxy" if "--proxy" in flags else "Connect")
    rows, profile, caption, query, notice = [], None, "", "", ""
    reload_list, manual, index = True, False, 0
    load_error = ""

    def put(y, x, value, style=0, limit=None):
        room = min(width - x - 1, limit if limit is not None else width)
        if y < 0 or y >= height or room < 1:
            return
        if len(value) > room:
            value = value[:room-1] + "…"
        try:
            win.addstr(y, x, value, style)
        except c.error:  # resized during drawing
            pass

    while True:
        height, width = win.getmaxyx()
        win.erase()
        put(0, 1, " INFISICAL ", active | c.A_BOLD)
        put(0, 13, "PAM  /  " + heading, c.A_BOLD)
        if width > 54:
            put(0, max(33, width - len(caption) - 2), caption, accent)
        elif caption:
            put(1, 2, caption, c.A_DIM)
        if reload_list:
            put(2, 2, "Checking Rex panes…" if tabs else "Loading accounts…", accent)
            win.refresh()
            status("working")
            rows, caption, profile, notice = [], "", None, ""
            try:
                if tabs:
                    rows = rex_tabs.listing(session)
                    caption = "Current Rex session"
                    for row in rows:
                        row.update(template="", blocked="", checks="", maximum=None, expiry=None,
                                   description=row["endpoint"] or "Local process status only.")
                    if not rows:
                        notice = "No PAM panes in this session. Esc closes."
                else:
                    profile, caption, rows = accounts.load(flags)
                    for row in rows:
                        row["star"] = favorites.marker(profile, row).is_file()
                    if requests:
                        rows = [row for row in rows if row["pending"]]
                    if not rows:
                        notice = "No pending requests." if requests else "No accessible accounts."
            except accounts.CatalogError as exc:
                notice = str(exc)
            except ERRORS:
                notice = "Could not read Rex panes." if tabs else "Check your network and CLI profile."
            load_error, notice = notice, ""
            status("blocked:kind=question")
            reload_list, index = False, 0
            continue

        terms = query.casefold().split() if not manual else []
        visible = [a for a in rows if (not starred or a["star"]) and all(t in " ".join(
            [a["path"], a["type"], a["status"], a["template"]]).casefold() for t in terms)]
        index = max(0, min(index, len(visible) - 1))
        current = visible[index] if visible and not manual else None
        count = f"{len(visible)} / {len(rows)}"
        tail = query[-max(1, width - len(count) - 15):]
        put(2, 2, ("Path    " if manual else "Search  ") + tail + "▏", accent | c.A_BOLD,
            width - len(count) - 5)
        put(2, width - len(count) - 2, count, c.A_DIM)
        split = width >= 80 and height >= 18
        end = max(51, int(width * 0.62)) if split else width - 1
        compact = end < 56
        capacity = max(1, height - (9 if split else 11))
        start = max(0, min(index - capacity // 2, len(visible) - capacity))
        put(4, 2, "TAB" if tabs else "ACCOUNT", c.A_DIM)
        if not compact:
            put(4, end - 27, "TYPE", c.A_DIM)
        put(4, end - 13, "PROCESS" if tabs else "ACCESS", c.A_DIM)
        if manual:
            put(5, 2, "Enter a folder/account path.", yellow)
        elif not visible:
            empty = "No matches" if query else "No results"
            if starred and not query:
                empty = "Use Ctrl+F in Browse accounts to star an account."
            put(5, 2, empty, c.A_DIM)
        else:
            for i, a in enumerate(visible[start:start+capacity], start):
                y = 5 + i - start
                selected = i == index
                style = active | c.A_BOLD if selected else 0
                if selected:
                    put(y, 1, " " * (end - 2), active)
                put(y, 2, ("★ " if a.get("star") else "") + a["path"], style, end - (16 if compact else 30))
                if not compact:
                    put(y, end - 27, a["type"], style or c.A_DIM, 13)
                tone = green if a["status"] in ("Direct", "Granted") else yellow
                put(y, end - 13, a["status"], style or tone, 11)

        if current:
            a = current
            info = a["blocked"] or a["description"]
            checks = a["checks"] or "None listed"
            if split:
                for y in range(4, height - 4):
                    put(y, end, "│", border)
                x = end + 2
                put(4, x, "PANE DETAILS" if tabs else "ACCOUNT DETAILS", accent | c.A_BOLD)
                details = [(a["path"], c.A_BOLD), (" · ".join(filter(None, [a["type"], a["template"]])), c.A_DIM),
                           ("", 0), ("Access   " + a["status"], 0), ("Checks   " + checks, 0)]
                if a["maximum"]:
                    details.append((f"Limit    {a['maximum'] // 60} min", 0))
                if a["expiry"]:
                    details.append(("Expires  " + a["expiry"], 0))
                details += [("", 0), (info, yellow if a["blocked"] else 0)]
                if tabs:
                    details = [(a["path"], c.A_BOLD), (a["type"], c.A_DIM), (a["status"], 0),
                               (info, accent), ("Pane " + a["id"][-8:], c.A_DIM)]
                y = 5
                for entry, style in details:
                    for line in textwrap.wrap(entry, width - x - 2) or [""]:
                        if y < height - 4:
                            put(y, x, line, style)
                        y += 1
            else:
                put(height-6, 2, f'{a["type"]} · {a["path"]}', accent)
                put(height-5, 2, info if tabs else a["blocked"] or "Checks   " + checks,
                    yellow if a["blocked"] else 0)
        choices = modes(current)
        if mode not in choices:
            mode = None if quick else "Connect"
        selected_mode = mode or MODES[int(bool(current and current["type"] in DATABASES))]
        action = "Enter   " + selected_mode
        if current and current["blocked"]:
            action = "Unavailable for launch"
        if not current and not manual:
            action = "Type to filter or Ctrl+P for a path"
        if tabs:
            action = "Enter   Focus pane" if current else "Esc   Close"
        elif requests:
            action = "Read only   Ctrl+R to check for updates"
        elif starred and not current and not manual:
            action = "Esc   Close"
        message = notice or (load_error if not manual else "")
        put(height-3, 2, message or action, yellow if message else accent | c.A_BOLD)
        hints = "↑↓ Move  ^R Refresh  Esc Back"
        if not tabs and not requests:
            hints = "↑↓ Move  "
            if persistent:
                hints += "Tab Mode  " if manual else "Tab Mode  ^N New  "
            hints += "^F Star  ^R Refresh  ^P Path  Esc Back"
        if width < len(hints)+4:
            hints = "^R Reload  Esc Back" if tabs or requests else "↵ Open  ^F Star  ^R Reload  Esc Back"
        put(height-2, 2, hints, c.A_DIM)
        win.refresh()
        key = win.get_wch()
        if key == c.KEY_RESIZE:
            continue
        if key == "\x1b":
            if not query and not manual:
                return None
            query, manual, index = "", False, 0
        elif key == "\x12":
            reload_list, manual, query = True, False, ""
        elif key == "\x06" and current and not (tabs or requests):
            try:
                current["star"] = favorites.toggle(profile, current)
            except OSError:
                notice = "Could not save favorite. Check your config directory."
                continue
        elif key == "\x10" and not (tabs or requests):
            manual, query = not manual, ""
        elif key == "\t" and persistent and not (tabs or requests):
            mode = choices[(choices.index(selected_mode) + 1) % len(choices)]
        elif key in (c.KEY_UP, c.KEY_DOWN, c.KEY_NPAGE, c.KEY_PPAGE):
            index += {c.KEY_UP: -1, c.KEY_DOWN: 1, c.KEY_NPAGE: capacity, c.KEY_PPAGE: -capacity}[key]
        elif key in (c.KEY_BACKSPACE, "\x7f", "\b", "\x15"):
            query, index = ("" if key == "\x15" else query[:-1]), 0
        elif key in ("\n", "\r", c.KEY_ENTER, "\x0e"):
            fresh = key == "\x0e"
            if fresh and (not persistent or manual or tabs):
                continue
            if requests:
                continue
            if tabs:
                if current:
                    try:
                        rex_tabs.focus(session, current["id"])
                        return None
                    except (accounts.CatalogError, *ERRORS):
                        notice = "Pane unavailable. Ctrl+R to refresh."
                continue
            if not manual and (not current or current["blocked"]):
                continue
            path = query.strip() if manual else current["path"]
            if not path or path.startswith("-") or "/" not in path:
                notice = "Enter a folder/account path."
                continue
            if not persistent:
                return path, profile
            try:
                options = launch_options(path, selected_mode, profile, current)
                if fresh:
                    options["fresh"] = True
                result = new_tab(options)
                if quick or view == "--popup":
                    return None
                verb = "Focused " if result.get("reused") else "Opened "
                notice = verb + path + "  ·  Ctrl+R refreshes access status"
            except (accounts.CatalogError, *ERRORS):
                notice = "Check your Rex tabs before retrying. Launch could not be confirmed."
        elif isinstance(key, str) and key.isprintable():
            query, index = query + key, 0
        if key not in ("\r", "\n", c.KEY_ENTER, "\x0e"):
            notice = ""


def browser_state(profile, caption, state=None, identity=""):
    scope = hashlib.sha256((profile + "\0" + caption + "\0" + identity).encode()).hexdigest()
    options = {"scope": scope}
    if state is not None:
        options["state"] = json.dumps(state)
    try:
        value = new_tab(options, "infisical_browser_state").get("state")
        return json.loads(value) if value else None
    except (accounts.CatalogError, *ERRORS):
        return None


def current_account(request, profile, caption, rows):
    if profile != request["profile"] or caption != request["caption"]:
        raise accounts.CatalogError("Profile changed. Refresh before continuing.")
    matched = [r for r in rows if r["id"] == request["id"] and r["path"] == request["path"]]
    if len(matched) != 1 or matched[0]["blocked"]:
        raise accounts.CatalogError("Account changed or unavailable. Refresh Accounts.")
    return matched[0]


def managed():
    try:
        return new_tab({}, "infisical_managed").get("records") or []
    except (accounts.CatalogError, *ERRORS):
        return []


def metadata(request):
    return dict(identity="", history=bool(request.get("history")), activity=bool(request.get("activity")))


def scope_flags(request):
    return ["--" + key + "=" + request[key] for key in ("profile", "org") if request.get(key)]


def verify(request, profile, caption, identity, rows):
    account = current_account(request, profile, caption, rows)
    if (identity != request.get("identity", "") or account["type"] != request["type"]
            or account["status"] != request["status"] or account["pending"]
            or account["checks"] != request.get("checks", "")
            or (account["maximum"] or 0) != request.get("maximum", 0)):
        raise accounts.CatalogError("Access requirements changed. Refresh Accounts.")
    if account["needsReason"] and not request.get("reason", "").strip():
        raise accounts.CatalogError("An audit reason is required.")
    return account


def bridge(request):
    """Single operation over private stdin/stdout pipes. Never forward CLI output."""
    operation = request["op"]
    flags = scope_flags(request)
    meta = metadata(request)
    if operation == "save":
        browser_state(request["profile"], request["caption"], request["state"], request.get("identity", ""))
        return {}
    if operation == "request":
        def approve(profile, caption, identity, rows, submit):
            row = verify(request, profile, caption, identity, rows)
            seconds = request["seconds"]
            if (row["status"] != "Approval" or type(seconds) is not int or seconds <= 0
                    or (row["maximum"] and seconds > row["maximum"])):
                raise accounts.CatalogError("Check approval requirements and duration.")
            submit(row["id"], seconds, request.get("reason", "").strip())
        accounts.load(flags, approval=approve)
        return {}
    if operation in ("catalog", "reconnect"):
        profile, caption, rows = accounts.load(flags, dashboard=meta)
        if operation == "reconnect":
            if request.get("identity", "") != meta["identity"]:
                raise accounts.CatalogError("Login changed. Refresh Sessions.")
            rows = [current_account(request, profile, caption, rows)]
        panes = managed() if meta["identity"] else []
        for row in rows:
            row["star"] = favorites.marker(profile, row).is_file()
            row["modes"] = modes(row)
            row["database"] = row["type"] in DATABASES
            row["pane"] = next((item["block"] for item in panes if item["scope"] == meta["identity"]
                                and item["account"] == row["id"]), "")
            row["active"] = sum(s["accountId"] == row["id"] for s in meta.get("active", []))
        state = browser_state(profile, caption, identity=meta["identity"]) if request.get("restore") else None
        old_cli = False
        if any(r["type"] == "cockroachdb" for r in rows):
            old_cli = "0.44.13" in accounts.cli("--version")
        if meta.get("activityUnavailable"):
            meta.setdefault("warning", "Activity unavailable · local indicators only")
        return dict(profile=profile, caption=caption, rows=rows, state=state, identity=meta["identity"],
                    unsupportedCockroach=old_cli,
                    warning=meta.get("warning", ""), active=meta.get("active", []),
                    installed=installed_tools())
    if operation == "panes":
        session = rex_tabs.rex("block", "inspect", os.environ["REX_BLOCK"], "--json")["session_id"]
        rows = rex_tabs.listing(session)
        result = dict(session=session, caption="Current Rex session", rows=rows)
        if request.get("dashboard"):
            try:
                profile, caption, remote = accounts.load(flags, sessions=True, dashboard=meta)
                result.update(profile=profile, caption=caption, identity=meta["identity"])
                known = {p["block"] for p in managed() if p["proxy"] and p["scope"] == meta["identity"]}
                for row in rows:
                    row["managed"] = row["id"] in known and row["type"] == "PAM proxy"
                rows.extend(remote)
            except (accounts.CatalogError, *ERRORS):
                result["warning"] = "PAM session list unavailable · local panes only"
        return result
    if operation == "stop":
        bid = request["id"]
        session = rex_tabs.rex("block", "inspect", os.environ["REX_BLOCK"], "--json")["session_id"]
        if session != request["session"] or not any(
                p["session"] == session and p["proxy"] and p["block"] == bid
                and p["scope"] == request.get("identity") for p in managed()):
            raise accounts.CatalogError("Proxy is no longer managed. Refresh Sessions.")
        rex_tabs.stop_proxy(session, bid, request["pid"])
        return {}
    if operation == "star":
        return dict(star=favorites.toggle(request["profile"], {"id": request["id"]}))
    if operation in ("open", "lookup"):
        row = {"id": request["id"], "type": request["type"]} if request.get("id") else None
        if request["mode"] not in modes(row):
            raise accounts.CatalogError("Choose a supported connection mode.")
        options = launch_options(request["path"], request["mode"], request.get("profile"), row)
        if request.get("identity"):
            options["scope"] = request["identity"]
        for key in ("org", "target"):
            if request.get(key):
                options[key] = request[key]
        if operation == "lookup":
            options["lookup"] = True
        elif request.get("duration"):
            profile, caption, rows = accounts.load(flags, dashboard=meta)
            current = verify(request, profile, caption, meta["identity"], rows)
            if current["status"] == "Approval":
                raise accounts.CatalogError("Submit an access request first.")
            options.update(reviewed=True, duration=request["duration"])
            if request.get("reason"):
                options["reason"] = request["reason"]
        if operation == "open":
            client = options.get("client") or options.get("helper") or REQUIRED.get(request.get("type"))
            if client and client not in installed_tools():
                raise accounts.CatalogError(f"Install {client} or change mode with Tab.")
        if request.get("fresh"):
            options["fresh"] = True
        tab = new_tab(options)
        return dict(reused=bool(tab.get("reused")), pane=tab.get("block_id",""))
    raise ValueError("Unknown operation")


def main(args):
    if args[0] == "--bridge":
        try:
            response = bridge(json.load(sys.stdin))
        except accounts.CatalogError as exc:
            response = {"error": str(exc)}
        except subprocess.TimeoutExpired:
            response = {"error": "Operation timed out. Check Rex and refresh before retrying."}
        except FileNotFoundError:
            response = {"error": "Missing executable. Check infisical and rex on PATH."}
        except ERRORS:
            response = {"error": "Could not complete the operation. Check your profile and Rex session."}
        print(json.dumps(response))
        return
    binary = HERE / "bin" / "infisical-rex"
    if (args[0] in ("--browse", "--popup", "--tabs", "--requests", "--favorites", "--quick")
            and binary.is_file() and os.access(binary, os.X_OK)):
        os.execv(binary, [str(binary), args[0]])

    if args[0] == "--menu":
        try:
            print(json.dumps(quick_menu(), ensure_ascii=False))
        except (accounts.CatalogError, *ERRORS):
            raise SystemExit(1)
        return
    duration, flags = args[1], args[2:]
    try:
        choice = c.wrapper(browse, args[0], flags, duration if args[0] == "--tabs" else None)
    except KeyboardInterrupt:
        choice = None
    finally:
        status("clear")
    if choice:
        path, profile = choice
        if profile and not any(f.startswith("--profile=") for f in flags):
            flags.append("--profile=" + profile)
        os.execv("/bin/bash", ["bash", str(HERE / "pam.sh"), path, duration, *flags])


if __name__ == "__main__":
    main(sys.argv[1:])
