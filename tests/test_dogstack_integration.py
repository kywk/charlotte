import os
import unittest
from dataclasses import replace
from datetime import datetime, timezone

from charlotte.domain import Grant, read_json
from charlotte.replay import FIXTURES
from charlotte.site import Site, load_events


class DogstackIntegrationTests(unittest.TestCase):
    def test_c4_preview_becomes_visible_on_the_same_resolver_after_release(self):
        dsn = os.environ.get("CHARLOTTE_TEST_DB_ADMIN_DSN")
        if not dsn:
            self.skipTest("請透過 fixtures.dogstack.seed 提供 Dogstack 合成資料庫")

        from dogstack.deployment import record_deployment
        from dogstack.store import import_snapshot, promote_snapshot
        from psycopg import connect, sql

        config = read_json(FIXTURES / "replay.json")
        binding = config["dogstack"]["targets"]["demo-blue"]
        binding["environment"] = "replay-c4-publish"
        site = Site(config, FIXTURES)
        target = site.target("demo-blue")
        grant = Grant("demo-blue", "engineer", frozenset({"C4"}), target.source_repos)
        version = read_json(FIXTURES / "dogstack" / "counter-2.json") | {"commit": "6" * 40}
        original = next(event for event in load_events(FIXTURES / "events.json") if event.event_id == "c4-history")
        at = datetime(2026, 1, 15, 8, tzinfo=timezone.utc)
        event = replace(original, timestamp=at, artifact_id="counter-c4-preview")

        with connect(dsn, autocommit=True) as writer:
            role, = writer.execute("SELECT ci_role FROM service WHERE id = 'counter'").fetchone()
            writer.execute(sql.SQL("SET SESSION AUTHORIZATION {}").format(sql.Identifier(role)))
            try:
                preview = import_snapshot(writer, version)
                record_deployment(
                    writer, environment=binding["environment"], service=version["service"],
                    artifact=event.artifact_id, instance=event.instance_id, commit=preview.commit, started_at=at,
                    release="c4-preview",
                )
                record_deployment(
                    writer, environment=binding["environment"], service=version["service"],
                    artifact="counter-c4-parallel", instance="blue-parallel", commit=preview.commit, started_at=at,
                )
                with site.resolver(target, grant, "synthetic-blue-owner") as resolver:
                    waiting = resolver.resolve(target, event, "synthetic-c4-event")
                    self.assertEqual(waiting["status"], "pending_snapshot")
                    self.assertIsNone(waiting["deployments"][0]["snapshot"])
                    promote_snapshot(writer, preview.service, preview.commit)
                    ready = resolver.resolve(target, event, "synthetic-c4-event")
                    self.assertEqual(ready["status"], "resolved")
                    snapshot = ready["deployments"][0]["snapshot"]
                    self.assertEqual(snapshot["content_digest"], preview.content_digest)
                    self.assertEqual(ready["locations"][0]["commit"], preview.commit)
                    parallel = resolver.resolve(
                        target, replace(event, instance_id=None, artifact_id=None), "synthetic-c4-event",
                    )
                    self.assertEqual(parallel["status"], "resolved")
                    self.assertEqual(
                        {(row["artifact"], row["instance"], row["release"]) for row in parallel["deployments"]},
                        {("counter-c4-preview", "blue-primary", "c4-preview"),
                         ("counter-c4-parallel", "blue-parallel", None)},
                    )
                    self.assertEqual(parallel["locations"], ready["locations"])
            finally:
                writer.execute("RESET SESSION AUTHORIZATION")
                # Leave all other replay scenarios independent of this publication.
                writer.execute("DELETE FROM deployment WHERE environment = %s", (binding["environment"],))
