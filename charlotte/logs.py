from __future__ import annotations

import json
import re
from dataclasses import dataclass, fields
from typing import Protocol
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

from .domain import Event, Scope, Search, parse_timestamp, utc_text


@dataclass(frozen=True)
class SearchResult:
    status: str
    events: tuple[Event, ...] = ()
    truncated: bool = False


class LogSource(Protocol):
    def search(self, query: Search, *, timeout: float) -> SearchResult: ...


def event_order(event: Event):
    return event.timestamp, event.event_id, event.index, event.document_id


def checked_result(query: Search, result: SearchResult) -> SearchResult:
    """Apply the same bounds even if a site adapter returns unexpected hits."""
    hits = {}
    status = result.status
    for event in sorted(result.events, key=event_order):
        if not query.matches(event):
            if status in ("complete", "empty"):
                status = "partial"
            continue
        previous = hits.setdefault(event.event_id, event)
        if previous != event and status in ("complete", "empty"):
            prior_fields = {**vars(previous), "index": event.index, "document_id": event.document_id}
            if prior_fields != vars(event):
                status = "partial"
    events = tuple(hits.values())
    truncated = result.truncated or len(events) > query.limit
    if status in ("complete", "empty"):
        status = "complete" if events else "empty"
    return SearchResult(status, events[:query.limit], truncated)


class MemoryLogSource:
    def __init__(self, events, *, faults: dict[str, str] | None = None):
        self.events = tuple(events)
        self.faults = dict(faults or {})

    def search(self, query: Search, *, timeout: float) -> SearchResult:
        if query.kind in self.faults:
            return SearchResult(self.faults[query.kind])
        matches = tuple(event for event in self.events if query.matches(event))
        return checked_result(query, SearchResult("complete", matches))


_MAX_RESPONSE = 2 * 1024 * 1024
_EVENT_FIELDS = {field.name for field in fields(Event)} - {"index", "document_id"}
_REQUIRED_FIELDS = {"event_id", "timestamp", "environment", "application", "service", "error_code"}


def _index_names(indices) -> tuple[str, ...]:
    if not isinstance(indices, (list, tuple)) or not 1 <= len(indices) <= 16:
        raise ValueError("ELK requires a bounded list of explicit index or alias names")
    if any(not isinstance(name, str) or not re.fullmatch(r"[a-z0-9.][a-z0-9._-]{0,254}", name)
           or name in (".", "..") for name in indices):
        raise ValueError("ELK index or alias names must be literal")
    return tuple(sorted(set(indices)))


class _NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class ElkTransport:
    """HTTPS transport restricted to the configured Elasticsearch search endpoint."""

    def __init__(self, endpoint: str, api_key: str | None, *, opener=None):
        url = urlsplit(endpoint)
        if (url.scheme != "https" or not url.hostname or url.username or url.password
                or url.port == 0 or url.path not in ("", "/") or url.query or url.fragment
                or not re.fullmatch(r"[A-Za-z0-9.\-:\[\]]+", url.netloc)):
            raise ValueError("ELK endpoint must be an HTTPS origin")
        self.endpoint = f"https://{url.netloc}"
        self._api_key = api_key
        self._opener = opener if opener is not None else build_opener(_NoRedirect())

    def search(self, indices: tuple[str, ...], body: dict, *, timeout: float) -> dict:
        target = ",".join(_index_names(indices))
        if not self._api_key or not re.fullmatch(r"[A-Za-z0-9+/=_-]+", self._api_key):
            raise OSError("ELK API key is unavailable")
        request = Request(
            f"{self.endpoint}/{target}/_search?allow_partial_search_results=false",
            data=json.dumps(body, separators=(",", ":")).encode(),
            headers={"Authorization": f"ApiKey {self._api_key}", "Content-Type": "application/json"},
            method="POST",
        )
        try:
            with self._opener.open(request, timeout=timeout) as response:
                data = response.read(_MAX_RESPONSE + 1)
        except HTTPError as error:
            with error:
                if error.code in (408, 504):
                    raise TimeoutError("ELK search timed out") from None
                raise OSError("ELK search failed") from None
        except URLError as error:
            if isinstance(error.reason, TimeoutError):
                raise TimeoutError("ELK search timed out") from None
            raise OSError("ELK is unavailable") from None
        if len(data) > _MAX_RESPONSE:
            raise OSError("ELK response exceeded the configured bound")
        payload = json.loads(data)
        if not isinstance(payload, dict):
            raise ValueError("invalid ELK response")
        return payload


class ElkLogSource:
    def __init__(self, scope: Scope, indices, mapping: dict[str, str], transport: ElkTransport):
        self.scope = scope
        self.indices = _index_names(indices)
        self.mapping = dict(mapping)
        self.transport = transport
        if not _REQUIRED_FIELDS <= self.mapping.keys() <= _EVENT_FIELDS:
            raise ValueError("ELK field mapping is missing required fields or includes unsupported fields")
        mapped = tuple(self.mapping.values())
        if any(not isinstance(field, str) or not re.fullmatch(r"[@A-Za-z0-9][@A-Za-z0-9_.-]{0,127}", field)
               for field in mapped) or len(set(mapped)) != len(mapped):
            raise ValueError("ELK field mapping requires distinct literal field names")

    def search(self, query: Search, *, timeout: float) -> SearchResult:
        if query.scope != self.scope or (query.service and query.service not in self.scope.services):
            return SearchResult("unavailable")
        if query.kind not in ("error_code", "trace", "correlation"):
            return SearchResult("unsupported")
        kind_field = {"error_code": "error_code", "trace": "trace_id", "correlation": "correlation_id"}[query.kind]
        mapping = self.mapping
        conditions = {kind_field: query.values}
        if query.screen is not None:
            conditions["screen"] = (query.screen,)
        if query.reference is not None:
            conditions["reference"] = (query.reference,)
        if not conditions.keys() <= mapping.keys():
            return SearchResult("unsupported")
        conditions.update({
            "environment": (self.scope.environment,), "application": (self.scope.application,),
            "service": (query.service,) if query.service else self.scope.services,
        })
        filters = [{"terms": {mapping[field]: list(values)}} for field, values in conditions.items()]
        timestamp = mapping["timestamp"]
        filters.append({"range": {timestamp: {"gte": utc_text(query.start), "lt": utc_text(query.end)}}})
        body = {
            "query": {"bool": {"filter": filters}},
            "_source": False,
            "fields": [
                {"field": field, "format": "strict_date_optional_time_nanos"} if name == "timestamp" else field
                for name, field in sorted(mapping.items())
            ],
            "sort": [{timestamp: "asc"}, {mapping["event_id"]: "asc"}],
            "size": query.limit + 1,
            "track_total_hits": query.limit + 1,
            "timeout": f"{max(1, int(timeout * 1000))}ms",
        }
        try:
            payload = self.transport.search(self.indices, body, timeout=timeout)
            hits = payload["hits"]["hits"]
            if not isinstance(hits, list):
                raise ValueError("invalid ELK hits")
        except TimeoutError:
            return SearchResult("timeout")
        except (OSError, ValueError, KeyError, TypeError):
            return SearchResult("unavailable")

        status = "complete"
        if payload.get("timed_out") is True:
            status = "timeout"
        elif (payload.get("timed_out") is not False or payload.get("terminated_early") is True
              or not isinstance(payload.get("_shards"), dict) or payload["_shards"].get("failed") != 0):
            status = "partial"
        total = payload["hits"].get("total")
        truncated = len(hits) > query.limit
        if (isinstance(total, dict) and type(total.get("value")) is int and total["value"] >= 0
                and total.get("relation") in ("eq", "gte")):
            truncated |= total["value"] > query.limit or total["relation"] == "gte"
            if (status == "complete" and total["relation"] == "eq"
                    and len(hits) != min(total["value"], query.limit + 1)):
                status = "partial"
        elif status == "complete":
            status = "partial"

        events = []
        for hit in hits[:query.limit + 1]:
            try:
                events.append(self._event(hit))
            except (KeyError, TypeError, ValueError, OverflowError):
                if status == "complete":
                    status = "partial"
        return checked_result(query, SearchResult(status, tuple(events), truncated))

    def _event(self, hit: dict) -> Event:
        values = {}
        for normalized, mapped in self.mapping.items():
            if mapped not in hit["fields"]:
                continue
            raw = hit["fields"][mapped]
            if not isinstance(raw, list) or len(raw) != 1 or not isinstance(raw[0], str):
                raise ValueError("ELK event fields must be single-valued")
            values[normalized] = raw[0]
        values["timestamp"] = parse_timestamp(values["timestamp"])
        return Event(**values, index=hit["_index"], document_id=hit["_id"])
