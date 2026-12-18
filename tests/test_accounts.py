import base64
import json
import unittest
from unittest.mock import patch

import accounts


class CatalogTests(unittest.TestCase):
    def test_pagination(self):
        calls = []

        def get(url):
            calls.append(url)
            name = "z" if len(calls) == 1 else "a"
            return {"totalCount": 2, "accounts": [
                dict(name=name, id=name, folderName="demo", accountType="ssh", canLaunch=True)
            ]}

        self.assertEqual([a["path"] for a in accounts.pages(get)], ["demo/a", "demo/z"])
        self.assertTrue(calls[1].endswith("offset=1"))

    def test_incomplete_page(self):
        with self.assertRaises(accounts.CatalogError):
            accounts.pages(lambda _: {"accounts": [], "totalCount": 3})

    def test_unsafe_path_is_not_selectable(self):
        row = accounts.account(dict(folderName="demo", name="bad\x1b[2J", accountType="ssh",
                                    canLaunch=True, description="a\nb"))
        self.assertTrue(row["blocked"])
        self.assertNotIn("\x1b", row["path"])
        self.assertEqual(row["description"], "a b")

    @patch("accounts.http.client.HTTPSConnection")
    @patch("accounts.cli")
    def test_profile_scope_and_redirect(self, cli, https):
        info = "Profile: demo\nOrganization: Test (org)\nDomain: https://example.test"
        payload = base64.urlsafe_b64encode(json.dumps({"organizationId": "org"}).encode()).decode()
        token = "test." + payload.rstrip("=") + ".test"
        cli.side_effect = [info, token]
        https.return_value.getresponse.return_value.status = 302
        with self.assertRaisesRegex(accounts.CatalogError, "302"):
            accounts.load(["--org=org", "--proxy"])
        cli.assert_called_with("user", "get", "token", "--plain", "--org=org", "--profile=demo")
        https.return_value.request.assert_called_once_with(
            "GET", "/api/v1/pam/accounts/accessible?limit=100&offset=0",
            headers={"Authorization": "Bearer " + token})
        cli.side_effect = [info.replace("(org)", "(other)"), token]
        with self.assertRaisesRegex(accounts.CatalogError, "scopes differ"):
            accounts.load([])
        self.assertEqual(https.call_count, 1)

    def test_session_scope_pagination_and_redaction(self):
        pages = []
        def get(path):
            pages.append(path)
            sid = "s" + str(len(pages))
            return {"sessions": [
                dict(id=sid, userId="mine", status="active", accountId="a", folderName="demo",
                     accountName="db", accountType="postgres", actorIp="private", reason="sensitive"),
                dict(id=sid+"other", userId="other", status="active", reason="other reason"),
                dict(id=sid+"ended", userId="mine", status="ended"),
            ], "totalCount": 6}
        rows = accounts.session_pages(get, "mine")
        self.assertEqual([r["id"] for r in rows], ["s1", "s2"])
        self.assertEqual(rows[0]["accountId"], "a")
        self.assertNotIn("private", json.dumps(rows))
        self.assertNotIn("reason", json.dumps(rows))
        self.assertIn("offset=3", pages[-1])
        with self.assertRaises(accounts.CatalogError):
            accounts.session_pages(get, None)

    def test_session_access_denied(self):
        with self.assertRaises(accounts.CatalogError):
            accounts.session_pages(lambda _: {"sessions": [], "totalCount": 10}, "mine")

    @patch("browser.new_tab")
    @patch("accounts.load")
    def test_review_rechecks_scope_and_policy_before_launch(self, load, launch):
        import browser
        value = accounts.account(dict(id="id", name="db", folderName="demo", accountType="postgres",
                                      canLaunch=True, requireReason=True, maxAccessDurationSeconds=1800))
        request = dict(op="open", path="demo/db", type="postgres", mode="Connect", id="id",
                       duration="30m", profile="test", caption="test / org", status="Direct",
                       checks="Reason", maximum=1800, reason="test ticket")
        for row in (dict(value, id="other"), dict(value, blocked="revoked"), dict(value, maximum=600)):
            load.return_value = ("test", "test / org", [row])
            with self.assertRaises(accounts.CatalogError):
                browser.bridge(request)
        load.return_value = ("test", "test / org", [value])
        for changed in (dict(request, reason=""), dict(request, profile="other")):
            with self.assertRaises(accounts.CatalogError):
                browser.bridge(changed)
        launch.assert_not_called()
        launch.return_value = {}
        browser.bridge(request)
        self.assertEqual(launch.call_args.args[0]["reason"], "test ticket")

    @patch("browser.rex_tabs.rex", return_value={"session_id": "rex"})
    @patch("browser.rex_tabs.listing", return_value=[{"id": "local"}])
    @patch("accounts.load", side_effect=accounts.CatalogError("denied"))
    def test_session_history_denied_keeps_local_panes(self, load, listing, rex):
        import browser
        with patch.dict("os.environ", {"REX_BLOCK": "test"}):
            data = browser.bridge(dict(op="panes", dashboard=True))
        self.assertIn("local panes only", data["warning"])
        self.assertEqual(data["rows"], [{"id": "local"}])
