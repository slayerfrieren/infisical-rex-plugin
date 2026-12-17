import unittest
from unittest.mock import patch

import rex_tabs


class TabsTests(unittest.TestCase):
    def test_endpoint_requires_one_loopback_listener_owned_by_the_child(self):
        port = dict(pid=12, address="127.0.0.1", port=4123)
        self.assertEqual(rex_tabs.endpoint({"ports": [port]}, 12), "127.0.0.1:4123")
        for report in [
            {"ports": [port], "truncated": True},
            {"ports": [port, dict(port, port=4124)]},
            {"ports": [dict(port, address="0.0.0.0")]},
            {"ports": [dict(port, pid=45)]},
            {"ports": [dict(port, port=True)]},
        ]:
            self.assertEqual(rex_tabs.endpoint(report, 12), "")

    @patch("rex_tabs.rex")
    def test_finished_pane_is_never_reported_as_running(self, rex):
        rex.return_value = {"last_exit": {"code": 0}}
        self.assertEqual(rex_tabs.describe("session", "pane"), ("Finished", ""))
        rex.assert_called_once_with("block", "call", "-s", "session", "-b", "pane", "process")
