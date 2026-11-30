from __future__ import annotations

import re
from contextlib import contextmanager
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Protocol

from .domain import Event, Target, parse_timestamp, stable_id, text_value, utc_text


class SourceResolver(Protocol):
    def resolve(self, target: Target, event: Event, event_ref: str) -> dict: ...


@dataclass(frozen=True)
class Locator:
    snapshot_ref: str
    content_digest: str
    file: str
    line: int | None = None
    symbol: str | None = None
    error_code: str | None = None

    def __post_init__(self):
        if not text_value(self.snapshot_ref) or not re.fullmatch(r"sha256:[a-f0-9]{64}", self.content_digest):
            raise ValueError("source locator requires an exact snapshot reference and digest")
        if (not text_value(self.file, 512) or "\\" in self.file
                or any(part in ("", ".", "..") for part in self.file.split("/"))):
            raise ValueError("source locator requires a repo-relative POSIX file")
        if self.line is not None and (type(self.line) is not int or self.line < 1):
            raise ValueError("source locator line must be positive")
        if self.symbol is None and (self.error_code is None or self.line is None):
            raise ValueError("source locator requires a symbol or an error code with a line")
        if any(value is not None and not text_value(value) for value in (self.symbol, self.error_code)):
            raise ValueError("invalid source locator selector")


class DogstackResolver:
    def __init__(self, index, deployments: dict, locators: tuple[Locator, ...], *, repos=None):
        self.index = index
        self.deployments = deployments
        self.locators = locators
        self.repos = repos

    def resolve(self, target: Target, event: Event, event_ref: str) -> dict:
        from dogstack.index import QueryAccess, SnapshotSelector

        if not target.scope.contains(event):
            return {"status": "restricted"}
        access = QueryAccess(
            f"charlotte/{target.scope.tenant_id or 'local'}/{target.scope.target}", "incident",
            lambda reader, purpose, version: not version.preview
            and (self.repos is None or (version.service, version.repo) in self.repos)
            and target.allows_snapshot(version.service, version.repo, version.snapshot_ref, version.content_digest),
        )
        resolution = self.index.resolve_deployment(
            self.deployments.get(target.scope.target, ()), access=access,
            environment=event.environment, service=event.service, at=event.timestamp,
            instance_id=event.instance_id, artifact_id=event.artifact_id,
        )
        refs = sorted({candidate.deployment.snapshot_ref for candidate in resolution.candidates
                       if candidate.snapshot_ready})
        results = self.index.query(
            (SnapshotSelector(event.service, snapshot_ref=ref) for ref in refs), access=access,
        ) if refs else ()
        by_ref = {result.snapshots[0].snapshot_ref: result for result in results if result.snapshots}

        deployments = []
        for candidate in resolution.candidates:
            deployment = candidate.deployment
            result = by_ref.get(deployment.snapshot_ref)
            deployments.append({
                "release": deployment.release_id, "artifact": deployment.artifact_id,
                "instance": deployment.instance_id, "from": utc_text(deployment.effective_from),
                "until": utc_text(deployment.effective_until) if deployment.effective_until else None,
                "snapshot": asdict(result.snapshots[0]) if result is not None else None,
            })
        deployments.sort(key=lambda item: (
            item["from"], item["until"] or "", item["release"], item["artifact"], item["instance"] or "",
            item["snapshot"]["snapshot_ref"] if item["snapshot"] is not None else "",
        ))
        record = {"status": resolution.status.value, "deployments": deployments, "locations": [], "coverage": []}
        if record["status"] == "resolved" and not by_ref:
            record["status"] = "pending_snapshot"
        if record["status"] == "resolved":
            result, = by_ref.values()
            version, = result.snapshots
            record["coverage"] = [gap["kind"] for gap in result.coverage_gaps]
            record["locations"] = self._locations(version, event, event_ref)
        return record

    def _locations(self, version, event: Event, event_ref: str) -> list[dict]:
        locators = [item for item in self.locators if item.snapshot_ref == version.snapshot_ref
                    and item.content_digest == version.content_digest]
        symbol_matches = [item for item in locators if event.symbol and event.symbol == item.symbol]
        code_matches = [item for item in locators if event.error_code and event.error_code == item.error_code]
        result = {}
        for item in symbol_matches or code_matches:
            location_id = stable_id("L", event_ref, version.content_digest, item.file, item.line, item.symbol)
            result[location_id] = {
                "id": location_id, "repo": version.repo, "commit": version.commit,
                "snapshot_ref": version.snapshot_ref, "file": item.file, "line": item.line,
                "symbol": item.symbol, "matched_by": "symbol" if symbol_matches else "error_code",
            }
        return sorted(result.values(), key=lambda location: (location["file"], location["line"] or 0, location["id"]))


@contextmanager
def open_dogstack(config: dict | None, base: Path, *, snapshot_refs: set[str] | None = None, repos=None):
    """Load CI exports into Dogstack without opening a writable shared database."""
    if config is None:
        yield None
        return
    try:
        from dogstack.deployments import Deployment
        from dogstack.index import SnapshotIndex
        from dogstack.snapshot import ContractError, read_json
    except ImportError:
        yield None
        return

    history = {}
    for row in config.get("deployments", []):
        record = dict(row)
        key = record.pop("target")
        record["effective_from"] = parse_timestamp(record["effective_from"])
        if record.get("effective_until") is not None:
            record["effective_until"] = parse_timestamp(record["effective_until"])
        history.setdefault(key, []).append(Deployment(**record))
    locators = tuple(Locator(**row) for row in config.get("locations", []))
    with SnapshotIndex(":memory:") as index:
        for ref, relative_path in sorted(config.get("snapshots", {}).items()):
            if snapshot_refs is not None and ref not in snapshot_refs:
                continue
            try:
                index.import_snapshot(ref, read_json(base / relative_path))
            except (OSError, ContractError):
                # A deployment remains visible while its CI export is missing or invalid.
                continue
        yield DogstackResolver(index, history, locators, repos=repos)
