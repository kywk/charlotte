from __future__ import annotations

import importlib
import os
import re
from dataclasses import fields
from pathlib import Path

from .domain import Event, Grant, Scope, Target, identifier, parse_timestamp, read_json
from .logs import ElkLogSource, ElkTransport, MemoryLogSource


def _pairs(values) -> frozenset[tuple[str, str]]:
    if not isinstance(values, list) or any(not isinstance(pair, list) or len(pair) != 2
                                          or not all(isinstance(item, str) for item in pair) for pair in values):
        raise ValueError("source permissions require [service, repo] pairs")
    return frozenset(tuple(pair) for pair in values)


def load_events(path: Path) -> tuple[Event, ...]:
    normalized = {field.name for field in fields(Event)}
    events = []
    for row in read_json(path):
        # Synthetic raw fields have the same projection boundary as ELK fields.
        values = {key: value for key, value in row.items() if key in normalized}
        values["timestamp"] = parse_timestamp(values["timestamp"])
        events.append(Event(**values))
    return tuple(events)


class CallableModel:
    def __init__(self, reference: str):
        if not isinstance(reference, str) or not re.fullmatch(r"[\w.]+:\w+", reference):
            raise ValueError("model adapter must name a trusted module:callable")
        self.module, self.function = reference.split(":", 1)

    def analyze(self, packet: dict, *, timeout: float) -> dict:
        adapter = getattr(importlib.import_module(self.module), self.function)
        return adapter(packet, timeout=timeout)


class Site:
    def __init__(self, config: dict, base: Path):
        self.config = config
        self.base = base

    def grant(self, principal: str, target: str, case_id: str) -> Grant:
        record = self.config.get("readers", {}).get(principal, {}).get(target)
        if record is None or target not in self.config["targets"]:
            raise PermissionError("沒有此案件的存取權限")
        cases = record.get("cases", [])
        if cases != "*" and (not isinstance(cases, list) or not all(map(identifier, cases))):
            raise ValueError("reader grant requires a case list or an explicit target-wide grant")
        grant = Grant(target, record["role"], None if cases == "*" else frozenset(cases),
                      _pairs(record.get("source_repos", [])))
        grant.require(target, case_id)
        return grant

    def target(self, target: str) -> Target:
        record = self.config["targets"][target]
        if not isinstance(record["services"], list) or not isinstance(record["codes"], dict) or any(
            not isinstance(values, list) for values in record["codes"].values()
        ):
            raise ValueError("site requires explicit lists of services and mapped error codes")
        scope = Scope(target, record["environment"], record["application"], tuple(record["services"]))
        codes = {code: tuple(values) for code, values in record["codes"].items()}
        options = {field.name: record[field.name] for field in fields(Target)
                   if field.name in record and field.name not in {"scope", "codes", "source_repos"}}
        return Target(scope, codes, source_repos=_pairs(record.get("source_repos", [])), **options)

    def logs(self, target: Target):
        config = self.config["targets"][target.scope.target]
        elk = config.get("elk")
        fixture = config.get("synthetic_events")
        if elk is not None and fixture is not None:
            raise ValueError("configure one log source per target")
        if elk is not None:
            key_env = elk["api_key_env"]
            if not re.fullmatch(r"[A-Z_][A-Z0-9_]*", key_env):
                raise ValueError("invalid API key environment name")
            transport = ElkTransport(elk["endpoint"], os.environ.get(key_env))
            return ElkLogSource(target.scope, elk["indices"], elk["fields"], transport)
        if fixture is not None:
            try:
                return MemoryLogSource(load_events(self.base / fixture))
            except OSError:
                return None
        return None

    def model(self, target: Target) -> CallableModel | None:
        config = self.config["targets"][target.scope.target].get("model_adapter")
        return CallableModel(config) if config is not None else None

    def case_database(self) -> Path:
        return self.base / self.config["case_db"]
