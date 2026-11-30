import io
import json
import unittest
from dataclasses import replace
from urllib.error import HTTPError, URLError

from charlotte.domain import Scope, Search, parse_timestamp
from charlotte.logs import ElkLogSource, ElkTransport


FIELD_MAP = {
    "timestamp": "@timestamp", "event_id": "event.id", "environment": "deploy.env",
    "application": "app.id", "service": "service.name", "error_code": "error.code.keyword",
    "trace_id": "trace.id", "correlation_id": "relay.id", "reference": "screen.ref", "screen": "screen.name",
}


def event(name, *, at="2026-01-15T06:03:00Z", app="checkout", service="counter", version="CHECKOUT_FAILED"):
    return {
        "_id": name, "_index": "demo-index-00001",
        "fields": {
            "event.id": [name], "@timestamp": [at], "deploy.env": ["sandbox"], "app.id": [app],
            "service.name": [service], "error.code.keyword": [version], "trace.id": ["same-trace"],
            "relay.id": ["same-correlation"], "screen.name": ["panel"], "screen.ref": ["screen-ref"],
        },
        "_source": {"message": "SYNTHETIC-PRIVATE-MESSAGE"},
    }


def payload(hits, *, timed_out=False, failed=0, total=None):
    return {
        "timed_out": timed_out, "_shards": {"failed": failed},
        "hits": {"total": {"relation": "eq", "value": len(hits) if total is None else total}, "hits": hits},
    }


class FakeOpener:
    def __init__(self, data):
        self.data = data
        self.calls = []

    def open(self, request, *, timeout):
        self.calls.append((request, timeout))
        if isinstance(self.data, Exception):
            raise self.data
        return io.BytesIO(json.dumps(self.data).encode())


class ElkTests(unittest.TestCase):
    def setUp(self):
        self.scope = Scope("demo", "sandbox", "checkout", ("counter", "inventory"))
        self.query = Search(self.scope, parse_timestamp("2026-01-15T06:02:00Z"),
                            parse_timestamp("2026-01-15T06:04:00Z"), 3, "error_code", ("CHECKOUT_FAILED",),
                            "counter", "panel", "screen-ref")

    def source(self, data, *, fields=FIELD_MAP, key="ZmljdGlvbmFsLWtleQ=="):
        opener = FakeOpener(data)
        transport = ElkTransport("https://elk.example.test", key, opener=opener)
        return ElkLogSource(self.scope, ["demo-alias"], fields, transport), opener

    def test_https_transport_uses_exact_read_filters_and_projects_normalized_fields(self):
        source, opener = self.source(payload([event("first")]))
        result = source.search(self.query, timeout=1.25)
        self.assertEqual(result.status, "complete")
        self.assertEqual([item.event_id for item in result.events], ["first"])
        self.assertNotIn("SYNTHETIC-PRIVATE", repr(result))
        (request, timeout), = opener.calls
        self.assertEqual(timeout, 1.25)
        self.assertEqual(request.full_url, "https://elk.example.test/demo-alias/_search?allow_partial_search_results=false")
        self.assertEqual(request.get_method(), "POST")
        self.assertTrue(request.get_header("Authorization").startswith("ApiKey "))
        body = json.loads(request.data)
        self.assertFalse(body["_source"])
        self.assertNotIn("message", body["fields"])
        self.assertEqual(body["sort"], [{"@timestamp": "asc"}, {"event.id": "asc"}])
        self.assertEqual((body["size"], body["track_total_hits"], body["timeout"]), (4, 4, "1250ms"))
        self.assertEqual(body["query"]["bool"]["filter"], [
            {"terms": {"error.code.keyword": ["CHECKOUT_FAILED"]}},
            {"terms": {"screen.name": ["panel"]}}, {"terms": {"screen.ref": ["screen-ref"]}},
            {"terms": {"deploy.env": ["sandbox"]}}, {"terms": {"app.id": ["checkout"]}},
            {"terms": {"service.name": ["counter"]}},
            {"range": {"@timestamp": {"gte": "2026-01-15T06:02:00Z", "lt": "2026-01-15T06:04:00Z"}}},
        ])

    def test_response_rechecks_scope_window_selector_and_deduplicates_documents(self):
        matching = event("inside", at="2026-01-15T06:02:00Z")
        query = replace(self.query, limit=10)
        source, _ = self.source(payload([
            event("green", app="other-checkout"), event("foreign", service="foreign"),
            event("outside", at="2026-01-15T06:04:00Z"), event("wrong-code", version="OTHER"),
            {**matching, "_index": "demo-index-00002"}, matching,
        ]))
        result = source.search(query, timeout=1)
        self.assertEqual(result.status, "partial")
        self.assertEqual([item.event_id for item in result.events], ["inside"])
        self.assertEqual(result.events[0].index, "demo-index-00001")

    def test_truncation_and_backend_states_are_distinct(self):
        for data, expected, truncated in (
            (payload([]), "empty", False),
            (payload([event("partial")], timed_out=True, total=25), "timeout", True),
            (payload([event("partial")], failed=1), "partial", False),
            (payload([event(str(i)) for i in range(4)]), "complete", True),
            (payload([event("inconsistent")], total=2), "partial", False),
            (URLError(TimeoutError()), "timeout", False),
            (HTTPError("https://elk.example.test", 504, "timeout", {}, io.BytesIO()), "timeout", False),
            (HTTPError("https://elk.example.test", 403, "denied", {}, io.BytesIO()), "unavailable", False),
        ):
            with self.subTest(expected=expected, truncated=truncated):
                source, _ = self.source(data)
                result = source.search(self.query, timeout=1)
                self.assertEqual((result.status, result.truncated), (expected, truncated))
                self.assertLessEqual(len(result.events), self.query.limit)

    def test_scope_and_missing_mapping_fail_before_request(self):
        source, opener = self.source(payload([]), fields={k: v for k, v in FIELD_MAP.items() if k != "reference"})
        self.assertEqual(source.search(self.query, timeout=1).status, "unsupported")
        different_scope = Scope("other", "sandbox", "checkout", ("counter",))
        self.assertEqual(source.search(replace(self.query, scope=different_scope), timeout=1).status, "unavailable")
        self.assertEqual(opener.calls, [])

    def test_rejects_wildcards_mixed_endpoint_and_missing_key(self):
        for origin in ("http://elk.example.test", "https://user@elk.example.test", "https://elk.example.test/_all"):
            with self.subTest(origin=origin), self.assertRaises(ValueError):
                ElkTransport(origin, None)
        for alias in ("*", "abc-*", "_all", "prod:a", "a,b", "../prod"):
            with self.subTest(alias=alias), self.assertRaises(ValueError):
                ElkLogSource(self.scope, [alias], FIELD_MAP, object())
        source, opener = self.source(payload([]), key=None)
        self.assertEqual(source.search(self.query, timeout=1).status, "unavailable")
        self.assertEqual(opener.calls, [])
