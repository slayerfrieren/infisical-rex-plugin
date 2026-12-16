"""Read the current user's PAM catalog. Never return credentials to the UI."""
import base64
import http.client
import json
import re
import subprocess
from urllib.parse import urlsplit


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
        "pending": row.get("accessStatus") == "pending",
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


def load(flags):
    scope = [a for a in flags if a.startswith(("--profile=", "--org="))]
    info = cli("profile", "current", *scope)
    fields = dict(line.split(": ", 1) for line in info.splitlines() if ": " in line)
    profile = fields["Profile"]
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
        if fields.get(label) and not fields[label].endswith(f"({claims.get(key)})"):
            raise CatalogError("Profile and session scopes differ. Check infisical profile current.")
    org = fields.get("Sub-organization") or fields.get("Organization", "")
    caption = clean(profile + " / " + org.rsplit(" (", 1)[0])
    connection = http.client.HTTPSConnection(domain.hostname, domain.port, timeout=10)

    def get(path):
        # A direct HTTPS connection never follows redirects carrying the bearer token.
        connection.request("GET", path, headers={"Authorization": "Bearer " + token})
        response = connection.getresponse()
        if response.status == 401:
            raise CatalogError("Session expired. Run infisical login and refresh.")
        if response.status == 403:
            raise CatalogError("PAM listing denied. Check your profile and organization.")
        if response.status != 200:
            raise CatalogError(f"Account list unavailable (HTTP {response.status}).")
        return json.load(response)

    try:
        return profile, caption, pages(get)
    finally:
        connection.close()
