"""Store only opaque, per-profile account markers on this computer."""
from hashlib import sha256
import os
from pathlib import Path


def marker(profile, row):
    base = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config")
    key = sha256((profile + "\0" + row["id"]).encode()).hexdigest()
    return base / "infisical-rex" / "favorites" / key


def toggle(profile, row):
    path = marker(profile, row)
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    try:
        path.touch(mode=0o600, exist_ok=False)
        return True
    except FileExistsError:
        path.unlink()
        return False
