#!/usr/bin/env python3
"""Query one case revision using the deployment's restricted Raggle reader."""
import json
from contextlib import ExitStack
from datetime import datetime
from pathlib import Path
import sys

import psycopg
from raggle.access import ReaderIdentity
from raggle.deployment import resolve_deployment
from raggle.embeddings import OpenAIProvider
from raggle.graph import graph, locate_error
from raggle.read import get
from raggle.search import search

import ci_bundle


# internal/phrase keeps the same table, and drops a code whose sentence differs.
PHRASES = {
    "version_dynamic_target": "{service}：動態目標或識別碼無法靜態確認。",
    "version_no_raise": "{service}：沒有可核對的同版錯誤碼拋出關聯。",
    "version_no_symbol": "{service}：查無同版的堆疊符號或 API。",
    "version_unresolved_path": "{service}：此版有尚未解析的程式路徑。",
    "version_no_location": "{service}：目前沒有可讀且符合事件線索的程式位置。",
    "version_location_limit": "{service}：程式查證已達上限，部分位置尚待核對。",
    "version_no_deployment": "{service}：無可讀的事發部署紀錄。",
    "version_deployment_limit": "{service}：僅列出前 16 個部署候選。",
    "version_ambiguous": "{service}：多個版本並存，請補充實例或建置產物。",
    "version_no_snapshot": "{service}：部署尚無正式快照。",
    "version_no_bundle": "{service}：無法核對同版正式清單、快照或 CodeGraph。",
    "version_changed": "{service}：部署或授權已變更，請重新讀取。",
    "version_no_grant": "{service}：沒有相符的版本查證授權。",
    "version_lookup_failed": "{service}：版本查證暫時無法完成。",
    "location_conversion": "可能由 {exception} 轉換為 {code}",
    "location_message_send": "可能經由 {channel} 送出訊息，待核對訊息 ID。",
    "location_message_receive": "可能經由 {channel} 接收訊息，待核對訊息 ID。",
    "location_raises": "此方法可能拋出 {code}，需核對執行分支。",
    "location_symbol": "同版堆疊符號相符",
    "location_operation": "同版 API 處理方法",
    "location_call": "{caller} → {callee}，實際呼叫待核對。",
    "location_search": "僅供查證，排名無法證明原因。",
    "deployment_confirmed": "事發部署",
    "deployment_unconfirmed": "尚待確認的部署",
    "basis_exception_conversion": "例外轉換",
    "basis_static_message": "靜態訊息線索",
    "basis_static_propagation": "靜態傳遞線索",
    "basis_raises": "raises · 同版 CodeGraph",
    "basis_stack_symbol": "堆疊符號",
    "basis_static_call": "靜態呼叫 · CodeGraph",
    "basis_search": "檢索候選 · {sources}",
    "basis_deployment_period": "事件時間與部署區間",
}


def said(code, **params):
    text = PHRASES[code]
    for name, value in params.items():
        text = text.replace("{" + name + "}", value or "未知服務" if name == "service" else value)
    return text, dict(code=code, params=params) if params else dict(code=code)


def worded(field, phrase):
    """A phrase is a pair from said(), or plain text that has no code."""
    if isinstance(phrase, str):
        return {field: phrase}
    text, coded = phrase
    return {field: text, field + "Code": coded["code"], **({field + "Params": coded["params"]} if "params" in coded else {})}


def binding_for(bindings, case, event):
    matches = [b for b in bindings
               if all(b[key] == case[key] for key in ("tenant", "team", "system"))
               and b["environment"] == event["environment"] and event["service"] in b["services"]]
    return matches[0] if len(matches) == 1 else None


def deployment(db, reader, event):
    return resolve_deployment(db, reader, environment=event["environment"], service=event["service"],
                              at=datetime.fromisoformat(event["at"]), instance=event.get("instance"),
                              artifact=event.get("artifact"))


def visible(entity, roles):
    return entity and set(entity.get("required_roles", ())) <= roles


def locations(db, reader, binding, event, ref, bundle):
    """Only Raggle-returned proof IDs may unlock an incident annotation."""
    roles = set(binding.get("roles", []))
    version = dict(service=ref.service, commit=ref.commit)
    found, gaps, methods = [], [], {}
    notes = {}
    for record in bundle.records:
        notes.setdefault(record["evidence_id"], []).append(record)

    def add(proof, symbol, basis, summary):
        file, line = proof.get("file"), proof.get("line")
        if not file or not line or not bundle.contains(file, line, symbol):
            return False
        # The prefix predates the rename. Evidence IDs are derived from it, so it must stay.
        location = dict(**version, snapshotRef=f"dogstack:{ref.service}:{ref.commit}",
                        digest=ref.content_digest, file=file, line=line, symbol=symbol)
        row = dict(event=event["id"], location=location, **worded("summary", summary), **worded("basis", basis))
        if row not in found:
            found.append(row)
        return True

    def annotations(proof, symbol):
        for note in notes.get(proof["id"], ()):
            kind = note["kind"]
            if kind == "gap":
                gaps.append("version_dynamic_target")
            elif kind == "exception_conversion" and note.get("code") == event.get("code"):
                add(proof, symbol, said("basis_exception_conversion"),
                    said("location_conversion", exception=note["exception"], code=note["code"]))
            elif kind in {"message_send", "message_receive"}:
                add(proof, symbol, said("basis_static_message"), said("location_" + kind, channel=note["channel"]))
            elif kind in {"trace_receive", "trace_forward", "trace_reissue", "trace_extract",
                          "outbound_call", "api_call"}:
                add(proof, symbol, said("basis_static_propagation"), kind + " · " + note["basis"])

    code = event.get("code")
    if code:
        result = locate_error(db, reader, **version, code=code)
        nodes = {n.ref: n for n in result.nodes if n.ref.snapshot == ref and visible(n.entity, roles)}
        matched = False
        for path in result.paths:
            for edge in path.relations:
                if (edge.kind != "raises" or edge.snapshot != ref or edge.source not in nodes
                        or edge.target not in nodes or nodes[edge.target].entity["attributes"].get("code") != code):
                    continue
                method = nodes[edge.source].entity
                symbol = method["attributes"]["symbol"]
                for proof in edge.evidence:
                    if add(proof, symbol, said("basis_raises"), said("location_raises", code=code)):
                        matched = True
                        methods[method["id"]] = method
                        annotations(proof, symbol)
        if not matched:
            gaps.append("version_no_raise")

    for key, kind in (("symbol", "symbol"), ("operation", "operation")):
        if not event.get(key):
            continue
        query = {"symbol": event[key]} if kind == "symbol" else {"entity_id": event[key]}
        selected = get(db, reader, **version, kind=kind, **query)
        if selected.snapshot != ref:
            gaps.append("version_no_symbol")
            continue
        for entity in selected.entities:
            if not visible(entity, roles):
                continue
            if kind == "symbol":
                methods[entity["id"]] = entity
                for proof in entity["evidence"]:
                    add(proof, event[key], said("basis_stack_symbol"), said("location_symbol"))
            else:
                result = graph(db, reader, service=ref.service, kind=kind, entity_id=entity["id"], versions=[ref],
                               direction="incoming", relation_kinds=("implements",))
                for node in result.nodes:
                    if node.ref.kind == "symbol" and node.ref.snapshot == ref and visible(node.entity, roles):
                        methods[node.ref.id] = node.entity
                        for proof in node.evidence:
                            add(proof, node.entity["attributes"]["symbol"], "implements", said("location_operation"))

    for method in list(methods.values())[:8]:
        result = graph(db, reader, service=ref.service, kind="symbol", entity_id=method["id"], versions=[ref],
                       relation_kinds=("invokes",), direction="both")
        nodes = {n.ref: n for n in result.nodes if n.ref.snapshot == ref and visible(n.entity, roles)}
        for node in nodes.values():
            for proof in node.evidence:
                annotations(proof, node.entity["attributes"]["symbol"])
        for path in result.paths:
            for edge in path.relations:
                if edge.source not in nodes or edge.target not in nodes or edge.kind != "invokes":
                    continue
                src, dst = (nodes[end].entity["attributes"] for end in (edge.source, edge.target))
                if bundle.calls(src["file"], src["range"][0], dst["file"], dst["range"][0]):
                    add(dict(file=dst["file"], line=dst["range"][0]), dst["symbol"], said("basis_static_call"),
                        said("location_call", caller=src["symbol"], callee=dst["symbol"]))
        if result.coverage_gaps:
            gaps.append("version_unresolved_path")

    text = code or event.get("symbol") or event.get("operation")
    if text:
        options = binding.get("embedding")
        provider = OpenAIProvider(**options) if options else None
        ranking = search(db, reader, **version, kind="symbol", text=text, mode="hybrid", provider=provider, limit=3)
        for hit in ranking.hits:
            if hit.snapshot != ref or hit.kind != "symbol" or hit.id in methods or not set(hit.required_roles) <= roles:
                continue
            selected = get(db, reader, **version, kind="symbol", entity_id=hit.id)
            if selected.snapshot == ref:
                for entity in selected.entities:
                    if visible(entity, roles):
                        for proof in entity["evidence"][:1]:
                            add(proof, entity["attributes"]["symbol"], said("basis_search", sources="/".join(hit.sources)),
                                said("location_search"))
    if not found:
        gaps.append("version_no_location")
    if len(found) > 32 or len(methods) > 8:
        gaps.append("version_location_limit")
    return found[:32], gaps


def lookup(db, reader, binding, event, bundles=None):
    """The gaps are codes, which only get the name of the service in the answer."""
    resolved = deployment(db, reader, event)
    if not resolved.candidates:
        return [], ["version_no_deployment"]
    rows, gaps = [], []
    if len(resolved.candidates) > 16:
        gaps.append("version_deployment_limit")
    for item in resolved.candidates[:16]:
        info = dict(status=resolved.status, commit=item.commit, artifact=item.artifact, instance=item.instance,
                    release=item.release, startedAt=item.started_at.isoformat(),
                    endedAt=item.ended_at.isoformat() if item.ended_at else None)
        rows.append(dict(event=event["id"], deployment={k: v for k, v in info.items() if v},
                         **worded("summary", said("deployment_confirmed" if resolved.status == "complete" else "deployment_unconfirmed")),
                         **worded("basis", said("basis_deployment_period"))))
    if resolved.status != "complete":
        gaps.append("version_ambiguous" if resolved.status == "ambiguous_version" else "version_no_snapshot")
    else:
        ref = resolved.candidates[0].snapshot
        cache_key = (binding["bundleRoot"], ref.service, ref.commit, ref.content_digest)
        bundle = bundles.get(cache_key) if bundles is not None else None
        if bundle is None:
            try:
                bundle = ci_bundle.load(Path(binding["bundleRoot"]), ref)
            except (OSError, ValueError):
                gaps.append("version_no_bundle")
            else:
                if bundles is not None:
                    bundles[cache_key] = bundle
        if bundle is not None:
            sources, missing = locations(db, reader, binding, event, ref, bundle)
            rows.extend(sources)
            gaps.extend(missing)
    if deployment(db, reader, event) != resolved:
        return [], ["version_changed"]
    return rows, gaps


def investigate(case, bindings):
    refs, gaps = [], []
    connections = {}
    bundles = {}
    with ExitStack() as stack:
        for event in case["events"]:
            binding = binding_for(bindings, case, event)
            service = event["service"] or ""
            if not binding:
                gaps.append(("version_no_grant", service))
                continue
            reader = ReaderIdentity(binding["consumer"], "incident-analysis", case["viewer"],
                                    binding["project"], binding["workspace"],
                                    task_id="/".join((case["caseId"], case["runId"], case["actor"])))
            try:
                dsn = binding["dsn"]
                if dsn not in connections:
                    connections[dsn] = stack.enter_context(psycopg.connect(
                        dsn, autocommit=True, connect_timeout=2, options="-c statement_timeout=1800"))
                rows, missing = lookup(connections[dsn], reader, binding, event, bundles=bundles)
            except (psycopg.Error, ValueError, KeyError, TypeError, OSError):
                rows, missing = [], ["version_lookup_failed"]
            refs.extend(rows)
            gaps.extend((code, service) for code in missing)
    phrases = [said(code, service=service) for code, service in dict.fromkeys(gaps)]
    return dict(references=refs, gaps=[text for text, _ in phrases], gapCodes=[coded for _, coded in phrases])


if __name__ == "__main__":
    try:
        bindings = json.loads(Path(sys.argv[1]).read_bytes())
        json.dump(investigate(json.load(sys.stdin), bindings), sys.stdout, ensure_ascii=False)
    except Exception:
        # Subprocess diagnostics must not contain deployment configuration or event data.
        sys.exit(1)
