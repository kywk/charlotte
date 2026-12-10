from __future__ import annotations

import re
from contextlib import contextmanager
from dataclasses import dataclass
from os import environ
from typing import Protocol

from .domain import Event, Target, stable_id, text_value, utc_text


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


PURPOSE = "incident-analysis"
NO_DEPLOYMENT = "no_deployment"


def _empty_source(status: str) -> dict:
    return {"status": status, "deployments": [], "locations": [], "coverage": []}


def _snapshot_ref(service: str, commit: str) -> str:
    return f"dogstack:{service}:{commit}"


class DogstackResolver:
    def __init__(self, connection, reader, config: dict, locators: tuple[Locator, ...], *, repos):
        self.connection = connection
        self.reader = reader
        self.environment = config.get("environment")
        self.services = config.get("services", {})
        self.repos = repos
        self.locators = locators

    def resolve(self, target: Target, event: Event, event_ref: str) -> dict:
        from psycopg import Error

        try:
            return self._resolve(target, event, event_ref)
        except Error as error:
            raise OSError("Dogstack query failed") from error

    def _resolve(self, target: Target, event: Event, event_ref: str) -> dict:
        from dogstack.deployment import resolve_deployment

        if not target.scope.contains(event):
            return {"status": "restricted"}
        if not any(service == event.service for service, _ in self.repos):
            return _empty_source(NO_DEPLOYMENT)
        service = self.services.get(event.service, event.service)
        query = {
            "environment": self.environment or event.environment, "service": service,
            "at": event.timestamp, "instance": event.instance_id, "artifact": event.artifact_id,
        }
        resolution = resolve_deployment(self.connection, self.reader, **query)
        if resolution.status == "no_version":
            return _empty_source(NO_DEPLOYMENT)

        snapshots = {candidate.commit: candidate.snapshot for candidate in resolution.candidates}
        rows = self._deployment_metadata(query, snapshots)
        versions = {}
        deployments = []
        for commit, artifact, instance, started, ended, repo, extractor, digest, schema, config_digest in rows:
            ref = snapshots[commit]
            snapshot = None
            if ref is not None:
                if (
                    digest != ref.content_digest
                    or (event.service, repo) not in self.repos
                    or not target.allows_snapshot(event.service, repo, _snapshot_ref(service, commit), digest)
                ):
                    continue
                snapshot = {
                    "service": event.service, "repo": repo, "commit": commit,
                    "snapshot_ref": _snapshot_ref(service, commit), "content_digest": digest,
                    "config_digest": config_digest, "extractor_name": extractor["name"],
                    "extractor_version": extractor["version"], "schema_version": schema, "preview": False,
                }
            versions[commit] = snapshot
            # Deployment IDs belong to Dogstack. The old release label has no equivalent.
            if snapshot is not None or target.source_versions is None:
                deployments.append({
                    "artifact": artifact, "instance": instance, "from": utc_text(started),
                    "until": utc_text(ended) if ended else None, "snapshot": snapshot,
                })

        if not versions:
            return _empty_source(NO_DEPLOYMENT)
        if len(versions) > 1:
            status = "ambiguous"
        else:
            status = "pending_snapshot" if next(iter(versions.values())) is None else "resolved"
        record = {**_empty_source(status), "deployments": deployments}
        if status == "resolved":
            record["locations"] = self._locations(next(iter(versions.values())), event, event_ref)
        return record

    def _deployment_metadata(self, query: dict, snapshots: dict) -> list:
        from dogstack.access import authorized_read

        # The deployment client groups by commit and omits row intervals and repository metadata.
        # Read those fields under Dogstack's reader scope and require the same candidate commits.
        with authorized_read(self.connection, self.reader, "charlotte_deployment_metadata") as scope:
            if scope is None:
                return []
            rows = self.connection.execute(
                """SELECT d.commit_sha, d.artifact, d.instance, d.started_at, d.ended_at,
                          s.repo, s.extractor, s.content_digest, s.schema_version, s.config_digest
                   FROM deployment AS d
                   LEFT JOIN (snapshot AS s JOIN snapshot_release AS r ON r.snapshot_id = s.id)
                     ON s.service_id = d.service_id AND s.commit_sha = d.commit_sha
                   WHERE d.environment = %(environment)s AND d.service_id = %(service)s
                     AND d.started_at <= %(at)s AND (d.ended_at IS NULL OR d.ended_at > %(at)s)
                     AND (%(instance)s::text IS NULL OR d.instance = %(instance)s)
                     AND (%(artifact)s::text IS NULL OR d.artifact = %(artifact)s)
                   ORDER BY d.started_at, d.ended_at NULLS FIRST, d.artifact, d.instance, d.commit_sha""",
                query,
            ).fetchall()
            if {row[0] for row in rows} != snapshots.keys():
                return []
            scope.match(*(snapshot for snapshot in snapshots.values() if snapshot is not None))
            return rows

    def _locations(self, version, event: Event, event_ref: str) -> list[dict]:
        locators = [item for item in self.locators if item.snapshot_ref == version["snapshot_ref"]
                    and item.content_digest == version["content_digest"]]
        symbol_matches = [item for item in locators if event.symbol and event.symbol == item.symbol]
        code_matches = [item for item in locators if event.error_code and event.error_code == item.error_code]
        result = {}
        for item in symbol_matches or code_matches:
            location_id = stable_id("L", event_ref, version["content_digest"], item.file, item.line, item.symbol)
            result[location_id] = {
                "id": location_id, "repo": version["repo"], "commit": version["commit"],
                "snapshot_ref": version["snapshot_ref"], "file": item.file, "line": item.line,
                "symbol": item.symbol, "matched_by": "symbol" if symbol_matches else "error_code",
            }
        return sorted(result.values(), key=lambda location: (location["file"], location["line"] or 0, location["id"]))



@contextmanager
def open_dogstack(config: dict | None, *, principal: str, repos, locations=()):
    if config is None or not (dsn := environ.get(config["dsn_env"])):
        yield None
        return
    try:
        from dogstack.access import ReaderIdentity
        from psycopg import Error, connect
    except ImportError:
        yield None
        return

    try:
        connection = connect(dsn, autocommit=True, connect_timeout=5)
    except Error:
        yield None
        return
    reader = ReaderIdentity(
        consumer=config["consumer"], purpose=PURPOSE, user_id=principal,
        project=config["project"], workspace=config["workspace"],
    )
    with connection:
        yield DogstackResolver(connection, reader, config, tuple(Locator(**row) for row in locations), repos=repos)
