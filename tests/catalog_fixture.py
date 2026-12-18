from pathlib import Path
import sys
import os

sys.path.insert(0, str(Path(__file__).resolve().parent))
import accounts
import tui as browser


def fixture(flags, *, sessions=False, dashboard=None, approval=None):
    if sessions:
        return "sandbox", "sandbox / Testing", []
    return "sandbox", "sandbox / Testing", [accounts.account(row) for row in [
        dict(name="bastion", folderName="demo", accountType="ssh", canLaunch=True,
             templateName="Linux", description="Staging host", requireMfa=True),
        dict(name="db", folderName="demo", accountType="postgres", canLaunch=True,
             templateName="PostgreSQL", maxAccessDurationSeconds=1800, requiresApproval=False, requireReason=True),
        dict(name="locked", folderName="demo", accountType="mysql", canLaunch=False, accessStatus="pending"),
    ]]


os.environ["PATH"] = str(Path(__file__).resolve().parents[1]) + ":" + os.environ["PATH"]
os.environ["REX_SERVER"] = "unix://" + str(Path(__file__).resolve().parents[1] / "rex.sock")
os.environ["XDG_CONFIG_HOME"] = str(Path(__file__).resolve().parents[1] / "config")
accounts.load = fixture
browser.main(sys.argv[1:])
