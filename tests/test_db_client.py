import os
import unittest
from unittest.mock import patch

import accounts
import db_client as db

PROCESS = {"child": {"name": "infisical", "pid": 37}}
LISTENER = {"ports": [{"pid": 37, "address": "::1", "port": 4567}]}


class ClientTests(unittest.TestCase):
    @patch("db_client.subprocess.run")
    def test_local_listener(self, run):
        run.return_value.returncode = 0
        for address in ("127.0.0.1:1234", "[::1]:9999"):
            run.return_value.stdout = f"p37\nf12\nn{address}\n"
            self.assertEqual(db.local_listener(37), address)
        self.assertIn("-a", run.call_args.args[0])
        self.assertIn("37", run.call_args.args[0])
        for output in ("p42\nn127.0.0.1:1234", "p37\nn*:1234", "p37\nn127.0.0.1:0",
                       "p37\nn127.0.0.1:1234\nn[::1]:1234", "p37\nn127.0.0.1:65536"):
            run.return_value.stdout = output
            self.assertEqual(db.local_listener(37), "")

    @patch("db_client.time.sleep")
    @patch("rex_tabs.rex")
    def test_wait_until_proxy_ready(self, rex, sleep):
        rex.side_effect = [{"child": {"name": "bash"}}, PROCESS, {}, PROCESS, LISTENER, PROCESS]
        self.assertEqual(db.wait_for_proxy("session", "pane"), "[::1]:4567")
        self.assertEqual(sleep.call_count, 2)
        for call in rex.call_args_list:
            self.assertEqual(call.args[:-1], ("block", "call", "-s", "session", "-b", "pane"))

    @patch("rex_tabs.rex")
    def test_abort_when_process_changes(self, rex):
        rex.side_effect = [PROCESS, LISTENER, {"child": {"name": "infisical", "pid": 38}}]
        with self.assertRaisesRegex(accounts.CatalogError, "changed"):
            db.wait_for_proxy("session", "pane")

    @patch("db_client.sys.platform", "darwin")
    @patch("db_client.local_listener")
    @patch("rex_tabs.rex")
    def test_legacy_listener(self, rex, local):
        rex.side_effect = [PROCESS, accounts.CatalogError(), PROCESS]
        local.return_value = "127.0.0.1:5000"
        self.assertEqual(db.wait_for_proxy("s", "b"), "127.0.0.1:5000")
        local.assert_called_once_with(37)

    @patch("rex_tabs.rex")
    def test_bind_to_own_split_or_stop(self, rex):
        proxy = {"block_id": "ours", "label": "PAM proxy"}
        layer = {"blocks": [proxy, {"block_id": "client", "label": "psql"}]}
        other = {"blocks": [dict(proxy, block_id="other"), {"block_id": "unrelated"}]}
        rex.return_value = {"windows": [{"layers": [other]}, {"layers": [layer]}]}
        self.assertEqual(db.proxy_block("session", "client"), "ours")
        layer["blocks"].append({"block_id": "extra"})
        with self.assertRaises(accounts.CatalogError):
            db.proxy_block("session", "client")

    @patch("db_client.os.execve")
    @patch("db_client.shutil.which", return_value=None)
    def test_missing_binary(self, which, execute):
        with self.assertRaisesRegex(SystemExit, "Install redis-cli"):
            db.main("redis-cli")
        execute.assert_not_called()

    def test_commands(self):
        self.assertEqual(db.command("psql", "127.0.0.1:5433"),
                         ["psql", "-X", "-w", "-h", "127.0.0.1", "-p", "5433", "-d", "postgres"])
        self.assertEqual(db.command("redis-cli", "[::1]:1234"), ["redis-cli", "-h", "::1", "-p", "1234"])
        self.assertEqual(db.command("mongosh", "[::1]:4321"),
                         ["mongosh", "--norc", "mongodb://[::1]:4321/?directConnection=true"])
        with self.assertRaises(ValueError):
            db.command("sh", "127.0.0.1:1234")

    @patch.dict(os.environ, {"PGPASSWORD": "fake", "PGHOSTADDR": "other", "REDISCLI_AUTH": "fake",
                             "INFISICAL_TOKEN": "fake", "TERM": "xterm"}, clear=True)
    def test_environment(self):
        self.assertEqual(db.environment(), {"TERM": "xterm", "PGPASSFILE": os.devnull})
