import copy
import io
import json
import os
import sqlite3
import tempfile
import unittest
from contextlib import ExitStack
from dataclasses import replace
from datetime import datetime, timedelta, timezone
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.parse import unquote, urlsplit

from charlotte.__main__ import _case_command, _parser
from charlotte.background import publish_result
from charlotte.domain import IntakeError, read_json, utc_text
from charlotte.gateway import GatewayError
from charlotte.logs import MemoryLogSource
from charlotte.replay import FIXTURES
from charlotte.site import Site, load_events
from charlotte.store import CaseStore, RevisionConflict


BLUE = "synthetic-blue-owner"
GREEN = "synthetic-green-owner"
SUPPORT = "synthetic-blue-support"
CASE_ID = "demo-incident"
KEYS = {
    "CHARLOTTE_BLUE_PROJECT_KEY": "gw_project_example_blue",
    "CHARLOTTE_GREEN_PROJECT_KEY": "gw_project_example_green",
}


class _Response(io.BytesIO):
    def __init__(self, status, document):
        super().__init__(json.dumps(document).encode())
        self.status = status


class _Corgi:
    def __init__(self, test):
        self.test = test
        self.calls = []
        self.receipts = {}
        self.tasks = {}
        self.lose_next_post = False
        self.offline = False
        self.on_read = None

    def open(self, request, *, timeout):
        path = urlsplit(request.full_url)
        headers = {key.lower(): value for key, value in request.header_items()}
        user = headers["x-gateway-user-id"]
        project = {f"Bearer {key}": f"charlotte-{tenant}" for tenant, key in
                   zip(("blue", "green"), KEYS.values())}[headers["authorization"]]
        self.calls.append((path.path, project, user, request.data))
        self.test.assertEqual((path.scheme, path.netloc, path.query), ("https", "corgi.example.test", ""))
        self.test.assertEqual(timeout, 5)
        if self.offline:
            raise OSError("synthetic outage")
        if request.get_method() == "POST":
            self.test.assertEqual(path.path, "/v1/tasks")
            self.test.assertEqual(headers["content-type"], "application/json")
            body = json.loads(request.data)
            self.test.assertEqual(set(body), {"workspace_id", "agent_id", "input", "idempotency_key"})
            self.test.assertEqual(body["idempotency_key"], body["input"]["operation_id"])
            key = project, body["idempotency_key"]
            if key in self.receipts:
                task_id, original_user, data = self.receipts[key]
                self.test.assertEqual((original_user, data), (user, request.data))
            else:
                task_id = f"task:synthetic-{len(self.tasks) + 1}"
                self.receipts[key] = (task_id, user, request.data)
                target = "demo-" + project.removeprefix("charlotte-")
                with CaseStore(self.test.db) as store:
                    revision, _ = store.get(target, CASE_ID)
                    _, background = store.background(target, CASE_ID, revision)
                self.test.assertEqual(background["rounds"][-1]["body"], body)
                self.test.assertEqual(background["owner"], user)
                self.tasks[task_id] = {
                    "task_id": task_id, "project_id": project, "workspace_id": body["workspace_id"],
                    "user_id": user, "agent_id": body["agent_id"], "capability": "incident-analysis",
                    "policy_version": 1, "status": "queued", "created_at": self.test.now(),
                    "updated_at": self.test.now(),
                }
            if self.lose_next_post:
                self.lose_next_post = False
                raise TimeoutError("synthetic reply loss after acceptance")
            return _Response(202, {"task_id": task_id})
        self.test.assertEqual(request.get_method(), "GET")
        self.test.assertTrue(path.path.startswith("/v1/tasks/task%3A"))
        task_id = unquote(path.path.rsplit("/", 1)[-1])
        task = self.tasks.get(task_id)
        if not task or (task["project_id"], task["user_id"]) != (project, user):
            raise HTTPError(request.full_url, 404, "missing", {}, io.BytesIO(b'{"error":{"code":"not_found"}}'))
        if self.on_read is not None:
            callback, self.on_read = self.on_read, None
            callback()
        return _Response(200, task)

    def transition(self, task_id, status, *, result_ref=None):
        task = self.tasks[task_id]
        task.update(status=status, updated_at=self.test.now())
        if status != "queued":
            task["attempt"] = {
                "attempt_id": "attempt-" + task_id.rsplit("-", 1)[-1], "lease_version": 1,
                "node_id": "synthetic-worker", "expires_at": self.test.now(30),
            }
        if result_ref is not None:
            task["result_ref"] = result_ref

    def finish(self, task_id, answer):
        binding = self.tasks[task_id]
        self.transition(task_id, "succeeded")
        _, _, data = next(receipt for receipt in self.receipts.values() if receipt[0] == task_id)
        assignment = {**binding, **binding["attempt"], "input": json.loads(data)["input"]}
        with CaseStore(self.test.db, writable=True) as store:
            ref = publish_result(store, assignment, answer)
            self.test.assertEqual(publish_result(store, assignment, answer), ref)
        binding["result_ref"] = ref
        return ref


class BackgroundTests(unittest.TestCase):
    def setUp(self):
        if not {"CHARLOTTE_BLUE_DOGSTACK_DSN", "CHARLOTTE_GREEN_DOGSTACK_DSN"} <= os.environ.keys():
            self.skipTest("請透過 fixtures.dogstack.seed 提供 Dogstack 合成資料庫")
        self.context = ExitStack()
        self.addCleanup(self.context.close)
        test_root = FIXTURES.parent / ".local"
        test_root.mkdir(mode=0o700, exist_ok=True)
        folder = self.context.enter_context(tempfile.TemporaryDirectory(prefix="gateway-tests-", dir=test_root))
        self.db = Path(folder) / "cases.sqlite3"
        self.config_path = Path(folder) / "site.json"
        self.config = read_json(FIXTURES / "gateway-site.json")
        self.config["case_db"] = self.db.name
        for target in self.config["targets"].values():
            target["synthetic_events"] = str(FIXTURES / target["synthetic_events"])
        self.clock = datetime(2026, 1, 15, 8, tzinfo=timezone.utc).timestamp()
        self.gateway = _Corgi(self)
        self.context.enter_context(patch.dict(os.environ, KEYS))
        self.context.enter_context(patch("charlotte.gateway.build_opener", return_value=self.gateway))
        self.context.enter_context(patch("charlotte.background.time", side_effect=lambda: self.clock))

    def now(self, offset=0):
        return utc_text(datetime.fromtimestamp(self.clock + offset, timezone.utc))

    def call(self, *args, principal=BLUE, target="demo-blue", case=CASE_ID):
        self.config_path.write_text(json.dumps(self.config), encoding="utf-8")
        with patch("charlotte.__main__.pwd.getpwuid", return_value=SimpleNamespace(pw_name=principal)):
            return _case_command(_parser().parse_args([
                "--config", str(self.config_path), args[0], "--target", target, "--case", case, *args[1:],
            ]))

    def intake(self, when="14:03", *options, **identity):
        return self.call("investigate", "--code", "E-17", "--at", f"2026-01-15T{when}", *options, **identity)

    def packet(self, index=-1):
        return json.loads(self.gateway.calls[index][3])["input"]["evidence"]

    @staticmethod
    def model_hypotheses(report):
        return [item for item in report["hypotheses"] if item["origin"] == "model"]

    def test_c7_loss_restart_deduplication_and_case_budget(self):
        events = load_events(FIXTURES / "events.json")
        events = [replace(event, correlation_id="relay-one") if event.event_id == "c1-timeout"
                  else replace(event, correlation_id="relay-two") if event.event_id == "c1-display"
                  else event for event in events]
        worker = replace(events[0], event_id="async-one", document_id="async-one", trace_id="async-worker")
        searches = []

        class Logs(MemoryLogSource):
            def search(self, query, *, timeout):
                searches.append(query)
                return super().search(query, timeout=timeout)

        logs = Logs([*events, worker])
        self.context.enter_context(patch.object(Site, "logs", return_value=logs))
        report = self.intake()
        self.assertEqual(report["background"]["status"], "pending")
        self.assertEqual(len(report["timeline"]), 3)
        self.assertEqual(self.gateway.calls, [])
        self.assertEqual(self.call("report"), report)
        with self.assertRaises(PermissionError):
            self.call("advance", principal=SUPPORT)

        self.gateway.lose_next_post = True
        self.assertEqual(self.call("advance")["background"]["status"], "unavailable")
        self.assertEqual(self.call("advance")["background"]["status"], "submitted")
        self.assertEqual(self.gateway.calls[0], self.gateway.calls[1])
        first, = self.gateway.tasks
        packet = self.packet()
        self.assertIn("[REDACTED]", json.dumps(packet))
        for hidden in ("relay-one", "trace-c1", "src/", CASE_ID, BLUE):
            self.assertNotIn(hidden, json.dumps(packet))
        correlation_one, correlation_two = [lookup for lookup in packet["lookups"] if lookup["kind"] == "correlation"]
        self.assertEqual(self.call("advance")["background"]["status"], "queued")
        self.clock += 2
        self.gateway.transition(first, "running")
        self.assertEqual(self.call("advance")["background"]["status"], "running")
        self.clock += 3
        self.gateway.finish(first, {
            "lookups": [correlation_one, correlation_one],
            "hypotheses": [{"statement": "上游事件可能影響原請求。", "support": [correlation_one["event"]], "against": []}],
        })
        with patch.object(CaseStore, "save_background", side_effect=OSError("process stopped before saving the round")):
            with self.assertRaises(OSError):
                self.call("advance")
        report = self.call("advance")
        self.assertEqual(report["background"]["status"], "pending")
        first_round, second_round = report["background"]["rounds"]
        self.assertEqual((first_round["submission_retries"], first_round["queue_ms"], first_round["execution_ms"]),
                         (1, 2000, 3000))
        self.assertEqual([item["decision"] for item in first_round["followups"]], ["executed", "duplicate"])
        self.assertEqual(len(report["timeline"]), 4)
        self.assertTrue(self.model_hypotheses(report))
        self.assertGreaterEqual(first_round["timings"]["source_query_ms"], 0)
        self.assertGreaterEqual(report["timings"]["version_resolution_ms"], 0)
        self.assertEqual(second_round["round"], 2)

        self.call("advance")
        second = next(task for task in self.gateway.tasks if task != first)
        first_input = json.loads(self.gateway.calls[0][3])["input"]
        second_input = json.loads(self.gateway.calls[-1][3])["input"]
        self.assertEqual(second_input["deadline"], first_input["deadline"])
        self.assertNotEqual(second_input["operation_id"], first_input["operation_id"])
        self.gateway.finish(second, {"lookups": [correlation_one, correlation_two]})
        report = self.call("advance")
        self.assertEqual(report["background"]["status"], "complete")
        self.assertEqual([item["decision"] for item in report["background"]["rounds"][1]["followups"]],
                         ["duplicate", "limit"])
        newer = self.call("investigate")
        self.assertEqual(newer["revision"], 2)
        self.call("advance")
        third = list(self.gateway.tasks)[-1]
        self.gateway.finish(third, {"lookups": [correlation_two]})
        report = self.call("advance")
        self.assertEqual(report["background"]["rounds"][0]["followups"][0]["decision"], "limit")
        self.assertEqual([query.values for query in searches if query.kind == "correlation"], [("relay-one",)])
        support = self.call("report", "--revision", "1", principal=SUPPORT)
        self.assertEqual(support["background"], {"status": "complete"})
        for hidden in ("timeline", "hypotheses", "timings"):
            self.assertNotIn(hidden, support)

    def test_c7_late_poll_recovers_the_same_receipt_without_new_queries(self):
        self.intake("14:50")
        self.gateway.lose_next_post = True
        self.call("advance")
        first, = self.gateway.tasks
        packet = self.packet()
        self.clock += 3
        proposal, = [item for item in packet["lookups"] if item["kind"] == "correlation"]
        self.gateway.finish(first, {"lookups": [proposal]})
        self.clock += 60
        self.call("advance")
        report = self.call("advance")
        self.assertEqual(len(self.gateway.tasks), 1)
        self.assertEqual(report["background"]["rounds"][0]["followups"][0]["decision"], "deadline")
        self.assertFalse(any(item["kind"] == "correlation" for item in report["queries"]))
        self.assertIsNone(report["background"]["rounds"][0]["execution_ms"])

    def test_c8_candidate_switch_during_poll_and_current_repo_grants(self):
        broad = self.intake("14:10")
        candidates = sorted(broad["candidates"], key=lambda item: item["nearest_offset_seconds"])
        first = self.call("investigate", "--select", candidates[0]["id"])
        self.call("advance")
        old_task, = self.gateway.tasks
        old_event, = self.packet()["events"]
        self.gateway.finish(old_task, {
            "hypotheses": [{"statement": "舊候選假設。", "support": [old_event["id"]], "against": []}],
        })
        self.gateway.on_read = lambda: self.call("investigate", "--select", candidates[1]["id"])
        with self.assertRaises(RevisionConflict):
            self.call("advance")
        old = self.call("report", "--revision", str(first["revision"]))
        self.assertEqual(old["background"]["status"], "superseded")
        self.assertEqual(old["timeline"][0]["log"]["document_id"], "C2-first")
        latest = self.call("report")
        self.assertEqual(latest["timeline"][0]["log"]["document_id"], "C2-second")
        self.assertFalse(self.model_hypotheses(latest))

        self.call("advance")
        new_task = next(task for task in self.gateway.tasks if task != old_task)
        event, = self.packet()["events"]
        location, = event["locations"]
        self.gateway.finish(new_task, {
            "lookups": [{"kind": "trace", "event": old_event["id"]},
                        {"kind": "trace", "event": event["id"], "case": "other-case"}],
            "hypotheses": [
                {"statement": "未知證據。", "support": ["L-not-in-this-round"], "against": []},
                {"statement": "其他候選。", "support": [old_event["id"]], "against": []},
                {"statement": "程式位置。", "support": [location["id"]], "against": []},
            ],
        })

        def revoke():
            self.config["readers"][BLUE]["demo-blue"]["source_repos"] = []
            self.config_path.write_text(json.dumps(self.config), encoding="utf-8")

        self.gateway.on_read = revoke
        report = self.call("advance")
        self.assertEqual(report["timeline"][0]["source"], {"status": "restricted"})
        self.assertFalse(self.model_hypotheses(report))
        round_, = report["background"]["rounds"]
        self.assertEqual(round_["rejected_hypotheses"], 3)
        self.assertEqual([item["decision"] for item in round_["followups"]], ["denied", "denied"])
        self.assertEqual(len(report["queries"]), 2)

    def test_c8_invalid_citations_are_rejected_and_saved_hypotheses_reproject(self):
        self.intake()
        self.call("advance")
        task, = self.gateway.tasks
        event = self.packet()["events"][0]
        self.gateway.finish(task, {
            "hypotheses": [
                {"statement": "程式證據已核對。", "support": [event["locations"][0]["id"]], "against": []},
                {"statement": "未知證據。", "support": ["E-unknown"], "against": []},
            ],
        })
        report = self.call("advance")
        self.assertEqual(len(self.model_hypotheses(report)), 1)
        self.assertEqual(report["background"]["rounds"][0]["rejected_hypotheses"], 1)
        self.config["gateway"]["source_datasets"][1]["snapshots"][1]["content_digest"] = "sha256:" + "0" * 64
        projected = self.call("report")
        self.assertEqual(projected["timeline"][0]["source"], {"status": "restricted"})
        self.assertFalse(self.model_hypotheses(projected))
        self.assertEqual(projected["timeline"][-1]["source"]["status"], "resolved")

    def test_c9_tenant_isolation_shared_snapshot_outage_and_disable(self):
        blue = self.intake("15:03")
        green = self.intake("15:03", principal=GREEN, target="demo-green")
        self.assertNotEqual(blue["selected"], green["selected"])
        for report, tenant in ((blue, "blue"), (green, "green")):
            row, = report["timeline"]
            self.assertEqual(row["log"]["document_id"], f"C6-{tenant}-document")
            location, = row["source"]["locations"]
            self.assertEqual((location["snapshot_ref"], location["commit"]), ("dogstack:counter:" + "2" * 40, "2" * 40))
        self.assertNotIn("background", green)
        self.gateway.offline = True
        fallback = self.call("advance")
        self.assertEqual(fallback["background"]["status"], "unavailable")
        self.assertEqual(fallback["timeline"], blue["timeline"])
        self.assertEqual(self.call("report", principal=SUPPORT)["background"], {"status": "handoff"})
        self.gateway.offline = False
        self.call("advance")
        blue_task, = self.gateway.tasks
        blue_event, = self.packet()["events"]
        blue_ref = self.gateway.finish(blue_task, {
            "hypotheses": [{"statement": "藍色租戶的合成假設。", "support": [blue_event["id"]], "against": []}],
        })
        self.assertTrue(self.model_hypotheses(self.call("advance")))
        site = Site(self.config, self.config_path.parent)
        green_binding = site.bindings["demo-green"]
        with self.assertRaises(GatewayError) as denied:
            site.gateway_client(green_binding).task(GREEN, blue_task, green_binding)
        self.assertEqual(denied.exception.code, "not_found")
        with self.assertRaises(PermissionError):
            self.call("report", principal=GREEN)
        with self.assertRaises(PermissionError):
            self.call("advance", target="demo-green", principal=GREEN, case=blue_task.replace(":", "-"))

        self.config["gateway"]["pilot"] = {"tenant_id": "green", "workspace_id": "green-sandbox"}
        self.call("investigate", principal=GREEN, target="demo-green")
        self.call("advance", principal=GREEN, target="demo-green")
        green_task = next(task for task in self.gateway.tasks if task != blue_task)
        self.assertEqual(self.gateway.tasks[green_task]["agent_id"], self.gateway.tasks[blue_task]["agent_id"])
        self.gateway.transition(green_task, "succeeded", result_ref=blue_ref)
        report = self.call("advance", principal=GREEN, target="demo-green")
        self.assertEqual(report["background"]["status"], "invalid_result")
        self.assertFalse(self.model_hypotheses(report))
        self.assertNotIn(blue_ref, json.dumps(report))

        self.config["gateway"]["pilot"] = None
        calls = len(self.gateway.calls)
        report = self.call("advance")
        self.assertEqual(report["background"]["status"], "disabled")
        self.assertEqual(report["timeline"], blue["timeline"])
        fixed = self.call("investigate")
        self.assertNotIn("background", fixed)
        self.assertEqual(fixed["timeline"], blue["timeline"])
        self.assertEqual(len(self.gateway.calls), calls)
        self.config["gateway"]["source_datasets"][0]["tenant_ids"] = ["blue"]
        green = self.call("investigate", principal=GREEN, target="demo-green")
        self.assertEqual(green["timeline"][0]["source"]["status"], "no_deployment")
        self.assertNotIn("2" * 40, json.dumps(green))

    def test_c9_tool_grant_binds_identity_and_rejects_expiry(self):
        from psycopg import connect

        site = Site(self.config, self.config_path.parent)
        target = site.target("demo-blue")
        event = next(event for event in load_events(FIXTURES / "events.json") if event.event_id == "c1-display")
        task = "task:synthetic-grant"
        now = datetime.now(timezone.utc)
        claims = {"user_id": BLUE, "project": "charlotte-blue", "workspace": "blue-sandbox",
                  "task": task, "expires_at": utc_text(now + timedelta(minutes=5)), "purpose": "ignored"}
        with site.tool_resolver("demo-blue", CASE_ID, claims, task_id=task) as resolver:
            source = resolver.resolve(target, event, "synthetic-event")
            self.assertEqual(source["status"], "resolved")
            self.assertEqual(resolver.reader.purpose, "incident-analysis")
        for change in (
            {"expires_at": utc_text(now - timedelta(seconds=1))},
            {"expires_at": now.replace(tzinfo=None).isoformat()},
            {"task": "task:other"},
            {"user_id": GREEN},
            {"project": "charlotte-green"},
        ):
            with self.subTest(change=change), self.assertRaises(PermissionError):
                site.tool_resolver("demo-blue", CASE_ID, claims | change, task_id=task)
        with self.assertRaises(PermissionError):
            site.tool_resolver("demo-green", CASE_ID, claims, task_id=task)

        # The database independently binds the declared consumer to its own login role.
        foreign_config = copy.deepcopy(self.config)
        foreign_config["dogstack"]["targets"]["demo-blue"]["dsn_env"] = "CHARLOTTE_GREEN_DOGSTACK_DSN"
        swapped = Site(foreign_config, self.config_path.parent)
        with swapped.tool_resolver("demo-blue", CASE_ID, claims, task_id=task) as resolver:
            denied = resolver.resolve(target, event, "synthetic-event")
        with site.resolver(target, site.grant(BLUE, "demo-blue", CASE_ID), BLUE) as resolver:
            absent = resolver.resolve(target, replace(event, artifact_id="missing"), "synthetic-event")
        self.assertEqual(denied, absent)
        with connect(os.environ["CHARLOTTE_TEST_DB_ADMIN_DSN"]) as admin:
            self.assertEqual(admin.execute(
                "SELECT DISTINCT user_id, purpose FROM access_audit WHERE task_id = %s", (task,),
            ).fetchall(), [(BLUE, "incident-analysis")])

    def test_c9_dataset_revocation_hides_already_saved_evidence(self):
        from psycopg import connect

        first = self.intake()
        self.assertTrue(first["timeline"][0]["source"]["locations"])
        site = Site(self.config, self.config_path.parent)
        target = site.target("demo-blue")
        grant = site.grant(BLUE, "demo-blue", CASE_ID)
        event = next(event for event in load_events(FIXTURES / "events.json") if event.event_id == "c1-timeout")
        with connect(os.environ["CHARLOTTE_TEST_DB_ADMIN_DSN"], autocommit=True) as admin:
            binding = ("checkout-blue", "charlotte-blue", "incident-analysis")
            admin.execute("DELETE FROM dataset_reader WHERE (dataset_id, consumer_id, purpose) = (%s, %s, %s)", binding)
            try:
                with site.resolver(target, grant, BLUE) as resolver:
                    denied = resolver.resolve(target, event, "synthetic-event")
                    absent = resolver.resolve(target, replace(event, artifact_id="missing"), "synthetic-event")
                self.assertEqual(denied, absent)
                self.assertEqual(denied["status"], "no_deployment")
                report = self.call("report")
                self.assertEqual(report["timeline"][0]["source"], denied)
                self.assertEqual(report["timeline"][-1]["source"], first["timeline"][-1]["source"])
                self.assertEqual(self.call("advance")["background"]["status"], "access_changed")
                self.assertEqual(self.gateway.calls, [])
            finally:
                admin.execute("INSERT INTO dataset_reader (dataset_id, consumer_id, purpose) VALUES (%s, %s, %s)",
                              binding)

    def test_c9_cancellation_and_failed_execution_keep_fixed_reports(self):
        first = self.intake()
        self.call("advance")
        task, = self.gateway.tasks
        self.gateway.transition(task, "failed")
        self.assertEqual(self.call("advance")["background"]["status"], "failed")
        second = self.call("investigate")
        self.call("advance")
        task = list(self.gateway.tasks)[-1]
        self.gateway.transition(task, "cancelled")
        report = self.call("advance")
        self.assertEqual(report["background"]["status"], "cancelled")
        self.assertEqual(report["timeline"], first["timeline"])
        self.assertEqual(report["timeline"], second["timeline"])

    def test_legacy_case_reads_without_migrating_and_can_receive_new_revision(self):
        gateway = self.config.pop("gateway")
        target_binding = self.config["targets"]["demo-blue"].pop("gateway")
        for owner, target in ((BLUE, "demo-blue"), (SUPPORT, "demo-blue"), (GREEN, "demo-green")):
            self.config["readers"][owner][target].pop("tenant_id")
        legacy = self.intake()
        with sqlite3.connect(self.db) as connection:
            connection.executescript("DROP TABLE case_background; DROP TABLE case_budgets;"
                                     "DROP TABLE case_followups; DROP TABLE background_results;")
        self.assertEqual(self.call("report"), legacy)
        self.config["gateway"] = gateway
        self.config["targets"]["demo-blue"]["gateway"] = target_binding
        for owner in (BLUE, SUPPORT):
            self.config["readers"][owner]["demo-blue"]["tenant_id"] = "blue"
        with self.assertRaises(PermissionError):
            self.call("report")
        self.config["targets"]["demo-blue"]["legacy_tenant_id"] = "blue"
        self.assertEqual(self.call("report"), legacy)
        self.assertEqual(self.call("investigate")["revision"], 2)
        self.assertEqual(self.call("report", "--revision", "1"), legacy)
        with self.assertRaises(IntakeError):
            self.call("report", "--revision", "3")
