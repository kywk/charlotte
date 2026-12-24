"""Synthetic collector and controlled publisher for C57."""
import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from deploy.husky.broker import IMAGE, deliver


class Handoff(unittest.TestCase):
    def test_approved_run(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            policy = root / "policy"
            policy.write_bytes(b"{}")
            source = dict(workspace="w", board="b", line="l", stage="s", run="r", step="step",
                          version="1", image=IMAGE, event="deployment.succeeded", status="succeeded")
            grant = dict(enabled=True, source=source, policy=str(policy), action="release", proof="release",
                         sha256=hashlib.sha256(policy.read_bytes()).hexdigest())
            calls = []

            def publisher(action, *_):
                calls.append(action)
                return {"status": "complete"}

            def post(raw=b'{"job":"demo"}', **changes):
                return deliver(raw, source | changes, {"demo": grant}, root / "state", publisher)

            self.assertEqual(post(), "complete")
            self.assertEqual(post(), "replayed")
            for event in (dict(status="failed"), dict(board="other"), dict(image="latest"),
                          dict(raw=b"x"*513), dict(raw=b'{"job":"demo","dsn":"bad"}')):
                with self.assertRaises(ValueError):
                    post(**event)
            source["event"] = "test"
            with self.assertRaises(ValueError):
                post()
            grant["action"] = "verify"
            post()
            grant["enabled"] = False
            with self.assertRaises(ValueError):
                post()
            self.assertEqual(calls, ["release", "verify"])
