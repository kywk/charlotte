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
        row = dict(event=event["id"], summary=summary, basis=basis, location=location)
        if row not in found:
            found.append(row)
        return True

    def annotations(proof, symbol):
        for note in notes.get(proof["id"], ()):
            kind = note["kind"]
            if kind == "gap":
                gaps.append("動態目標或識別碼無法靜態確認。")
            elif kind == "exception_conversion" and note.get("code") == event.get("code"):
                add(proof, symbol, "例外轉換", f"可能由 {note['exception']} 轉換為 {note['code']}")
            elif kind in {"message_send", "message_receive"}:
                action = "送出" if kind == "message_send" else "接收"
                add(proof, symbol, "靜態訊息線索", f"可能經由 {note['channel']} {action}訊息，待核對訊息 ID。")
            elif kind in {"trace_receive", "trace_forward", "trace_reissue", "trace_extract",
                          "outbound_call", "api_call"}:
                add(proof, symbol, "靜態傳遞線索", kind + " · " + note["basis"])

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
                    if add(proof, symbol, "raises · 同版 CodeGraph", f"此方法可能拋出 {code}，需核對執行分支。"):
                        matched = True
                        methods[method["id"]] = method
                        annotations(proof, symbol)
        if not matched:
            gaps.append("沒有可核對的同版錯誤碼拋出關聯。")

    for key, kind in (("symbol", "symbol"), ("operation", "operation")):
        if not event.get(key):
            continue
        query = {"symbol": event[key]} if kind == "symbol" else {"entity_id": event[key]}
        selected = get(db, reader, **version, kind=kind, **query)
        if selected.snapshot != ref:
            gaps.append("查無同版的堆疊符號或 API。")
            continue
        for entity in selected.entities:
            if not visible(entity, roles):
                continue
            if kind == "symbol":
                methods[entity["id"]] = entity
                for proof in entity["evidence"]:
                    add(proof, event[key], "堆疊符號", "同版堆疊符號相符")
            else:
                result = graph(db, reader, service=ref.service, kind=kind, entity_id=entity["id"], versions=[ref],
                               direction="incoming", relation_kinds=("implements",))
                for node in result.nodes:
                    if node.ref.kind == "symbol" and node.ref.snapshot == ref and visible(node.entity, roles):
                        methods[node.ref.id] = node.entity
                        for proof in node.evidence:
                            add(proof, node.entity["attributes"]["symbol"], "implements", "同版 API 處理方法")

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
                    add(dict(file=dst["file"], line=dst["range"][0]), dst["symbol"], "靜態呼叫 · CodeGraph",
                        f"{src['symbol']} → {dst['symbol']}，實際呼叫待核對。")
        if result.coverage_gaps:
            gaps.append("此版有尚未解析的程式路徑。")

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
                            add(proof, entity["attributes"]["symbol"], "檢索候選 · " + "/".join(hit.sources),
                                "僅供查證，排名無法證明原因。")
    if not found:
        gaps.append("目前沒有可讀且符合事件線索的程式位置。")
    if len(found) > 32 or len(methods) > 8:
        gaps.append("程式查證已達上限，部分位置尚待核對。")
    return found[:32], gaps


def lookup(db, reader, binding, event, bundles=None):
    resolved = deployment(db, reader, event)
    if not resolved.candidates:
        return [], ["無可讀的事發部署紀錄。"]
    rows, gaps = [], []
    if len(resolved.candidates) > 16:
        gaps.append("僅列出前 16 個部署候選。")
    for item in resolved.candidates[:16]:
        info = dict(status=resolved.status, commit=item.commit, artifact=item.artifact, instance=item.instance,
                    release=item.release, startedAt=item.started_at.isoformat(),
                    endedAt=item.ended_at.isoformat() if item.ended_at else None)
        rows.append(dict(event=event["id"], summary="事發部署" if resolved.status == "complete" else "尚待確認的部署",
                         deployment={k: v for k, v in info.items() if v}, basis="事件時間與部署區間"))
    if resolved.status != "complete":
        gaps.append("多個版本並存，請補充實例或建置產物。" if resolved.status == "ambiguous_version"
                    else "部署尚無正式快照。")
    else:
        ref = resolved.candidates[0].snapshot
        cache_key = (binding["bundleRoot"], ref.service, ref.commit, ref.content_digest)
        bundle = bundles.get(cache_key) if bundles is not None else None
        if bundle is None:
            try:
                bundle = ci_bundle.load(Path(binding["bundleRoot"]), ref)
            except (OSError, ValueError):
                gaps.append("無法核對同版正式清單、快照或 CodeGraph。")
            else:
                if bundles is not None:
                    bundles[cache_key] = bundle
        if bundle is not None:
            sources, missing = locations(db, reader, binding, event, ref, bundle)
            rows.extend(sources)
            gaps.extend(missing)
    if deployment(db, reader, event) != resolved:
        return [], ["部署或授權已變更，請重新讀取。"]
    return rows, gaps


def investigate(case, bindings):
    refs, gaps = [], []
    connections = {}
    bundles = {}
    with ExitStack() as stack:
        for event in case["events"]:
            binding = binding_for(bindings, case, event)
            service = event["service"] or "未知服務"
            if not binding:
                gaps.append(f"{service}：沒有相符的版本查證授權。")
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
                rows, missing = [], ["版本查證暫時無法完成。"]
            refs.extend(rows)
            gaps.extend(f"{service}：{m}" for m in missing)
    return dict(references=refs, gaps=list(dict.fromkeys(gaps)))


if __name__ == "__main__":
    try:
        bindings = json.loads(Path(sys.argv[1]).read_bytes())
        json.dump(investigate(json.load(sys.stdin), bindings), sys.stdout, ensure_ascii=False)
    except Exception:
        # Subprocess diagnostics must not contain deployment configuration or event data.
        sys.exit(1)
