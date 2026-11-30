from __future__ import annotations

import sqlite3
from collections import defaultdict
from dataclasses import replace
from datetime import timedelta
from time import monotonic
from typing import Protocol

from .domain import Event, Grant, Intake, IntakeError, Scope, Search, Target, parse_timestamp, stable_id, text_value, utc_text
from .logs import LogSource, SearchResult, checked_result, event_order
from .report import evidence_ids, source_gaps
from .source import SourceResolver


class ModelAdapter(Protocol):
    def analyze(self, packet: dict, *, timeout: float) -> dict: ...


class _Queries:
    def __init__(self, case_id: str, scope: Scope, logs: LogSource | None):
        self.case_id = case_id
        self.scope = scope
        self.logs = logs
        self.results: dict[str, SearchResult] = {}
        self.records: list[dict] = []

    def key(self, query: Search) -> str:
        return stable_id("Q", self.case_id, query.record())

    def event_ref(self, event: Event) -> str:
        return stable_id("E", self.case_id, self.scope.target, event.environment, event.application, event.event_id)

    def run(self, query: Search, timeout: float) -> SearchResult:
        key = self.key(query)
        if key not in self.results:
            try:
                result = self.logs.search(query, timeout=timeout) if self.logs else SearchResult("unavailable")
            except TimeoutError:
                result = SearchResult("timeout")
            except OSError:
                result = SearchResult("unavailable")
            result = checked_result(query, result)
            self.results[key] = result
            self.records.append({
                "id": key, **query.record(), "status": result.status, "truncated": result.truncated,
                "events": [self.event_ref(event) for event in result.events],
            })
        return self.results[key]


def _candidates(intake: Intake, query: Search, seeds: SearchResult, queries: _Queries):
    groups = defaultdict(list)
    for event in seeds.events:
        group = ("trace", event.trace_id) if event.trace_id else ("event", event.event_id)
        candidate_id = stable_id("T", intake.case_id, query.scope.record(), group)
        groups[candidate_id].append(event)
    candidates = []
    for candidate_id, matches in groups.items():
        hits = [{
            "id": queries.event_ref(event), "timestamp": utc_text(event.timestamp),
            "offset_seconds": (event.timestamp - intake.at).total_seconds(),
        } for event in matches]
        nearest = min(hits, key=lambda hit: (abs(hit["offset_seconds"]), hit["timestamp"], hit["id"]))
        candidates.append({
            "id": candidate_id, "trace_id": matches[0].trace_id, "hits": hits,
            "nearest_offset_seconds": nearest["offset_seconds"],
        })
    candidates.sort(key=lambda item: (abs(item["nearest_offset_seconds"]), item["id"]))
    return candidates, groups


def _missing_parents(events) -> tuple[Event, ...]:
    by_trace = {(event.trace_id, event.span_id) for event in events if event.trace_id and event.span_id}
    by_correlation = {(event.correlation_id, event.span_id) for event in events if event.correlation_id and event.span_id}
    return tuple(
        event for event in events if event.parent_span_id
        and (event.trace_id, event.parent_span_id) not in by_trace
        and (event.correlation_id, event.parent_span_id) not in by_correlation
    )


class _Followups:
    def __init__(self, target: Target, grant: Grant, seed: Search, queries: _Queries,
                 origins: dict[str, Event], timeline: dict):
        self.target = target
        self.grant = grant
        self.seed = seed
        self.queries = queries
        self.origins = origins
        self.timeline = timeline
        self.deadline = monotonic() + target.analysis_seconds
        self.executed = 0
        self.decisions: list[dict] = []
        self.gaps: set[str] = set()

    def remaining(self) -> float:
        return self.deadline - monotonic()

    def allowed(self) -> list[dict]:
        lookups = []
        for ref, event in self.origins.items():
            if event.trace_id:
                lookups.append({"kind": "trace", "event": ref})
            if self.target.correlation and event.correlation_id:
                lookups.append({"kind": "correlation", "event": ref})
        return lookups

    def run(self, proposal: object, *, origin: str) -> bool:
        self.grant.require(self.target.scope.target, self.queries.case_id)
        if not isinstance(proposal, dict) or proposal.keys() != {"kind", "event"}:
            self.decisions.append({"origin": origin, "decision": "denied"})
            return False
        kind, ref = proposal["kind"], proposal["event"]
        event = self.origins.get(ref) if isinstance(ref, str) else None
        value = None
        if (event is not None and self.seed.scope.contains(event)
                and self.seed.start <= event.timestamp < self.seed.end):
            if kind == "trace":
                value = event.trace_id
            elif kind == "correlation" and self.target.correlation:
                value = event.correlation_id
        if not value:
            self.decisions.append({"origin": origin, "decision": "denied"})
            return False

        query = replace(self.seed, kind=kind, values=(value,), service=None, screen=None, reference=None)
        key = self.queries.key(query)
        remaining = self.remaining()
        action = {"origin": origin, "kind": kind, "query": key}
        if key in self.queries.results:
            action["decision"] = "duplicate"
        elif self.executed >= self.target.followup_limit:
            action["decision"] = "limit"
        elif remaining <= 0:
            action["decision"] = "deadline"
        else:
            self.executed += 1
            result = self.queries.run(query, min(remaining, self.target.query_seconds))
            self.decisions.append({**action, "decision": "executed", "status": result.status})
            if result.status != "complete":
                self.gaps.add(f"{kind}_{result.status}")
            if result.truncated:
                self.gaps.add(f"{kind}_truncated")
            before = len(self.timeline)
            for hit in result.events:
                self.timeline.setdefault(hit.event_id, (hit, kind))
            if kind == "correlation" and result.status == "complete" and len(self.timeline) == before:
                self.gaps.add("correlation_no_new_events")
            return len(self.timeline) > before
        self.decisions.append(action)
        if action["decision"] in ("limit", "deadline"):
            self.gaps.add(f"followup_{action['decision']}")
        return False


def _event_record(event: Event, ref: str, via: str, source: dict) -> dict:
    return {
        "id": ref, "timestamp": utc_text(event.timestamp), "service": event.service, "via": via,
        "log": {"index": event.index, "document_id": event.document_id},
        "outcome": event.outcome, "error_code": event.error_code, "trace_id": event.trace_id,
        "span_id": event.span_id, "parent_span_id": event.parent_span_id,
        "correlation_id": event.correlation_id, "artifact_id": event.artifact_id,
        "instance_id": event.instance_id, "symbol_present": event.symbol is not None, "source": source,
    }


def _model_packet(intake: Intake, target: Target, timeline: list[dict], lookups: list[dict], gaps: set[str]) -> dict:
    services = {service: f"S{index}" for index, service in enumerate(target.scope.services, 1)}
    identifiers = ("trace_id", "span_id", "parent_span_id", "correlation_id", "artifact_id", "instance_id")
    events = []
    for row in timeline:
        fields = {key: "[REDACTED]" for key in identifiers if row[key]}
        events.append({
            "id": row["id"], "service": services[row["service"]],
            "outcome": row["outcome"], "error_code_present": row["error_code"] is not None,
            "offset_seconds": (parse_timestamp(row["timestamp"]) - intake.at).total_seconds(),
            "identifiers": fields, "source_status": row["source"]["status"],
            "locations": [{"id": loc["id"], "matched_by": loc["matched_by"]}
                          for loc in row["source"].get("locations", ())],
        })
    return {"events": events, "lookups": lookups, "gaps": sorted(gaps)}


def _validated_hypothesis(item: object, evidence: set[str]) -> dict | None:
    if not isinstance(item, dict) or item.keys() != {"statement", "support", "against"}:
        return None
    statement = item["statement"]
    support, against = item["support"], item["against"]
    if not text_value(statement, 500) or not statement.strip() or not support:
        return None
    for citations in (support, against):
        if (not isinstance(citations, list) or len(citations) > 8
                or not all(isinstance(ref, str) and ref in evidence for ref in citations)):
            return None
    if set(support) & set(against):
        return None
    return {"origin": "model", "statement": statement, "support": sorted(set(support)), "against": sorted(set(against))}


def _deterministic_hypothesis(anchor: Event, events: list[Event], timeline: list[dict], queries: _Queries) -> list[dict]:
    anchor_ref = queries.event_ref(anchor)
    anchor_row = next(row for row in timeline if row["id"] == anchor_ref)
    failures = [event for event in events if event.service != anchor.service
                and event.outcome in ("error", "timeout") and event.timestamp <= anchor.timestamp
                and ((anchor.trace_id and event.trace_id == anchor.trace_id)
                     or (anchor.correlation_id and event.correlation_id == anchor.correlation_id))]
    if failures:
        failure = failures[-1]
        failure_ref = queries.event_ref(failure)
        row = next(row for row in timeline if row["id"] == failure_ref)
        locations = row["source"].get("locations", ())
        support = [anchor_ref, failure_ref, *(location["id"] for location in locations[:1])]
        against = [queries.event_ref(event) for event in events if event.service == failure.service
                   and event.outcome == "ok" and event.trace_id == failure.trace_id and event.trace_id
                   and failure.timestamp < event.timestamp <= anchor.timestamp][:3]
        statement = "畫面錯誤可能和先前的跨服務逾時有關。" if failure.outcome == "timeout" else "畫面錯誤可能和先前的跨服務失敗有關。"
    elif anchor_row["source"].get("locations"):
        support = [anchor_ref, anchor_row["source"]["locations"][0]["id"]]
        against = []
        statement = "畫面錯誤可能由此版本的程式位置回傳。"
    else:
        return []
    return [{"origin": "rules", "statement": statement, "support": support, "against": against}]


def investigate(target: Target, grant: Grant, intake: Intake, logs: LogSource | None, *,
                resolver: SourceResolver | None = None, model: ModelAdapter | None = None,
                select: str | None = None) -> dict:
    """Investigate one authorized case revision and return its private evidence record."""
    scope = target.scope
    grant.require(scope.target, intake.case_id)
    # Revalidate typed intake against the active site policy before contacting a source.
    intake = Intake.create(target, intake.case_id, intake.code, intake.reported_at, tz=intake.timezone,
                           screen=intake.screen, service=intake.service, reference=intake.reference)
    window = timedelta(seconds=target.window_seconds)
    seed = Search(scope, intake.at - window, intake.at + window, target.result_limit, "error_code",
                  tuple(sorted(set(target.codes[intake.code]))), intake.service, intake.screen, intake.reference)
    queries = _Queries(intake.case_id, scope, logs)
    seeds = queries.run(seed, target.query_seconds)
    candidates, matches = _candidates(intake, seed, seeds, queries)
    if select is not None and select not in matches:
        raise IntakeError("invalid_candidate", "選取的候選不在本次授權搜尋結果中")

    selected = select
    basis = [name for name in ("screen", "service", "reference") if getattr(intake, name) is not None]
    if select is not None:
        basis.append("operator_selection")
    elif len(candidates) == 1 and seeds.status == "complete" and not seeds.truncated:
        selected = candidates[0]["id"]
        basis.append("unique_match")
    record = {
        "scope": scope.record(), "intake": intake.record(), "candidates": candidates,
        "selected": selected, "selection_basis": basis, "search_status": seeds.status,
        "truncated": seeds.truncated, "queries": queries.records, "timeline": [],
        "hypotheses": [], "gaps": [], "model": {"status": "disabled" if model is None else "not_run", "followups": []},
    }
    gaps = set()
    if seeds.status != "complete":
        gaps.add(f"search_{seeds.status}")
    if seeds.truncated:
        gaps.add("search_truncated")
    if len(candidates) > 1 and selected is None:
        gaps.add("multiple_candidates")
    if selected is None:
        record["gaps"] = sorted(gaps)
        return record

    anchors = matches[selected]
    events = {event.event_id: (event, "error_code") for event in anchors}
    trace_id = anchors[0].trace_id
    if trace_id:
        trace_query = replace(seed, kind="trace", values=(trace_id,), service=None, screen=None, reference=None)
        trace = queries.run(trace_query, target.query_seconds)
        for event in trace.events:
            events.setdefault(event.event_id, (event, "trace"))
        if trace.status != "complete":
            gaps.add(f"trace_{trace.status}")
        if trace.truncated:
            gaps.add("trace_truncated")
    else:
        gaps.add("trace_id_missing")

    origins = {queries.event_ref(event): event for event, _ in sorted(events.values(), key=lambda pair: event_order(pair[0]))}
    followups = _Followups(target, grant, seed, queries, origins, events)
    if target.correlation:
        initial = tuple(origins.values())
        for event in (_missing_parents(initial) if trace_id else initial):
            if event.correlation_id:
                followups.run({"kind": "correlation", "event": queries.event_ref(event)}, origin="rules")
            if trace_id and not _missing_parents(tuple(event for event, _ in events.values())):
                break

    rows = {}

    def timeline() -> list[dict]:
        result = []
        for event, via in sorted(events.values(), key=lambda pair: event_order(pair[0])):
            ref = queries.event_ref(event)
            if ref not in rows:
                try:
                    source = resolver.resolve(target, event, ref) if resolver else {"status": "unavailable"}
                except (OSError, sqlite3.Error):
                    source = {"status": "unavailable"}
                rows[ref] = _event_record(event, ref, via, source)
            result.append(rows[ref])
        return result

    def current_gaps() -> set[str]:
        incomplete = _missing_parents(tuple(event for event, _ in events.values()))
        return gaps | followups.gaps | ({"trace_incomplete"} if incomplete else set())

    model_hypotheses = []
    if model is not None:
        for _ in range(target.followup_limit + 1):
            rows_now = timeline()
            timeout = followups.remaining()
            if timeout <= 0:
                record["model"]["status"] = "deadline"
                break
            packet = _model_packet(intake, target, rows_now, followups.allowed(), current_gaps() | source_gaps(rows_now))
            try:
                answer = model.analyze(packet, timeout=timeout)
            except Exception:
                record["model"]["status"] = "unavailable"
                break
            if followups.remaining() <= 0:
                record["model"]["status"] = "deadline"
                break
            if (not isinstance(answer, dict) or answer.keys() - {"hypotheses", "lookups"}
                    or not isinstance(answer.get("hypotheses", []), list) or not isinstance(answer.get("lookups", []), list)
                    or len(answer.get("hypotheses", [])) > 3 or len(answer.get("lookups", [])) > 10):
                record["model"]["status"] = "invalid"
                break
            record["model"]["status"] = "complete"
            evidence = evidence_ids(rows_now)
            for item in answer.get("hypotheses", []):
                hypothesis = _validated_hypothesis(item, evidence)
                if hypothesis and hypothesis not in model_hypotheses and len(model_hypotheses) < 3:
                    model_hypotheses.append(hypothesis)
            changed = False
            for proposal in answer.get("lookups", []):
                changed = followups.run(proposal, origin="model") or changed
            if not changed:
                break

    ordered = sorted((event for event, _ in events.values()), key=event_order)
    anchor = min(anchors, key=lambda event: (abs(event.timestamp - intake.at), event_order(event)))
    record["timeline"] = timeline()
    record["hypotheses"] = _deterministic_hypothesis(anchor, ordered, record["timeline"], queries) + model_hypotheses
    record["gaps"] = sorted(current_gaps())
    record["model"]["followups"] = followups.decisions
    return record
