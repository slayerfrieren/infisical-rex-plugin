"""Read the current user's PAM catalog. Never return credentials to the UI."""
import base64
import hashlib
import ssl
import http.client
import json
import re
import subprocess
from urllib.parse import urlsplit, urlencode


class CatalogError(Exception):
    pass


def cli(*args):
    result = subprocess.run(
        ["infisical", *args, "--silent", "--log-format=plain"],
        stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=12,
    )
    if result.returncode:
        raise CatalogError("Check your Infisical profile and run infisical login.")
    return result.stdout.strip()


def clean(value):
    return "".join(c if c.isprintable() else " " for c in (value or ""))


def account(row):
    folder, name = row.get("folderName") or "", row["name"]
    path = f"{folder}/{name}" if folder else name
    blocked = clean(row.get("disabledReason"))
    if not row.get("canLaunch"):
        blocked = blocked or "This account is visible but you do not have launch permission."
    if not name or not folder or path.startswith("-") or "/" in name or not path.isprintable():
        blocked = "No usable folder/account path. Check this account in Infisical."
    status = {"pending": "Pending", "granted": "Granted"}.get(row.get("accessStatus"))
    if not status:
        status = "Approval" if row.get("requiresApproval") else "Direct"
    checks = [title for field, title in [
        ("requireReason", "Reason"), ("requireMfa", "MFA"), ("requireDevicePosture", "Device check")
    ] if row.get(field)]
    return {
        "id": row.get("id") or path,
        "folderId": row.get("folderId"),
        "pending": row.get("accessStatus") == "pending",
        "needsReason": bool(row.get("requireReason")),
        "path": clean(path), "type": clean(row["accountType"]), "blocked": blocked,
        "status": "Unavailable" if blocked else status, "checks": ", ".join(checks),
        "description": clean(row.get("description")), "template": clean(row.get("templateName")),
        "maximum": row.get("maxAccessDurationSeconds"), "expiry": clean(row.get("grantExpiresAt")),
    }


def pages(get):
    rows = {}
    offset = 0
    while True:
        data = get(f"/api/v1/pam/accounts/accessible?limit=100&offset={offset}")
        batch = data["accounts"]
        before = len(rows)
        for row in batch:
            rows[row["id"]] = account(row)
        offset += len(batch)
        if offset >= data["totalCount"]:
            break
        if len(rows) == before:
            raise CatalogError("Account list changed while loading. Refresh to try again.")
    return sorted(rows.values(), key=lambda a: a["path"].casefold())


def session_pages(get, user_id):
    """Keep only the signed-in user's active sessions and a small display allowlist."""
    if not user_id or not isinstance(user_id, str):
        raise CatalogError("User session unavailable.")
    rows, seen, offset = {}, set(), 0
    while True:
        data = get(f"/api/v1/pam/sessions?status=active&limit=100&offset={offset}")
        before = len(seen)
        for item in data["sessions"]:
            sid = item["id"]
            seen.add(sid)
            if item.get("userId") != user_id or item.get("status") != "active":
                continue
            path = "/".join(filter(None, (item.get("folderName"), item.get("accountName"))))
            rows[sid] = dict(id=sid, accountId=item.get("accountId") or "", remote=True,
                             path=clean(path) or "Unknown account", type=clean(item.get("accountType")),
                             status="Active", expiry=clean(item.get("expiresAt")),
                             started=clean(item.get("startedAt")))
        offset += len(data["sessions"])
        if offset >= data["totalCount"]:
            break
        if before == len(seen):
            raise CatalogError("Session list changed. Refresh to retry.")
    return sorted(rows.values(), key=lambda r: r["expiry"] or "~")


def load(flags, *, sessions=False, dashboard=None, approval=None):
    scope = [a for a in flags if a.startswith(("--profile=", "--org="))]
    info = cli("profile", "current", *scope)
    fields = dict(line.split(": ", 1) for line in info.splitlines() if ": " in line)
    profile = fields["Profile"]
    if "Domain" not in fields:
        raise CatalogError("Profile unavailable. Check infisical profile list or sign in.")
    domain = urlsplit(fields["Domain"])
    if (domain.scheme != "https" or not domain.hostname or domain.username is not None
            or domain.path.rstrip("/") not in ("", "/api") or domain.query or domain.fragment):
        raise CatalogError("Listing requires an HTTPS Infisical profile.")
    if not any(a.startswith("--profile=") for a in scope):
        scope.append("--profile=" + profile)
    token = cli("user", "get", "token", "--plain", *scope)
    if not re.fullmatch(r"[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+", token):
        raise CatalogError("Sign in with an Infisical user profile.")
    # Check tenant consistency only. Infisical validates the signed token itself.
    claims = json.loads(base64.urlsafe_b64decode(token.split(".")[1] + "==="))
    for label, key in [("Organization", "organizationId"), ("Sub-organization", "subOrganizationId")]:
        if label == "Organization" and any(a.startswith("--org=") for a in scope):
            reported = fields.get(label, "")
            matches = reported == claims.get(key) or reported.endswith(f"({claims.get(key)})")
            if "--org=" + str(claims.get(key)) not in scope or not matches:
                raise CatalogError("Organization mismatch. Enter the organization ID or use its profile.")
            continue
        if fields.get(label) and not fields[label].endswith(f"({claims.get(key)})"):
            raise CatalogError("Profile and session scopes differ. Check infisical profile current.")
    identity = hashlib.sha256(json.dumps([domain.netloc, profile, claims.get("organizationId"),
                                          claims.get("subOrganizationId"), claims.get("userId")]).encode()).hexdigest()
    org = fields.get("Sub-organization") or fields.get("Organization", "")
    caption = clean(profile + " / " + org.rsplit(" (", 1)[0])
    connection = http.client.HTTPSConnection(domain.hostname, domain.port, timeout=10)

    def get(path):
        # A direct HTTPS connection never follows redirects carrying the bearer token.
        connection.request("GET", path, headers={"Authorization": "Bearer " + token})
        response = connection.getresponse()
        if response.status != 200:
            # A failed optional history read must not poison the next request.
            connection.close()
        if response.status == 401:
            raise CatalogError("Session expired. Run infisical login and refresh.")
        if response.status == 403:
            raise CatalogError("PAM listing denied. Check your profile and organization.")
        if response.status == 429:
            raise CatalogError("Infisical rate limit reached. Wait before refreshing.")
        if response.status >= 500:
            raise CatalogError("Infisical is unavailable. Try Ctrl+R later.")
        if response.status != 200:
            raise CatalogError(f"Account list unavailable (HTTP {response.status}).")
        return json.load(response)

    try:
        rows = session_pages(get, claims.get("userId")) if sessions else pages(get)
        if dashboard is not None:
            dashboard["identity"] = identity
            if dashboard.get("history") and not history(get, rows, claims.get("userId")):
                dashboard["warning"] = "Partial request history · current grants still shown"
            if dashboard.get("activity"):
                try:
                    dashboard["active"] = session_pages(get, claims.get("userId"))
                except (CatalogError, KeyError, TypeError, ValueError, OSError, http.client.HTTPException):
                    dashboard["activityUnavailable"] = True
        if approval:
            approval(profile, caption, identity, rows, lambda *args: submit(connection, token, *args))
        return profile, caption, rows
    except ssl.SSLError:
        raise CatalogError("TLS verification failed. Check the profile domain and trusted CA.")
    except (OSError, http.client.HTTPException):
        raise CatalogError("Cannot reach Infisical. Check your network, VPN and profile domain.")
    finally:
        connection.close()


def history(get, rows, user):
    """Decorate visible accounts with this user's latest session request only."""
    if not user:
        return False
    by_id = {r["id"]: r for r in rows}
    latest = {}
    complete = True
    # Bound the number of calls per refresh, even in very large organizations.
    budget = 20
    for folder in sorted({r["folderId"] for r in rows if r.get("folderId")}):
        offset = 0
        try:
            while True:
                if not budget:
                    complete = False
                    break
                budget -= 1
                page = get("/api/v1/pam/access-requests?" + urlencode(
                    dict(folderId=folder, limit=100, offset=offset)))
                for item in page["requests"]:
                    if item.get("requesterId") != user or item.get("accessType") != "session":
                        continue
                    payload = (item.get("requestData") or {}).get("requestData") or {}
                    key = payload.get("accountId")
                    if key not in by_id or by_id[key]["folderId"] != folder:
                        continue
                    if key not in latest or item["createdAt"] > latest[key]["createdAt"]:
                        latest[key] = item
                offset += len(page["requests"])
                if offset >= page["totalCount"]:
                    break
                if not page["requests"]:
                    complete = False
                    break
        except (CatalogError, KeyError, TypeError, ValueError, OSError, http.client.HTTPException):
            complete = False
    for key, item in latest.items():
        state = {"pending": "Pending", "open": "Pending", "approved": "Approved",
                 "rejected": "Denied", "denied": "Denied", "cancelled": "Cancelled",
                 "expired": "Expired"}.get(item.get("status"))
        if item.get("grantStatus") in ("expired", "revoked"):
            state = item["grantStatus"].capitalize()
        if state:
            by_id[key]["decision"] = state
            by_id[key]["requestedAt"] = clean(item.get("createdAt"))
    return complete


def submit(connection, token, account_id, seconds, reason):
    # Never retry an ambiguous write. The next read reconciles with the server.
    payload = json.dumps(dict(accountId=account_id, duration=f"{seconds}s",
                              reason=reason, accessType="session"))
    try:
        connection.request("POST", "/api/v1/pam/access-requests", body=payload,
                           headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
        result = connection.getresponse()
        if result.status == 401:
            raise CatalogError("Session expired. Sign in again and check Requests.")
        if result.status in (400, 403, 409, 422):
            raise CatalogError("Request refused. Check Requests, policy, reason and duration in Infisical.")
        if result.status in (200, 201) and json.load(result)["request"]["id"]:
            return
    except (OSError, http.client.HTTPException, ValueError, KeyError, TypeError):
        pass
    raise CatalogError("Submission unconfirmed. Refresh Requests before retrying.")
