import json
import os
import unittest

from charlotte.replay import replay
from charlotte.report import evidence_ids


class ReplayTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not {"CHARLOTTE_BLUE_DOGSTACK_DSN", "CHARLOTTE_GREEN_DOGSTACK_DSN"} <= os.environ.keys():
            raise unittest.SkipTest("請透過 fixtures.dogstack.seed 提供 Dogstack 合成資料庫")
        cls.runs = {item["variant"]: item for item in replay("all")}

    def report(self, variant):
        return self.runs[variant]["report"]

    def test_c1_orders_scoped_events_and_cites_exact_source_and_counterevidence(self):
        report = self.report("unique")
        self.assertEqual(report["intake"]["reported_at"], "2026-01-15T14:03")
        self.assertEqual(report["intake"]["timezone"], "+08:00")
        self.assertEqual(report["intake"]["at"], "2026-01-15T06:03:00Z")
        self.assertEqual([item["trace_id"] for item in report["candidates"]], ["trace-c1"])
        timeout, success, display = report["timeline"]
        self.assertEqual([row["log"]["document_id"] for row in report["timeline"]],
                         ["C1-upstream-timeout", "C1-upstream-success", "C1-display"])
        self.assertEqual([row["service"] for row in report["timeline"]], ["inventory", "inventory", "counter"])
        location, = display["source"]["locations"]
        self.assertEqual((location["commit"], location["file"], location["line"]), ("2" * 40, "src/panel.py", 28))
        hypothesis, = report["hypotheses"]
        self.assertIn(timeout["id"], hypothesis["support"])
        self.assertIn(display["id"], hypothesis["support"])
        self.assertEqual(hypothesis["against"], [success["id"]])
        self.assertLessEqual(set(hypothesis["support"]), evidence_ids(report["timeline"]))

    def test_c2_preserves_candidates_and_explains_reference_selection(self):
        broad, narrowed = self.report("ambiguous"), self.report("reference")
        self.assertIsNone(broad["selected"])
        self.assertEqual(broad["timeline"], [])
        self.assertEqual({hit["nearest_offset_seconds"] for hit in broad["candidates"]}, {-9, 9})
        self.assertEqual(narrowed["selection_basis"], ["reference", "unique_match"])
        self.assertEqual([hit["trace_id"] for hit in narrowed["candidates"]], ["trace-c2-second"])
        self.assertIn(narrowed["selected"], {hit["id"] for hit in broad["candidates"]})

    def test_c3_separates_empty_timeout_offline_and_missing_link(self):
        for variant, status in (("empty", "empty"), ("timeout", "timeout"), ("offline", "unavailable")):
            with self.subTest(variant=variant):
                report = self.report(variant)
                self.assertEqual(report["search_status"], status)
                self.assertEqual(report["candidates"], [])
                self.assertEqual(report["gaps"], [f"search_{status}"])
        broken = self.report("broken")
        self.assertEqual(broken["gaps"], ["correlation_no_new_events", "trace_incomplete"])
        self.assertEqual([event["log"]["document_id"] for event in broken["timeline"]], ["C3-orphan"])
        self.assertEqual([query["kind"] for query in broken["queries"]], ["error_code", "trace", "correlation"])
        self.assertEqual(broken["queries"][-1]["values"], ["relay-missing"])
        recovered = self.report("correlated")
        self.assertEqual(recovered["gaps"], [])
        self.assertEqual([event["via"] for event in recovered["timeline"]], ["correlation", "error_code"])

    def test_c4_preserves_rollback_history_and_canary_ambiguity(self):
        historical, = self.report("rollback")["timeline"]
        self.assertEqual(historical["source"]["status"], "resolved")
        self.assertEqual(historical["source"]["locations"][0]["commit"], "2" * 40)
        historical_deployment, = historical["source"]["deployments"]
        self.assertEqual(
            {key: historical_deployment[key] for key in ("artifact", "instance", "release", "from", "until")},
            {"artifact": "counter-2", "instance": "blue-primary",
             "release": "counter-second",
             "from": "2026-01-15T05:45:00Z", "until": "2026-01-15T06:37:00Z"},
        )
        overlap, = self.report("parallel")["timeline"]
        self.assertEqual(overlap["source"]["status"], "ambiguous")
        self.assertEqual({version["snapshot"]["commit"] for version in overlap["source"]["deployments"]},
                         {"1" * 40, "3" * 40})
        self.assertEqual([version["release"] for version in overlap["source"]["deployments"]],
                         ["counter-rollback", "counter-canary"])
        self.assertEqual(overlap["source"]["locations"], [])
        exact, = self.report("version_hint")["timeline"]
        self.assertEqual(exact["source"]["status"], "resolved")
        self.assertEqual(exact["source"]["locations"][0]["commit"], "3" * 40)

    def test_c5_offline_model_keeps_evidence_and_rejects_cross_case_tool_use(self):
        offline, hostile = self.report("model_offline"), self.report("cross_case")
        self.assertEqual(offline["model"]["status"], "unavailable")
        self.assertEqual(offline["timeline"], hostile["timeline"])
        self.assertEqual(offline["hypotheses"], hostile["hypotheses"])
        self.assertFalse(any(query["kind"] == "correlation" for query in hostile["queries"]))
        self.assertEqual([action["decision"] for action in hostile["model"]["followups"]], ["denied", "denied", "duplicate"])

    def test_c6_projections_isolate_scope_and_mask_identifiers(self):
        support = {run["variant"]: run for run in replay("C6", view="support")}
        for variant, other in (("blue", "green"), ("green", "blue")):
            with self.subTest(variant=variant):
                run = self.runs[variant]
                report = run["report"]
                self.assertEqual(len(report["candidates"]), 1)
                event, = report["timeline"]
                self.assertEqual(event["log"]["document_id"], f"C6-{variant}-document")
                self.assertEqual(event["source"]["locations"][0]["repo"], f"synthetic/{variant}-counter")
                self.assertNotIn(f"{other}-counter", json.dumps(report))
                self.assertNotIn(f"{other}-document", json.dumps(report))
                self.assertNotIn(f"SYNTHETIC-PRIVATE-{variant.upper()}-MESSAGE", json.dumps(report))
                self.assertNotIn(f"SYNTHETIC-PRIVATE-{variant.upper()}-KEY", json.dumps(report))
                model, = run["model_input"]
                masked, = model["events"]
                self.assertEqual(masked["id"], event["id"])
                self.assertEqual(masked["identifiers"]["correlation_id"], "[REDACTED]")
                for view in (model, support[variant]):
                    serialized = json.dumps(view)
                    for hidden in ("SYNTHETIC-PRIVATE", "document", "counter", "src/", "snapshot_ref"):
                        self.assertNotIn(hidden, serialized)
                self.assertNotIn("timeline", support[variant]["report"])
                self.assertNotIn("model_input", support[variant])
        self.assertNotEqual(self.report("blue")["selected"], self.report("green")["selected"])

    def test_replay_is_reproducible(self):
        self.assertEqual({item["variant"]: item for item in replay("all")}, self.runs)
