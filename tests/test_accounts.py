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
