from __future__ import annotations

import hashlib
from copy import deepcopy
from datetime import datetime, timedelta, timezone
from time import time
from uuid import uuid4

from .domain import Event, Grant, IntakeError, Search, Target, parse_timestamp, utc_text
from .gateway import GatewayError, Task, gateway_id, json_body
from .logs import SearchResult, checked_result
from .report import evidence_ids, project_timeline, source_basis, source_gaps, view_report
from .store import CaseStore, RevisionConflict
from .workflow import (
    _Queries, _missing_parents, event_record, followup_query, lookup_options, lookup_selectors,
    model_packet, search_logs, valid_answer, validated_hypothesis,
)


_TERMINAL = {"complete", "failed", "cancelled", "waiting_input", "invalid_result",
             "submission_rejected", "access_changed", "deadline"}
_SUBMISSION_REJECTIONS = {"input_too_large", "invalid_request", "idempotency_conflict", "invalid_user"}
_RESULT_FIELDS = ("project_id", "workspace_id", "user_id", "agent_id", "task_id", "attempt_id")


class DurableLookups:
    """Reserve each scoped query before reading logs and keep its receipt across restarts."""

    def __init__(self, store: CaseStore, target: Target, case_id: str, revision: int | None, operation: str):
        self.store = store
        self.target = target
        self.scope = (target.scope.tenant_id, target.scope.target, case_id)
        self.revision = revision
        self.operation = operation
        self.deadline = None

    def start(self) -> None:
        self.deadline = self.store.start_budget(
            self.scope, self.revision, time(), self.target.analysis_seconds, self.target.followup_limit,
        )

    def __call__(self, query: Search, key: str, logs, timings: dict) -> tuple[str, SearchResult | None]:
        decision, receipt = self.store.reserve_followup(
            self.scope, self.revision, key, self.operation, time(), self.target.query_seconds,
        )
        if decision == "reserved":
            remaining = min(receipt, self.deadline - time())
            if remaining <= 0:
                return "deadline", None
            before = timings["source_query_ms"]
            result = search_logs(logs, query, remaining, timings)
            if time() > self.deadline:
                result = SearchResult("timeout")
            self.store.finish_followup(self.scope, key, self.operation, {
                "status": result.status, "truncated": result.truncated,
                "events": [{**vars(event), "timestamp": utc_text(event.timestamp)} for event in result.events],
                "elapsed_ms": timings["source_query_ms"] - before,
            })
            return "executed", result
        if receipt is None:
            return decision, None
        if decision == "executed":
            timings["source_query_ms"] += receipt["elapsed_ms"]
        events = tuple(Event(**{**item, "timestamp": parse_timestamp(item["timestamp"])}) for item in receipt["events"])
        return decision, checked_result(query, SearchResult(receipt["status"], events, receipt["truncated"]))


def _seed(record: dict, target: Target) -> Search:
    saved = record["queries"][0]
    at = parse_timestamp(record["intake"]["at"])
    window = timedelta(seconds=target.window_seconds)
    return Search(target.scope, max(parse_timestamp(saved["start"]), at - window),
                  min(parse_timestamp(saved["end"]), at + window),
                  min(saved["limit"], target.result_limit), "error_code", tuple(saved["values"]))


def _selectors(record: dict, target: Target, seed: Search) -> dict:
    origins = set(record["followup_origins"])
    return lookup_selectors(target, seed, (
        (row["id"], row["service"], parse_timestamp(row["timestamp"]), row["trace_id"], row["correlation_id"])
        for row in record["timeline"] if row["id"] in origins
    ))


def _round(record: dict, target: Target, visible: list[dict], binding: dict, deadline: float) -> dict:
    lookups = lookup_options(_selectors(record, target, _seed(record, target)))
    at = parse_timestamp(record["intake"]["at"])
    gaps = set(record["gaps"]) | source_gaps(visible)
    # Bound the v1 input and retain the events closest to the reported time.
    if len(visible) > 256:
        nearest = sorted(visible, key=lambda row: abs((parse_timestamp(row["timestamp"]) - at).total_seconds()))
        included = {row["id"] for row in nearest[:256]}
        visible = [row for row in visible if row["id"] in included]
        lookups = [lookup for lookup in lookups if lookup["event"] in included]
        gaps.add("model_evidence_truncated")
    packet = model_packet(at, target, visible, lookups, gaps)
    for event in packet["events"]:
        if len(event["locations"]) > 8:
            event["locations"] = event["locations"][:8]
            packet["gaps"] = sorted(set(packet["gaps"]) | {"model_evidence_truncated"})
    key = "analysis-" + uuid4().hex
    return {
        "status": "pending", "submissions": 0, "poll_errors": 0,
        "source_basis": sorted(source_basis(visible)),
        "body": {
            "workspace_id": binding["workspace_id"], "agent_id": binding["agent_id"], "idempotency_key": key,
            "input": {"operation_id": key, "deadline": utc_text(datetime.fromtimestamp(deadline, timezone.utc)),
                      "evidence": packet},
        },
    }


def prepare_background(record: dict, target: Target, grant: Grant, binding: dict, owner: str, deadline: float) -> dict:
    visible = project_timeline(record["timeline"], target, grant)
    return {"owner": owner, "binding": binding, "selected": record["selected"], "record": None,
            "rounds": [_round(record, target, visible, binding, deadline)]}


def _result_ref(input_data: dict, identity: dict, version: int) -> str:
    if (not all(gateway_id(identity[key]) for key in _RESULT_FIELDS) or type(version) is not int or version < 1
            or not isinstance(input_data, dict) or input_data.keys() != {"operation_id", "deadline", "evidence"}
            or not gateway_id(input_data["operation_id"])):
        raise ValueError("invalid Charlotte result binding")
    digest = hashlib.sha256(json_body([input_data, identity, version])).hexdigest()
    return f"charlotte-result-{digest}"


def publish_result(store: CaseStore, assignment: dict, answer: dict) -> str:
    """Host-side receipt for a verified Corgi assignment, before the worker finishes its lease."""
    if not valid_answer(answer) or len(json_body(answer)) > 64 * 1024:
        raise ValueError("invalid Charlotte answer")
    identity = {key: assignment[key] for key in _RESULT_FIELDS}
    ref = _result_ref(assignment["input"], identity, assignment["lease_version"])
    store.publish_result(ref, answer)
    return ref


def _record_task(round_: dict, task: Task) -> None:
    round_.update(gateway_status=task.status, reason=task.reason)
    attempt = [task.attempt_id, task.lease_version]
    if task.status == "running" and task.attempt_id is not None:
        round_["running"] = {"attempt": attempt, "at": utc_text(task.updated_at)}
        round_["queue_ms"] = (task.updated_at - task.created_at).total_seconds() * 1000
    running = round_.get("running")
    if (task.status in {"failed", "cancelled", "waiting_input", "succeeded"} and running
            and running["attempt"] == attempt):
        elapsed = (task.updated_at - parse_timestamp(running["at"])).total_seconds()
        if elapsed >= 0:
            round_["execution_ms"] = elapsed * 1000
    if task.status == "cancelled" and task.attempt_id is None:
        round_["queue_ms"] = (task.updated_at - task.created_at).total_seconds() * 1000


def _apply_result(store, current_access, case_id: str, revision: int, state: dict, record: dict,
                  round_: dict, task: Task, deadline: float) -> bool:
    access = current_access()
    if access is None:
        return False
    site, target, grant = access
    input_data = round_["body"]["input"]
    if task.updated_at.timestamp() > deadline:
        round_["status"] = "deadline"
        return True
    if task.attempt_id is None or task.result_ref is None:
        round_["status"] = "invalid_result"
        return True
    identity = {key: state["binding"][key] for key in ("project_id", "workspace_id", "agent_id")}
    identity.update(user_id=state["owner"], task_id=round_["task_id"], attempt_id=task.attempt_id)
    if task.result_ref != _result_ref(input_data, identity, task.lease_version):
        round_["status"] = "invalid_result"
        return True
    answer = store.result(task.result_ref)
    if answer is None:
        round_["status"] = "result_pending"
        return True
    if not valid_answer(answer):
        round_["status"] = "invalid_result"
        return True

    record = deepcopy(record)
    packet = input_data["evidence"]
    sent = {event["id"] for event in packet["events"]}
    sent |= {loc["id"] for event in packet["events"] for loc in event["locations"]}
    visible = site.project_timeline(record["timeline"], target, grant, state["owner"])
    evidence = sent & evidence_ids(visible)
    source_current = set(round_["source_basis"]) <= source_basis(visible)
    hypotheses = []
    rejected = 0
    for item in answer.get("hypotheses", []):
        hypothesis = validated_hypothesis(item, evidence) if source_current else None
        if hypothesis is None:
            rejected += 1
        else:
            hypothesis["source_basis"] = round_["source_basis"]
            hypotheses.append(hypothesis)

    previous = dict(record["timings"])
    queries = _Queries(case_id, target.scope, None, record["timings"])
    known = {item["id"] for item in record["queries"]}
    rows = {row["id"]: row for row in record["timeline"]}
    decisions = []
    gaps = set(record["gaps"])
    spent = False
    for proposal in answer.get("lookups", []):
        access = current_access()
        if access is None:
            return False
        site, target, grant = access
        seed = _seed(record, target)
        query = followup_query(seed, _selectors(record, target, seed), proposal)
        if query is None or proposal not in packet["lookups"]:
            decisions.append({"origin": "model", "decision": "denied"})
            continue
        key = queries.key(query)
        action = {"origin": "model", "kind": query.kind, "query": key}
        if key in known:
            decisions.append({**action, "decision": "duplicate"})
            continue
        durable = DurableLookups(store, target, case_id, revision, input_data["operation_id"])
        durable.start()
        decision, result = durable(query, key, site.logs(target), record["timings"])
        if decision == "in_progress":
            round_["status"] = "result_pending"
            return True
        decisions.append({**action, "decision": decision})
        if result is None:
            gaps.add(f"followup_{decision}")
            continue
        spent |= decision == "executed"
        known.add(key)
        queries.remember(query, result)
        decisions[-1]["status"] = result.status
        if result.status != "complete":
            gaps.add(f"{query.kind}_{result.status}")
        if result.truncated:
            gaps.add(f"{query.kind}_truncated")
        access = current_access()
        if access is None:
            return False
        site, target, grant = access
        new = [(queries.event_ref(event), event) for event in result.events if queries.event_ref(event) not in rows]
        if new:
            with site.resolver(target, grant, state["owner"]) as resolver:
                for ref, event in new:
                    rows[ref] = event_record(event, ref, query.kind, target, resolver, record["timings"])
        elif query.kind == "correlation" and result.status == "complete":
            gaps.add("correlation_no_new_events")

    access = current_access()
    if access is None:
        return False
    site, target, grant = access
    record["timeline"] = sorted(rows.values(), key=lambda row: (row["timestamp"], row["id"]))
    record["queries"] += queries.records
    gaps.discard("trace_incomplete")
    if _missing_parents(record["timeline"], dict.__getitem__):
        gaps.add("trace_incomplete")
    record["gaps"] = sorted(gaps)
    visible = site.project_timeline(record["timeline"], target, grant, state["owner"])
    versions = source_basis(visible)
    evidence = evidence_ids(visible)
    for item in hypotheses:
        if not set(item["source_basis"]) <= versions or not set(item["support"] + item["against"]) <= evidence:
            rejected += 1
        elif item not in record["hypotheses"] and sum(h["origin"] == "model" for h in record["hypotheses"]) < 3:
            record["hypotheses"].append(item)
    record["model"]["followups"] += decisions
    round_.update(status="complete", rejected_hypotheses=rejected, followups=decisions,
                  timings={key: record["timings"][key] - value for key, value in previous.items()})
    state["record"] = record
    if spent and len(state["rounds"]) <= target.followup_limit:
        durable = DurableLookups(store, target, case_id, revision, input_data["operation_id"])
        durable.start()
        if durable.deadline > time():
            state["rounds"].append(_round(record, target, visible, state["binding"], durable.deadline))
    return True


def advance_background(store: CaseStore, get_site, principal: str, target_name: str, case_id: str,
                       revision: int | None = None) -> None:
    """Advance one durable round using fresh site authorization, without waiting for its execution."""
    site = get_site()
    grant = site.grant(principal, target_name, case_id)
    case = store.get(target_name, case_id, revision)
    if case is None:
        raise IntakeError("case_not_found", "查無指定案件修訂")
    revision, base = case
    site.target(target_name).require_record(base, grant)
    pending = store.background(target_name, case_id, revision)
    if pending is None:
        return
    version, state = pending
    if state["owner"] != principal:
        raise PermissionError("僅原使用者可推進此背景調查")

    def current_access():
        site = get_site()
        grant = site.grant(principal, target_name, case_id)
        target = site.target(target_name)
        target.require_record(base, grant)
        latest_revision, latest = store.get(target_name, case_id)
        if latest_revision != revision or latest["selected"] != state["selected"]:
            raise RevisionConflict("案件已有新修訂，背景調查已停止推進")
        if not site.background_enabled(target_name) or site.bindings[target_name] != state["binding"]:
            return None
        return site, target, grant

    access = current_access()
    round_ = state["rounds"][-1]
    if access is None or round_["status"] in _TERMINAL:
        return
    site, target, grant = access
    record = state["record"] or base
    durable = DurableLookups(store, target, case_id, revision, round_["body"]["idempotency_key"])
    durable.start()
    deadline = min(durable.deadline, parse_timestamp(round_["body"]["input"]["deadline"]).timestamp())
    if "task_id" not in round_:
        if not set(round_["source_basis"]) <= source_basis(site.project_timeline(record["timeline"], target, grant, principal)):
            round_["status"] = "access_changed"
        elif round_["submissions"] == 0 and time() >= deadline:
            round_["status"] = "deadline"
        else:
            round_["submissions"] += 1
            store.save_background(target_name, case_id, revision, version, state)
            version += 1
            access = current_access()
            if access is None:
                return
            site, target, grant = access
            if not set(round_["source_basis"]) <= source_basis(site.project_timeline(record["timeline"], target, grant, principal)):
                round_["status"] = "access_changed"
            else:
                try:
                    round_["task_id"] = site.gateway_client(state["binding"]).submit(principal, round_["body"])
                    round_["status"] = "submitted"
                    round_.pop("error", None)
                except GatewayError as error:
                    round_["error"] = error.code
                    if error.code in _SUBMISSION_REJECTIONS:
                        round_["status"] = "submission_rejected"
    else:
        try:
            task = site.gateway_client(state["binding"]).task(principal, round_["task_id"], state["binding"])
        except GatewayError as error:
            round_["poll_errors"] += 1
            round_["error"] = error.code
        else:
            round_.pop("error", None)
            _record_task(round_, task)
            if task.status == "succeeded":
                if not _apply_result(store, current_access, case_id, revision, state, record, round_, task, deadline):
                    return
            else:
                round_["status"] = task.status
    if current_access() is not None:
        store.save_background(target_name, case_id, revision, version, state)


def view_case(store: CaseStore, site, target: Target, grant: Grant, revision: int, base: dict,
              *, principal: str) -> dict:
    target.require_record(base, grant)
    name, case_id = target.scope.target, base["intake"]["case_id"]
    pending = store.background(name, case_id, revision)
    if pending is None:
        timeline = site.project_timeline(base["timeline"], target, grant, principal)
        view = view_report(base, target, grant, timeline=timeline)
        if "timings" in base and grant.role == "engineer":
            view["timings"] = base["timings"]
        return {**view, "revision": revision}
    _, state = pending
    record = state["record"] or base
    owner = None
    try:
        owner = site.grant(state["owner"], name, case_id)
        versions = source_basis(site.project_timeline(record["timeline"], target, owner, state["owner"]))
    except PermissionError:
        versions = set()
    record = {**record, "hypotheses": [item for item in record["hypotheses"]
                                     if "source_basis" not in item or (
                                         owner is not None and site.bindings.get(name) == state["binding"]
                                         and set(item["source_basis"]) <= versions
                                     )]}
    enabled = site.background_enabled(name) and site.bindings[name] == state["binding"]
    last = state["rounds"][-1]
    status = last["status"]
    if status not in _TERMINAL and store.get(name, case_id)[0] != revision:
        status = "superseded"
    elif not enabled:
        status = "disabled"
    elif "error" in last and status not in _TERMINAL:
        status = "unavailable"
    timeline = site.project_timeline(record["timeline"], target, grant, principal)
    view = view_report(record, target, grant, timeline=timeline)
    if grant.role == "engineer":
        rounds = []
        for number, item in enumerate(state["rounds"], 1):
            rounds.append({
                "round": number, "status": item["status"],
                "submission_retries": max(0, item["submissions"] - 1), "poll_errors": item["poll_errors"],
                "queue_ms": item.get("queue_ms"), "execution_ms": item.get("execution_ms"),
                **{key: item[key] for key in ("gateway_status", "reason", "error", "rejected_hypotheses",
                                             "followups", "timings") if key in item},
            })
        view["background"] = {"status": status, "rounds": rounds}
        view["timings"] = record["timings"]
        view["model"] = {**view["model"], "status": status}
    else:
        public_status = "in_progress" if status in (
            "pending", "submitted", "queued", "running", "cancelling", "result_pending",
        ) else "complete" if status == "complete" else "handoff"
        view["background"] = {"status": public_status}
    return {**view, "revision": revision}
