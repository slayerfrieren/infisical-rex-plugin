"""Exercise the plugin against a private Rex server with a stand-in Infisical CLI."""
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import tempfile
import time
import unittest

ROOT = Path(__file__).resolve().parents[1]


class PamTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        temp = tempfile.TemporaryDirectory(dir="/tmp")
        cls.addClassCleanup(temp.cleanup)
        root = Path(temp.name)
        plugin = root / "plugin with spaces"
        plugin.mkdir()
        (plugin / "bin").mkdir()
        for file in ("infisical.lua", "infisical_blocks.lua", "quick.lua"):
            shutil.copy(ROOT / file, plugin)
        # A Go test executable supplies an in-memory catalog. Restrict PATH
        # after login so even direct CLI handoffs can only reach our stub.
        subprocess.run(["go", "test", "-c", "-o", str(root / "fixture"),
                        "./cmd/infisical-rex"], cwd=ROOT, check=True)
        wrapper = plugin / "bin/infisical-rex"
        wrapper.write_text(f'''#!/bin/bash
export PATH={shlex.quote(str(root))}
export REX_TEST_FIXTURE=1
unset INFISICAL_TOKEN
export REX_SERVER="unix://{root}/rex.sock"
export XDG_CONFIG_HOME="{root}/config"
exec "{root}/fixture" "$@"
''')
        wrapper.chmod(0o700)
        (root / "psql").symlink_to("/usr/bin/false")
        (root / "rex").symlink_to(shutil.which("rex"))
        cls.plugin = plugin
        stub = root / "infisical"
        stub.write_text('#!/bin/bash\nprintf "arg=<%s>\\n" "$@"\necho STUB_DONE\nif [[ $1 == run || "$*" == *"--reason=hold"* ]]; then /bin/sleep 5; fi\n')
        stub.chmod(0o700)
        config = root / "init.lua"
        config.write_text(f'''
local pam = dofile("{plugin}/infisical.lua")
pam.shortcuts()
pam.native({{agents = true}})
pam.favorite("db", "Demo DB", {{
    path = "demo/read only", profile = "sandbox", org = "example", duration = "30m",
    port = 15432, target = "db.example.test",
}})
''')
        endpoint = f"unix://{root}/rex.sock"
        cls.command = ["rex", "-S", endpoint, "--autostart=false"]
        cls.env = {k: v for k, v in os.environ.items() if not k.startswith("REX_")}
        log = tempfile.TemporaryFile(mode="w+")
        cls.addClassCleanup(log.close)
        server = subprocess.Popen([
            "rex", "server", "run", "--listen", endpoint, "--config", str(config),
            "--state-dir", str(root / "state"),
        ], env=cls.env, stdout=subprocess.DEVNULL, stderr=log)
        cls.addClassCleanup(server.wait, timeout=5)
        cls.addClassCleanup(server.terminate)
        for _ in range(100):
            if server.poll() is not None:
                log.seek(0)
                raise RuntimeError(log.read())
            if (root / "rex.sock").exists():
                break
            time.sleep(0.05)
        else:
            raise TimeoutError("Private Rex server did not start")

    def setUp(self):
        # Each test gets an empty history. The Rex server is shared by the class.
        (self.plugin.parent / "config/infisical-rex/recent.json").unlink(missing_ok=True)

    def rex(self, *args):
        result = subprocess.run(self.command + list(args), env=self.env, text=True,
                                capture_output=True, timeout=10)
        if result.returncode:
            self.fail(result.stderr)
        return result.stdout

    def launch(self, *args):
        result = json.loads(self.rex("do", *args, "--json"))
        self.tab = ["-s", result["session_id"], "-b", result["block_id"]]
        return result

    def screen(self, marker):
        for _ in range(60):
            output = self.rex("capture", *self.tab, "--trim", "--unwrap")
            if marker in output:
                return output
            time.sleep(0.05)
        self.fail(f"Missing {marker!r} in {output!r}")

    def answer(self, prompt, value):
        self.screen(prompt)
        if value:
            self.rex("send", *self.tab, "--", value)
        self.rex("send-key", *self.tab, "enter")

    def check_args(self, *expected):
        lines = self.screen("STUB_DONE").splitlines()
        self.assertEqual([s for s in lines if s.startswith("arg=")],
                         [f"arg=<{arg}>" for arg in ("pam", "access", *expected)])

    def test_scoped_shell(self):
        self.launch("infisical_secrets")
        self.screen("Checkout")
        self.rex("send-key", *self.tab, "enter")
        self.screen("prod")
        self.rex("send-key", *self.tab, "enter")
        self.assertNotIn("must-stay-hidden", self.screen("CACHE_URL"))
        self.rex("send-key", *self.tab, "ctrl+e")
        self.assertNotIn("STUB_DONE", self.screen("Type open"))
        self.answer("Type open", "cancel")
        self.screen("CACHE_URL")
        self.rex("send-key", *self.tab, "ctrl+e")
        self.answer("Type open", "open")
        output = self.screen("STUB_DONE")
        for value in ("run", "--profile=sandbox", "--projectId=demo", "--env=dev", "--path=/"):
            self.assertIn("arg=<" + value + ">", output)

    def test_preview_blocks(self):
        if "io.infisical.explorer.pam" not in self.rex("block", "types"):
            if os.environ.get("REQUIRE_NATIVE"):
                self.fail("Preview block types missing")
            self.skipTest("Requires a Rex build with Lua block types")
        session = self.launch("infisical_pam_db")["session_id"]

        def focus(block):
            self.tab = ["-s", session, "-b", block]
            # A GUI client normally sends the first terminal size.
            self.rex("block", "call", *self.tab, "resize", '{"columns":92,"rows":22}')

        def start(product):
            result = json.loads(self.rex("do", "-s", session, "infisical_native_" + product,
                                         "demo=true", "--json"))
            focus(result["block_ids"][0])

        def method(name):
            return json.loads(self.rex("block", "call", *self.tab, name))

        def latest(flavor):
            for _ in range(50):
                blocks = json.loads(self.rex("block", "list", "-s", session, "--json"))["blocks"]
                if blocks[-1]["flavor"].endswith(flavor):
                    return blocks[-1]["block_id"]
                time.sleep(.05)
            self.fail("Missing split " + flavor)

        start("pam")
        self.screen("dev/bastion")
        browser = self.tab[-1]
        self.rex("send-key", *self.tab, "ctrl+d")
        panel = latest(".details")
        focus(panel)
        self.screen("dev/bastion")
        focus(browser)
        self.rex("send", *self.tab, "--", "reports")
        self.screen("reports▏")
        item = method("account_details")
        self.assertEqual(item["checks"], "Reason")
        self.assertEqual(set(item), {"name", "kind", "demo", "status", "max_seconds", "checks"})
        focus(panel)
        self.screen("staging/reports")
        focus(browser)
        self.rex("send-key", *self.tab, "enter")
        focus(latest(".shell"))
        self.screen("Simulation")
        self.rex("send-key", *self.tab, "esc")

        start("requests")
        self.screen("staging/cluster")
        self.assertEqual(method("selection")["status"], "Pending")
        start("favorites")
        self.screen("dev/bastion")
        self.assertEqual(method("selection")["name"], "dev/bastion")
        start("sessions")
        self.screen("Active sessions")
        self.assertTrue(method("session_status")["expires"])
        start("secrets")
        self.screen("Checkout")
        for marker in ("prod", "services", "/services"):
            self.rex("send-key", *self.tab, "enter")
            self.screen(marker)
        self.rex("send", *self.tab, "--", "CACHE")
        self.screen("CACHE▏")
        self.assertIn("overrides", method("provenance")["sources"])
        self.rex("send-key", *self.tab, "tab")
        self.screen("↔ prod")
        self.assertEqual(method("compare")["status"], "Source differs")
        result = json.loads(self.rex("block", "new", "-s", session,
                                    "io.infisical.explorer.secrets", '{"demo":true}', "--json"))
        focus(result["block_ids"][0])
        self.screen("Checkout")
        self.assertEqual(method("selection"), {"error": "disabled"})

    def test_palette_and_favorite(self):
        first = self.launch("infisical_pam")
        self.answer("demo/bastion", "bastion")
        self.answer("Duration", "")
        self.answer("Audit reason", "")
        self.check_args("demo/bastion", "--duration=1h", "--profile=sandbox")
        second = self.launch("-s", first["session_id"], "infisical_pam_db")
        self.assertEqual(first["session_id"], second["session_id"])
        self.assertNotEqual(first["window_id"], second["window_id"])
        self.assertIn("PAM · Demo DB", self.rex("window", "ls", "-s", first["session_id"]))
        self.answer("Audit reason", "check $(echo literal)")
        self.check_args("demo/read only", "--duration=30m", "--profile=sandbox",
                        "--org=example", "--target=db.example.test", "--port=15432",
                        "--reason=check $(echo literal)")

    def test_proxy(self):
        self.launch("infisical_pam_proxy")
        self.screen("Search")
        self.rex("send-key", *self.tab, "ctrl+p")
        self.answer("Enter a folder", "demo/shell")
        self.answer("Duration", "2h")
        self.answer("Audit reason", "ticket 123")
        self.check_args("demo/shell", "--duration=2h", "--proxy", "--profile=sandbox", "--reason=ticket 123")

    def test_workspace(self):
        tab = self.launch("infisical_pam_workspace")
        self.assertNotEqual(tab["block_id"], tab["client_block_id"])
        blocks = self.rex("block", "ls", "-s", tab["session_id"])
        self.assertIn("Local client", blocks)
        self.assertIn("PAM proxy", blocks)
        self.screen("Search")
        status = self.rex("block", "call", *self.tab, "program_status")
        self.assertIn("blocked", status)
        self.answer("Search", "demo/db")
        self.answer("Duration", "")
        self.answer("Audit reason", "")
        self.check_args("demo/db", "--duration=1h", "--proxy", "--profile=sandbox")
        self.assertNotIn("blocked", self.rex("block", "call", *self.tab, "program_status"))

    def test_cli_and_literal_input(self):
        self.launch("infisical_pam", "path=demo/$(echo literal)", "duration=15m", "proxy=true")
        self.answer("Audit reason", "--help")
        self.check_args("demo/$(echo literal)", "--duration=15m", "--proxy", "--reason=--help")

    def review(self):
        self.answer("Audit reason (required)", "hold")
        self.answer("Enter Submit", "")

    def test_browser(self):
        tab = self.launch("infisical_pam_accounts")
        screen = self.screen("demo/bastion")
        self.assertIn("Unavailable", screen)
        self.rex("send", *self.tab, "postgres")
        self.assertNotIn("demo/bastion", self.screen("1 / 3"))
        self.screen("Proxy + psql")
        for _ in range(2):
            self.rex("send-key", *self.tab, "tab")
        self.rex("send-key", *self.tab, "tab")
        self.screen("Proxy + Shell")
        self.rex("send-key", *self.tab, "enter")
        self.review()
        self.screen("Opened demo/db")
        self.assertIn("PAM · demo/db", self.rex("window", "ls", "-s", tab["session_id"]))

    def test_go_navigation(self):
        self.launch("infisical_pam_accounts")
        self.screen("demo/bastion")
        self.rex("send-key", *self.tab, "ctrl+t")
        self.assertNotIn("demo/db", self.screen("1 / 3"))
        self.rex("send-key", *self.tab, "escape")
        self.screen("3 / 3")
        self.rex("send", *self.tab, "demo")
        self.screen("demo▏")
        self.rex("send-key", *self.tab, "down")
        self.screen("› demo/db")
        self.rex("send-key", *self.tab, "right")
        self.screen("No PAM panes")
        self.rex("send-key", *self.tab, "right")
        self.assertIn("demo/locked", self.screen("1 pending"))
        self.rex("send-key", *self.tab, "right")
        self.assertIn("Use Ctrl+F", self.screen("0 starred"))
        self.rex("send-key", *self.tab, "right")
        self.assertIn("demo▏", self.screen("› demo/db"))
        self.rex("send-key", *self.tab, "left")
        self.screen("Use Ctrl+F")
        self.rex("send-key", *self.tab, "left")
        self.assertIn("demo/locked", self.screen("Read only"))
        self.rex("send-key", *self.tab, "left")
        self.screen("No PAM panes")
        self.rex("send-key", *self.tab, "left")
        self.screen("demo/db")
        self.rex("send-key", *self.tab, "ctrl+p")
        self.answer("Enter a folder", "demo/manual")
        self.screen("Opened demo/manual")

    def test_browser_client(self):
        browser = self.launch("infisical_pam_accounts")
        self.screen("demo/bastion")
        self.rex("send", *self.tab, "postgres")
        self.screen("1 / 3")
        self.screen("Proxy + psql")
        self.rex("send-key", *self.tab, "enter")
        self.review()
        self.screen("Opened demo/db")
        self.rex("send-key", *self.tab, "enter")
        self.screen("Focused demo/db")
        self.rex("send-key", *self.tab, "ctrl+n")
        self.review()
        self.screen("Opened demo/db")
        self.assertEqual(self.rex("block", "ls", "-s", browser["session_id"]).count("psql"), 2)

    def test_database_pane(self):
        tab = self.launch("infisical_pam", "path=demo/db", "client=psql")
        proxy = self.tab
        self.tab = ["-s", tab["session_id"], "-b", tab["client_block_id"]]
        self.screen("Waiting for PAM")
        client = self.tab
        self.tab = proxy
        self.answer("Duration", "")
        self.answer("Audit reason", "")
        self.check_args("demo/db", "--duration=1h", "--proxy")
        self.tab = client
        self.screen("PAM stopped")

    def test_reuse_only_live_matching_tabs(self):
        args = ["infisical_pam", "path=demo/bastion", "account_id=a", "profile=sandbox"]
        first = self.launch(*args)
        self.screen("Duration")
        for other in (args + ["proxy=true"], args[:-1] + ["profile=another"],
                      args[:2] + ["account_id=b", "profile=sandbox"]):
            self.assertNotEqual(first["block_id"], self.launch(*self.tab, *other)["block_id"])
        again = self.launch(*self.tab, *args)
        self.assertTrue(again["reused"])
        self.assertEqual(first["block_id"], again["block_id"])
        self.rex("send-key", *self.tab, "ctrl+c")
        self.screen("Cancelled")
        for _ in range(40):
            if json.loads(self.rex("block", "call", *self.tab, "process")).get("last_exit") is not None:
                break
            time.sleep(0.05)
        self.assertNotEqual(first["block_id"], self.launch(*self.tab, *args)["block_id"])

    def test_invalid_client(self):
        with self.assertRaisesRegex(AssertionError, "Expected psql"):
            self.launch("infisical_pam", "path=demo/db", "client=bash")

    def test_stars(self):
        self.launch("infisical_pam_accounts")
        self.screen("demo/bastion")
        self.rex("send-key", *self.tab, "ctrl+f")
        self.screen("★ demo/bastion")
        self.launch("infisical_pam_favorites")
        self.assertNotIn("demo/db", self.screen("★ demo/bastion"))
        self.rex("send-key", *self.tab, "ctrl+f")
        self.screen("Use Ctrl+F")

    def test_requests(self):
        self.launch("infisical_pam_requests")
        self.assertNotIn("demo/db", self.screen("demo/locked"))
        self.rex("send-key", *self.tab, "enter")
        self.assertIn("Read only", self.screen("demo/locked"))

    def test_switch(self):
        first = self.launch("infisical_pam", "path=servers/one")
        self.screen("Duration")
        self.launch(*self.tab, "infisical_pam", "path=servers/two")
        self.screen("Duration")
        self.launch(*self.tab, "infisical_switch_tabs")
        self.assertIn("Prompt", self.screen("servers/one"))
        self.answer("servers/one", "one")
        for _ in range(50):
            view = json.loads(self.rex("session", "inspect", first["session_id"], "--json"))
            if view["active_window_id"] == first["window_id"]:
                break
            time.sleep(0.05)
        self.assertEqual(view["active_window_id"], first["window_id"])

    def test_environment(self):
        (self.plugin / ".infisical.yaml").write_text("# test only")
        self.launch("infisical_environment")
        self.answer("Linked project", str(self.plugin))
        self.answer("Environment [dev]", "")
        self.answer("Secret folder", "/demo folder")
        self.answer("Type open", "open")
        text = self.screen("STUB_DONE")
        for arg in ["run", "--env=dev", "--path=/demo folder", "--", "/bin/bash", "--norc"]:
            self.assertIn(f"arg=<{arg}>", text)

    def popup(self):
        original = self.launch("infisical_pam", "path=demo/original")
        self.screen("Duration")
        popup = self.launch(*self.tab, "--origin", "key", "infisical_pam_popup")
        self.screen("demo/bastion")
        session = original["session_id"]
        view = json.loads(self.rex("session", "inspect", session, "--json"))
        self.assertEqual(len(view["windows"]), 1)
        self.assertEqual(view["active_window_id"], original["window_id"])
        self.assertEqual(view["windows"][0]["focused_block_id"], popup["block_id"])
        again = self.launch(*self.tab, "--origin", "key", "infisical_pam_popup")
        self.assertEqual(again["block_id"], popup["block_id"])
        return original

    def test_popup_focus_and_dismissal(self):
        original = self.popup()
        session = original["session_id"]
        # Deliberately omit -b so Rex routes input to the focused pane.
        self.rex("send", "-s", session, "--", "postgres")
        self.screen("1 / 3")
        self.rex("send-key", "-s", session, "escape")
        self.screen("3 / 3")
        self.rex("send-key", "-s", session, "escape")
        for _ in range(60):
            view = json.loads(self.rex("session", "inspect", session, "--json"))
            if len(view["windows"][0]["layers"]) == 1:
                break
            time.sleep(0.05)
        self.assertEqual(view["windows"][0]["focused_block_id"], original["block_id"])
        self.assertEqual(len(view["windows"][0]["layers"]), 1)

    def test_popup_mouse(self):
        original = self.popup()
        session = original["session_id"]

        def click(x, y):
            # SGR mouse reports are one-based. Pass both press and release.
            self.rex("send", "-s", session, "--", f"\033[<0;{x};{y}M\033[<0;{x};{y}m")

        click(6, 8)
        screen = self.screen("› demo/db")
        self.assertEqual(self.rex("window", "ls", "-s", session).count("PAM · demo/db"), 0)
        y = next(i for i, line in enumerate(screen.splitlines(), 1) if "[Open]" in line)
        # Choose the single-pane Connect mode for the literal argument check.
        for _ in range(2):
            self.rex("send-key", "-s", session, "tab")
        self.screen("Enter   Connect")
        click(4, y)
        self.assertIn("30m", self.screen("Audit reason (required)"))
        click(16, 12)
        self.screen("An audit reason is required")
        click(4, 6)
        self.rex("send", "-s", session, "--", "ticket $(echo literal)")
        self.screen("ticket $(echo literal)")
        click(16, 12)
        for _ in range(60):
            view = json.loads(self.rex("session", "inspect", session, "--json"))
            if len(view["windows"]) == 2 and len(view["windows"][0]["layers"]) == 1:
                break
            time.sleep(0.05)
        self.assertEqual(len(view["windows"]), 2)
        self.assertEqual(len(view["windows"][0]["layers"]), 1)
        active = next(w for w in view["windows"] if w["window_id"] == view["active_window_id"])
        self.assertEqual(active["label"], "PAM · demo/db")
        self.tab = ["-s", session, "-b", active["focused_block_id"]]
        self.check_args("demo/db", "--duration=15m", "--profile=sandbox", "--reason=ticket $(echo literal)")

    def test_restore_and_cancel_review(self):
        original = self.popup()
        session = original["session_id"]
        self.answer("demo/bastion", "postgres")
        self.screen("Audit reason")
        self.rex("send", *self.tab, "--", "discard this reason")
        self.screen("discard this reason")
        self.rex("send-key", *self.tab, "escape")
        self.screen("1 / 3")
        self.rex("send-key", *self.tab, "ctrl+c")
        for _ in range(60):
            view = json.loads(self.rex("session", "inspect", session, "--json"))
            if len(view["windows"][0]["layers"]) == 1:
                break
            time.sleep(0.05)
        self.assertEqual(len(view["windows"]), 1)
        self.launch("-s", session, "-b", original["block_id"], "infisical_pam_popup")
        self.assertIn("postgres", self.screen("1 / 3"))
        self.answer("demo/db", "")
        self.assertNotIn("discard this reason", self.screen("Audit reason"))

    def test_reuse_browser_tab(self):
        first = self.launch("infisical_pam_accounts")
        self.screen("demo/db")
        self.launch(*self.tab, "infisical_pam", "path=demo/other")
        again = self.launch(*self.tab, "infisical_pam_accounts")
        self.assertTrue(again["reused"])
        self.assertEqual(first["block_id"], again["block_id"])

    def test_quick_connect(self):
        original = self.launch("infisical_pam", "path=demo/bastion")
        self.screen("Duration")
        layer = self.launch(*self.tab, "infisical_quick_connect")
        self.assertIn("layer_id", layer)
        self.screen("demo/db")
        self.rex("send", *self.tab, "postgres")
        self.screen("Proxy + Shell")
        self.rex("send-key", *self.tab, "enter")
        for _ in range(60):
            blocks = self.rex("block", "ls", "-s", original["session_id"])
            if "Local client" in blocks and "PAM quick connect" not in blocks:
                break
            time.sleep(0.05)
        self.assertIn("Local client", blocks)
        self.assertNotIn("PAM quick connect", blocks)
        self.tab = ["-s", original["session_id"], "-b", original["block_id"]]
        self.assertNotIn("STUB_DONE", self.screen("Duration"))

    def test_quick_escape(self):
        original = self.launch("infisical_pam", "path=demo/bastion")
        self.screen("Duration")
        self.launch(*self.tab, str(self.plugin / "quick.lua"), "--action", "infisical_quick_connect")
        self.screen("demo/db")
        self.rex("send-key", *self.tab, "escape")
        for _ in range(40):
            blocks = self.rex("block", "ls", "-s", original["session_id"])
            if "PAM quick connect" not in blocks:
                break
            time.sleep(0.05)
        self.assertNotIn("PAM quick connect", blocks)
        self.assertNotIn("PAM · demo/db", self.rex("window", "ls", "-s", original["session_id"]))

    def test_native_selection(self):
        # Let builds with rex.ui validate the menu before simulating the Mac click.
        original = self.launch("infisical_pam", "path=demo/bastion")
        script = self.plugin / "picker.lua"
        script.write_text(f'''
local native_pick = rex.ui and rex.ui.pick
rex.ui = {{ pick = function(menu)
  if native_pick then
    local answer, why = native_pick(menu)
    assert(not answer and (why == "no_client" or why == "unsupported"), tostring(why))
  end
  assert(#menu.items == 3)
  assert(menu.items[1].detail == "Direct · MFA")
  assert(menu.items[2].title == "demo/db")
  assert(menu.items[2].subtitle == "postgres · Proxy + Shell")
  assert(menu.items[3].subtitle == "postgres · Proxy + psql")
  return menu.items[3].id
end }}
dofile("{self.plugin}/quick.lua")
''')
        tab = self.launch(*self.tab, str(script), "--origin", "palette",
                          "--action", "infisical_quick_connect")
        self.assertIn("client_block_id", tab)
        self.assertEqual(original["session_id"], tab["session_id"])
        self.assertIn("sandbox", self.screen("Duration"))

    def test_cancel(self):
        self.launch("infisical_pam", "path=demo/bastion")
        self.screen("Duration")
        self.rex("send-key", *self.tab, "ctrl+c")
        self.assertNotIn("STUB_DONE", self.screen("Cancelled"))

    def test_reject_flags(self):
        self.launch("infisical_pam")
        self.screen("Search")
        self.rex("send-key", *self.tab, "ctrl+p")
        self.answer("Enter a folder", "--help")
        self.rex("send-key", *self.tab, "ctrl+p")
        self.assertNotIn("STUB_DONE", self.screen("Search"))

    def test_unavailable(self):
        self.launch("infisical_pam")
        self.answer("Search", "locked")
        self.screen("Unavailable for launch")
        self.rex("send-key", *self.tab, "ctrl+r")
        self.assertIn("demo/bastion", self.screen("3 / 3"))

    def test_filters_refresh_and_switcher(self):
        self.launch("infisical_pam_accounts")
        self.screen("demo/bastion")
        self.rex("send-key", *self.tab, "ctrl+b")
        self.screen("Folders & resource types")
        self.rex("send-key", *self.tab, "down")
        self.rex("send-key", *self.tab, "space")
        self.screen("[x] Folder")
        self.rex("send-key", *self.tab, "enter")
        self.rex("send", *self.tab, "pstgrs")
        self.screen("Fuzzy match")
        self.rex("send-key", *self.tab, "ctrl+r")
        self.assertIn("pstgrs", self.screen("1 / 3"))
        self.rex("send-key", *self.tab, "ctrl+o")
        self.screen("Switch profile")
        self.rex("send-key", *self.tab, "escape")
        self.screen("pstgrs")

    def test_managed_registry(self):
        tab = self.launch("infisical_pam", "path=demo/one", "profile=demo",
                          "account_id=demo-1", "scope=scoped", "proxy=true")
        self.screen("Duration")
        entries=json.loads(self.rex("do",*self.tab,"infisical_managed","--json"))["records"]
        self.assertEqual(entries[0]["block"],tab["block_id"])
        self.assertTrue(entries[0]["proxy"])
        self.assertNotIn("demo/one",str(entries))
        self.rex("send-key",*self.tab,"ctrl+c")
        self.screen("Cancelled")

    def test_invalid_port(self):
        with self.assertRaisesRegex(AssertionError, "65535"):
            self.launch("infisical_pam", "port=65536")


if __name__ == "__main__":
    unittest.main()
