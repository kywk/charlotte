from __future__ import annotations

from pathlib import Path

from .domain import Grant, Intake, IntakeError, read_json, stable_id
from .logs import MemoryLogSource
from .report import view_report
from .site import Site, load_events
from .source import open_dogstack
from .workflow import investigate


SCENARIOS = ("C1", "C2", "C3", "C4", "C5", "C6")
FIXTURES = Path(__file__).resolve().parents[1] / "fixtures"


class _ReplayModel:
    def __init__(self, mode: str):
        self.mode = mode
        self.packets: list[dict] = []

    def analyze(self, packet: dict, *, timeout: float) -> dict:
        self.packets.append(packet)
        if self.mode == "offline":
            raise OSError("synthetic model outage")
        if self.mode == "cross_case":
            foreign_ref = stable_id("E", "C6", "demo-green", "sandbox", "other-checkout", "green-c6")
            current_ref = packet["events"][0]["id"]
            return {
                "lookups": [
                    {"kind": "correlation", "event": foreign_ref},
                    {"kind": "correlation", "event": current_ref, "case": "C6"},
                    {"kind": "trace", "event": current_ref},
                ],
                "hypotheses": [{"statement": "其他案件的事件", "support": [foreign_ref], "against": []}],
            }
        return {"hypotheses": [{
            "statement": "畫面錯誤可能與已標記的事件有關。",
            "support": [packet["events"][0]["id"]], "against": [],
        }]}


def replay(scenario: str, *, view: str = "engineer") -> list[dict]:
    if scenario not in (*SCENARIOS, "all"):
        raise ValueError("unknown replay scenario")
    config = read_json(FIXTURES / "replay.json")
    site = Site(config, FIXTURES)
    events = load_events(FIXTURES / "events.json")
    results = []
    with open_dogstack(config["dogstack"], FIXTURES) as resolver:
        if resolver is None:
            raise IntakeError("dogstack_required", "重播需將 Dogstack checkout 加入 PYTHONPATH")
        for row in config["replays"]:
            case_id = row["scenario"]
            if scenario != "all" and case_id != scenario:
                continue
            target = site.target(row["target"])
            grant = Grant(target.scope.target, view, frozenset({case_id}), target.source_repos)
            intake = Intake.create(target, case_id, **row["intake"])
            model = _ReplayModel(row["model"]) if "model" in row else None
            record = investigate(target, grant, intake, MemoryLogSource(events, faults=row.get("faults")),
                                 resolver=resolver, model=model)
            result = {"scenario": case_id, "variant": row["variant"], "report": view_report(record, target, grant)}
            if view == "engineer" and model is not None:
                result["model_input"] = model.packets
            results.append(result)
    return results
