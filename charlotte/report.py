from __future__ import annotations

from .domain import Grant, Target


def evidence_ids(timeline: list[dict]) -> set[str]:
    return {row["id"] for row in timeline} | {
        loc["id"] for row in timeline for loc in row["source"].get("locations", ())
    }


def source_gaps(timeline: list[dict]) -> set[str]:
    gaps = set()
    for row in timeline:
        source = row["source"]
        if source["status"] != "resolved":
            gaps.add(f"source_{source['status']}")
            continue
        if source["coverage"]:
            gaps.add("source_partial_coverage")
        if (row["error_code"] or row["symbol_present"] or row["outcome"] in ("error", "timeout")) and not source["locations"]:
            gaps.add("source_location_missing")
    return gaps


def _source_view(source: dict, service: str, repos: frozenset[tuple[str, str]]) -> dict:
    if not any(permitted_service == service for permitted_service, _ in repos):
        return {"status": "restricted"}
    if "deployments" not in source:
        return dict(source)
    versions = []
    restricted = False
    for version in source["deployments"]:
        snapshot = version["snapshot"]
        if snapshot is not None and (service, snapshot["repo"]) not in repos:
            restricted = True
            continue
        versions.append(version)
    if restricted and not versions:
        return {"status": "restricted"}
    return {
        **source, "deployments": versions,
        "locations": [location for location in source["locations"] if (service, location["repo"]) in repos],
        "coverage": [] if restricted else source["coverage"],
    }


def _progress(record: dict, gaps: set[str]) -> tuple[str, str]:
    if record["selected"]:
        if gaps:
            return "handoff", "已保留目前找到的資料，待工程師補查。"
        return "handoff", "已保留調查紀錄，交由工程師接手。"
    if record["candidates"]:
        return "awaiting_clues", "請補充畫面名稱、服務或畫面參照編號，以縮小候選範圍。"
    if record["search_status"] == "empty" and not record["truncated"]:
        return "no_matches", "此時間窗內查無符合的事件，請確認發生時間、時區與畫面碼。"
    return "search_incomplete", "搜尋資料不完整，請保留報案並重試。"


def view_report(record: dict, target: Target, grant: Grant) -> dict:
    """Project saved facts using the reader's current access to the case and source repos."""
    intake = record["intake"]
    grant.require(target.scope.target, intake["case_id"])
    if record["scope"] != target.scope.record():
        raise PermissionError("案件的原始調查範圍與目前授權不符")
    gaps = set(record["gaps"])
    progress, next_step = _progress(record, gaps)
    view = {
        "intake": {key: intake[key] for key in ("case_id", "code", "reported_at", "timezone", "at")},
        "target": target.scope.target,
        "window": {key: record["queries"][0][key] for key in ("start", "end")},
        "search_status": record["search_status"], "truncated": record["truncated"],
        "selected": record["selected"], "selection_basis": record["selection_basis"],
        "progress": progress, "next_step": next_step,
    }
    if grant.role == "support":
        view["candidates"] = [{
            "id": item["id"], "nearest_offset_seconds": item["nearest_offset_seconds"],
            "hits": [{key: hit[key] for key in ("timestamp", "offset_seconds")} for hit in item["hits"]],
        } for item in record["candidates"]]
        return view

    repos = target.source_repos & grant.source_repos
    timeline = [{**row, "source": _source_view(row["source"], row["service"], repos)} for row in record["timeline"]]
    visible = evidence_ids(timeline)
    omitted_source = any(current["source"] != previous["source"] for current, previous in zip(timeline, record["timeline"]))
    hypotheses = [item for item in record["hypotheses"] if set(item["support"] + item["against"]) <= visible
                  and (item["origin"] != "model" or not omitted_source)]
    gaps |= source_gaps(timeline)
    if record["selected"] and not hypotheses:
        gaps.add("insufficient_evidence")
    actions = []
    if "multiple_candidates" in gaps:
        actions.append("從同碼候選補問畫面線索，或選取客服已確認的候選。")
    if any(gap.startswith(("search_", "trace_", "correlation_", "followup_")) for gap in gaps):
        actions.append("核對報案時間與查詢完整度，依已授權的事件參照補查追蹤資料。")
    if any(gap.startswith("source_") for gap in gaps):
        actions.append("核對事發實例、建置識別、部署區間與對應快照。")
    if hypotheses:
        actions.append("沿事件與版本化程式參照查證候選原因，與可用的反證比對。")
    view.update({
        "scope": record["scope"], "candidates": record["candidates"], "timeline": timeline,
        "queries": record["queries"], "hypotheses": hypotheses, "gaps": sorted(gaps),
        "analysis_status": "needs_evidence" if gaps or not hypotheses else "hypotheses_available",
        "model": record["model"], "handoff": actions,
    })
    return view
