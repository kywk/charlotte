import copy
import json
import os
import pwd
import subprocess
import sys
import tempfile
import unittest
from dataclasses import replace
from pathlib import Path
from unittest.mock import patch

from charlotte.domain import Grant, Intake, IntakeError, read_json, utc_text
from charlotte.logs import MemoryLogSource
from charlotte.replay import FIXTURES
from charlotte.report import view_report
from charlotte.site import Site, load_events
from charlotte.store import CaseStore, RevisionConflict
from charlotte.workflow import investigate


class WorkflowTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.config = read_json(FIXTURES / "replay.json")
        cls.site = Site(cls.config, FIXTURES)
        cls.target = cls.site.target("demo-blue")
        cls.grant = Grant("demo-blue", "engineer", frozenset({"demo-case"}), cls.target.source_repos)
        cls.events = load_events(FIXTURES / "events.json")

    def require_dogstack(self):
        if "CHARLOTTE_BLUE_DOGSTACK_DSN" not in os.environ:
            self.skipTest("請透過 fixtures.dogstack.seed 提供 Dogstack 合成資料庫")

    def resolver(self, config=None):
        self.require_dogstack()
        site = Site(config, FIXTURES) if config is not None else self.site
        return site.resolver(self.target, self.grant, "synthetic-blue-owner")

    def intake(self, when="14:03", target=None, **clues):
        return Intake.create(target or self.target, "demo-case", "E-17", f"2026-01-15T{when}", **clues)

    def docs(self, record):
        return [row["log"]["document_id"] for row in record["timeline"]]

    def test_intake_requires_reliable_timezone_and_rejects_ambiguous_local_clock(self):
        target = replace(self.target, default_timezone=None)
        with self.assertRaises(IntakeError) as context:
            self.intake(target=target)
        self.assertEqual(context.exception.code, "timezone_required")
        for timestamp, label, code in (
            ("2026-11-01T01:30", "America/New_York", "invalid_timezone"),
            ("2026-03-08T02:30", "America/New_York", "invalid_timezone"),
            ("2026-11-01T01:30+08:00", "America/New_York", "invalid_timezone"),
            ("2026-11-01T01:30+01:99", None, "invalid_time"),
            ("2026-11-01", "+08:00", "invalid_time"),
        ):
            with self.subTest(timestamp=timestamp), self.assertRaises(IntakeError) as caught:
                Intake.create(target, "demo-case", "E-17", timestamp, tz=label)
            self.assertEqual(caught.exception.code, code)
        exact = Intake.create(target, "demo-case", "E-17", "2026-11-01T01:30-05:00", tz="America/New_York")
        self.assertEqual(utc_text(exact.at), "2026-11-01T06:30:00Z")

    def test_truncated_seed_needs_explicit_selection_and_cannot_select_foreign_candidate(self):
        target = replace(self.target, result_limit=1)
        intake = self.intake("14:10", target)
        logs = MemoryLogSource(self.events)
        broad = investigate(target, self.grant, intake, logs)
        self.assertTrue(broad["truncated"])
        candidate, = broad["candidates"]
        self.assertIsNone(broad["selected"])
        selected = investigate(target, self.grant, intake, logs, select=candidate["id"])
        self.assertEqual(selected["selection_basis"], ["operator_selection"])
        self.assertEqual(self.docs(selected), ["C2-first"])
        with self.assertRaises(IntakeError):
            investigate(target, self.grant, intake, logs, select="candidate-from-another-case")

    def test_trace_and_correlation_timeouts_keep_initial_facts(self):
        logs = MemoryLogSource(self.events, faults={"trace": "timeout", "correlation": "timeout"})
        with self.resolver() as resolver:
            record = investigate(self.target, self.grant, self.intake("14:22"), logs, resolver=resolver)
        report = view_report(record, self.target, self.grant)
        self.assertEqual(self.docs(report), ["C3-orphan"])
        self.assertEqual(report["gaps"], ["correlation_timeout", "trace_incomplete", "trace_timeout"])
        self.assertEqual(report["timeline"][0]["source"]["status"], "resolved")

    def test_followup_deduplicates_and_refuses_pivots_and_excess_queries(self):
        data = [replace(event, correlation_id="relay-a") if event.event_id == "c1-timeout"
                else replace(event, correlation_id="relay-b") if event.event_id == "c1-display"
                else event for event in self.events]
        worker = replace(data[0], event_id="worker-a", document_id="worker-a", trace_id="async-worker")

        class Adapter:
            original = None

            def analyze(self, packet, *, timeout):
                lookups = [proposal for proposal in packet["lookups"] if proposal["kind"] == "correlation"]
                first, second = lookups
                current = {event["id"] for event in packet["events"]}
                if self.original is None:
                    self.original = current
                    return {"lookups": [first]}
                new_event, = current - self.original
                return {"lookups": [first, {"kind": "correlation", "event": new_event}, second]}

        target = replace(self.target, followup_limit=1)
        record = investigate(target, self.grant, self.intake(target=target), MemoryLogSource([*data, worker]), model=Adapter())
        self.assertIn("worker-a", self.docs(record))
        self.assertEqual([item["decision"] for item in record["model"]["followups"]],
                         ["executed", "duplicate", "denied", "limit"])
        self.assertEqual([item["values"] for item in record["queries"] if item["kind"] == "correlation"], [["relay-a"]])

    def test_late_model_answer_does_not_start_a_query(self):
        clock = [0.0]

        class Adapter:
            def analyze(self, packet, *, timeout):
                clock[0] += timeout + 1
                return {"lookups": packet["lookups"]}

        with patch("charlotte.workflow.monotonic", side_effect=lambda: clock[0]):
            record = investigate(self.target, self.grant, self.intake(), MemoryLogSource(self.events), model=Adapter())
        self.assertEqual(record["model"]["status"], "deadline")
        self.assertEqual([item["kind"] for item in record["queries"]], ["error_code", "trace"])
        self.assertIn("C1-display", self.docs(record))

    def test_source_is_exact_when_artifact_conflicts_or_locator_digest_is_stale(self):
        event = next(event for event in self.events if event.event_id == "c4-history")
        config = copy.deepcopy(self.config)
        config["dogstack"]["locations"][1]["content_digest"] = "sha256:" + "f" * 64
        with self.resolver(config) as resolver:
            conflict = resolver.resolve(self.target, replace(event, artifact_id="counter-1"), "event-reference")
            stale_locator = resolver.resolve(self.target, event, "event-reference")
        with self.resolver() as resolver:
            code_match = resolver.resolve(self.target, replace(event, symbol=None), "event-reference")
        self.assertEqual(conflict["status"], "no_deployment")
        self.assertEqual(stale_locator["status"], "resolved")
        self.assertEqual(stale_locator["deployments"][0]["snapshot"]["commit"], "2" * 40)
        self.assertEqual(stale_locator["locations"], [])
        self.assertEqual(code_match["locations"][0]["matched_by"], "error_code")

    def test_missing_snapshot_and_repository_denial_leave_no_commit_or_location(self):
        event = next(event for event in self.events if event.event_id == "c4-history")
        with self.resolver() as resolver:
            pending = resolver.resolve(self.target, replace(
                event, timestamp=event.timestamp.replace(hour=8),
                artifact_id="counter-pending", instance_id="blue-pending",
            ), "event-reference")
            unauthorized = resolver.resolve(replace(self.target, source_repos=frozenset()), event, "event-reference")
            absent = resolver.resolve(self.target, replace(event, artifact_id="missing"), "event-reference")
        self.assertEqual(unauthorized, absent)
        self.assertEqual(pending["status"], "pending_snapshot")
        self.assertIsNone(pending["deployments"][0]["snapshot"])
        self.assertEqual(pending["locations"], [])

    def test_cli_refines_saves_and_rechecks_permissions_for_previous_revisions(self):
        self.require_dogstack()
        config = copy.deepcopy(self.config)
        for target in config["targets"].values():
            target["synthetic_events"] = str(FIXTURES / target["synthetic_events"])
        access = {"role": "support", "cases": ["demo-case"]}
        config["readers"] = {pwd.getpwuid(os.getuid()).pw_name: {"demo-blue": access}}
        config["case_db"] = "cases/private.sqlite3"

        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "site.json"

            def call(*args, case="demo-case", target="demo-blue", ok=True):
                path.write_text(json.dumps(config), encoding="utf-8")
                result = subprocess.run([
                    sys.executable, "-B", "-m", "charlotte", "--config", str(path), args[0],
                    "--target", target, "--case", case, *args[1:],
                ], cwd=FIXTURES.parent, capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode, 0 if ok else 2, result.stderr)
                return json.loads(result.stdout if ok else result.stderr)

            first = call("investigate", "--code", "E-17", "--at", "2026-01-15T14:10")
            self.assertEqual(first["revision"], 1)
            self.assertEqual(len(first["candidates"]), 2)
            second = call("investigate", "--reference", "demo-ref-second")
            self.assertEqual(second["revision"], 2)
            self.assertEqual(len(second["candidates"]), 1)
            self.assertNotIn("timeline", second)
            self.assertEqual(call("report", "--revision", "1"), first)

            access.update({"role": "engineer", "source_repos": [["counter", "synthetic/blue-counter"]]})
            self.assertEqual(self.docs(call("report")), ["C2-second"])
            self.assertEqual(call("report")["timeline"][0]["source"]["status"], "resolved")
            access["source_repos"] = []
            self.assertEqual(call("report")["timeline"][0]["source"], {"status": "restricted"})
            self.assertEqual(call("report", target="demo-green", ok=False)["error"], "denied")
            self.assertEqual(call("report", case="different-case", ok=False)["error"], "denied")

            del config["targets"]["demo-blue"]["synthetic_events"]
            outage = call("investigate")
            self.assertEqual((outage["revision"], outage["search_status"]), (3, "unavailable"))
            self.assertEqual(self.docs(call("report", "--revision", "2")), ["C2-second"])
            config["targets"]["demo-blue"]["services"] = ["counter"]
            config["targets"]["demo-blue"]["source_repos"] = [["counter", "synthetic/blue-counter"]]
            self.assertEqual(call("report", ok=False)["error"], "denied")

    def test_retry_storage_keeps_existing_revision_on_concurrent_update(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "cases.sqlite3"
            case = {"scope": {"target": "demo-blue"}, "intake": {"case_id": "demo-case"}, "trace": 1}
            with CaseStore(path, writable=True) as one, CaseStore(path, writable=True) as two:
                self.assertEqual(one.append(case, previous=None), 1)
                self.assertEqual(two.get("demo-blue", "demo-case"), (1, case))
                newer = {**case, "trace": 2}
                self.assertEqual(one.append(newer, previous=1), 2)
                with self.assertRaises(RevisionConflict):
                    two.append({**case, "trace": 3}, previous=1)
                self.assertEqual(two.get("demo-blue", "demo-case"), (2, newer))
                self.assertEqual(two.get("demo-blue", "demo-case", 1), (1, case))
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
