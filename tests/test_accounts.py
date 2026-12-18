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


class WorkflowTests(unittest.TestCase):
    def test_history_latest_scoped_decision(self):
        rows = [dict(id="a", folderId="f")]
        def record(user, when, state, **other):
            return dict(requesterId=user, accessType="session", status=state, createdAt=when,
                        requestData={"requestData":{"accountId":"a", "reason":"private"}}, **other)
        events = [record("other", "4", "approved"), record("me","2","rejected"),
                  record("me","1","approved"), dict(record("me","3","approved"),accessType="credentials")]
        def get(url):
            return {"requests":events, "totalCount":len(events)}
        self.assertTrue(accounts.history(get,rows,"me"))
        self.assertEqual(rows[0]["decision"], "Denied")
        self.assertNotIn("private",json.dumps(rows))
        events.append(record("me","5","approved",grantStatus="expired"))
        accounts.history(get,rows,"me")
        self.assertEqual(rows[0]["decision"],"Expired")
        self.assertFalse(accounts.history(lambda _: {},rows,"me"))

    @patch("accounts.http.client.HTTPSConnection")
    @patch("accounts.cli")
    def test_request_once_and_scope(self, cli, https):
        import browser
        info="Profile: demo\nOrganization: Test (org)\nDomain: https://example.test"
        claims=dict(organizationId="org",userId="me")
        token="test."+base64.urlsafe_b64encode(json.dumps(claims).encode()).decode().rstrip("=")+".test"
        cli.side_effect=[info,token]*5
        item=dict(id="id", name="db",folderName="demo", accountType="postgres",canLaunch=True,
                  requiresApproval=True,requireReason=True,maxAccessDurationSeconds=1800)
        from unittest.mock import Mock
        def reply(body):
            return Mock(status=200,read=lambda:json.dumps(body))
        read=reply(dict(accounts=[item],totalCount=1))
        conn=https.return_value
        conn.getresponse.side_effect=[read,read,read,read,reply({"request":{"id":"a"}})]
        meta={}
        accounts.load([],dashboard=meta)
        req=dict(op="request",status="Approval",type="postgres",profile="demo",caption="demo / Test",
                 identity=meta["identity"],path="demo/db",reason="ticket",seconds=900,id="id",checks="Reason",maximum=1800)
        for invalid in (dict(req,identity="stale"),dict(req,seconds=3600)):
            with self.assertRaises(accounts.CatalogError):
                browser.bridge(invalid)
        browser.bridge(req)
        posts=[x for x in conn.request.call_args_list if x.args[0]=="POST"]
        self.assertEqual(len(posts),1)
        self.assertEqual(posts[0].args[1],"/api/v1/pam/access-requests")
        self.assertEqual(json.loads(posts[0].kwargs["body"]),
                         {"accountId":"id","reason":"ticket","duration":"900s","accessType":"session"})

    def test_ambiguous_response_never_retries(self):
        from unittest.mock import Mock
        conn=Mock()
        conn.getresponse.side_effect=TimeoutError()
        with self.assertRaisesRegex(accounts.CatalogError,"unconfirmed"):
            accounts.submit(conn,"mock","demo",900,"test")
        self.assertEqual(conn.request.call_count,1)
