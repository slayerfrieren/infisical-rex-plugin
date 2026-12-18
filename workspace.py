"""Run a scoped CLI beside its Infisical helper in a single terminal."""
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time


def setup(tool, path, root):
    # The helper gets the normal Infisical login. The interactive client gets
    # only its own configuration, without inherited cloud credentials.
    client = {key: os.environ[key] for key in ("PATH", "TERM", "LANG", "COLORTERM") if key in os.environ}
    client.update(HOME=str(root), HISTFILE=os.devnull, PS1=f"[PAM {tool}] $ ")
    if tool == "aws":
        if not re.fullmatch(r"[\w. /@+-]+", path):
            raise SystemExit("Use Connect for this AWS profile name.")
        files = {"AWS_SHARED_CREDENTIALS_FILE": str(root / "credentials")}
        client.update(AWS_PROFILE="infisical-pam/" + path.lstrip("/"), AWS_EC2_METADATA_DISABLED="true")
        ready = root / "credentials"
    elif tool == "gcloud":
        files = {"CLOUDSDK_CONFIG": str(root / "gcloud")}
        ready = root / "gcloud/configurations/config_default"
    elif tool in ("kubectl", "k9s"):
        files = {"KUBECONFIG": str(root / "kubeconfig")}
        ready = root / "kubeconfig"
    else:
        raise SystemExit("Unsupported workspace")
    client.update(files)
    return files, client, ready


def stop(child):
    if child and child.poll() is None:
        child.terminate()
        try:
            child.wait(timeout=5)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait()


def main(tool, path, *flags):
    if tool not in ("aws", "gcloud", "kubectl", "k9s") or not shutil.which(tool):
        raise SystemExit("Client unavailable. Install it or choose Connect.")
    def closed(*_):
        raise KeyboardInterrupt
    with tempfile.TemporaryDirectory(prefix="rex-pam-") as tmp:
        files, env, ready = setup(tool, path, Path(tmp))
        helper = client = None
        signal.signal(signal.SIGHUP, closed)
        signal.signal(signal.SIGTERM, closed)
        try:
            source = {k:v for k,v in os.environ.items() if not k.startswith("CLOUDSDK_")}
            helper = subprocess.Popen(["infisical", "pam", "access", path, *flags],
                                      env={**source, **files, "TMPDIR":tmp})
            deadline = time.monotonic() + 600
            while helper.poll() is None:
                if time.monotonic() >= deadline:
                    raise SystemExit("Timed out waiting for PAM configuration.")
                if ready.is_file() and ready.stat().st_size:
                    if tool != "gcloud" or "custom_ca_certs_file" in ready.read_text():
                        break
                time.sleep(.25)
            if helper.poll() is not None:
                raise SystemExit(helper.returncode)
            print(f"Scoped {tool} workspace · exit ends the local helper.", flush=True)
            cmd = ["k9s"] if tool == "k9s" else ["/bin/bash", "--noprofile", "--norc", "-i"]
            client = subprocess.Popen(cmd, cwd=tmp, env=env)
            while helper.poll() is None and client.poll() is None:
                time.sleep(.25)
        except KeyboardInterrupt:
            pass
        finally:
            stop(client)
            stop(helper)


if __name__ == "__main__":
    main(*sys.argv[1:])
