from __future__ import annotations

from contextlib import contextmanager
from datetime import UTC, datetime
from os import environ
from typing import Protocol

from .domain import Event, Target, parse_timestamp, stable_id, text_value, utc_text
from .gateway import gateway_id


class SourceResolver(Protocol):
    def resolve(self, target: Target, event: Event, event_ref: str) -> dict: ...


PURPOSE = "incident-analysis"
NO_DEPLOYMENT = "no_deployment"


def _empty_source(status: str) -> dict:
    return {"status": status, "deployments": [], "locations": [], "coverage": []}


def _snapshot_ref(service: str, commit: str) -> str:
    return f"dogstack:{service}:{commit}"


class DogstackResolver:
    def __init__(self, connection, reader, config: dict, *, repos):
        self.connection = connection
        self.reader = reader
        self.environment = config.get("environment")
        self.services = config.get("services", {})
        self.repos = repos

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
            if ref is None and target.source_versions is not None:
                continue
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
            commit, snapshot = next(iter(versions.items()))
            record["locations"], record["coverage"] = self._locations(
                snapshots[commit], snapshot, event_ref, symbol=event.symbol, error_code=event.error_code,
            )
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

    def revalidate(self, row: dict, source: dict, *, environment: str) -> dict:
        from dogstack.deployment import resolve_deployment
        from psycopg import Error

        if source["status"] not in ("resolved", "ambiguous", "pending_snapshot"):
            return source

        service = self.services.get(row["service"], row["service"])
        try:
            if all(entry["snapshot"] is None for entry in source["deployments"]):
                resolution = resolve_deployment(
                    self.connection, self.reader, environment=self.environment or environment,
                    service=service, at=parse_timestamp(row["timestamp"]),
                    instance=row["instance_id"], artifact=row["artifact_id"],
                )
                if resolution.status in ("snapshot_not_ready", "ambiguous_version"):
                    return source
                return _empty_source(NO_DEPLOYMENT)
            return self._revalidate_versions(row, source, service)
        except Error:
            return _empty_source("unavailable")

    def _revalidate_versions(self, row: dict, source: dict, service: str) -> dict:
        from dogstack.access import authorized_read
        from dogstack.store import SnapshotRef

        versions = {entry["snapshot"]["commit"]: entry["snapshot"] for entry in source["deployments"]
                    if entry["snapshot"] is not None}
        with authorized_read(self.connection, self.reader, "charlotte_revalidate_snapshot") as scope:
            if scope is None or not versions:
                return _empty_source(NO_DEPLOYMENT)
            current = self.connection.execute(
                """SELECT s.id, s.commit_sha, s.repo, s.content_digest
                   FROM snapshot AS s JOIN snapshot_release AS r ON r.snapshot_id = s.id
                   WHERE s.service_id = %s AND s.commit_sha = ANY(%s)""",
                (service, list(versions)),
            )
            refs = {}
            for snapshot_id, commit, repo, digest in current:
                saved = versions[commit]
                if (saved["snapshot_ref"], saved["repo"], saved["content_digest"]) == (
                    _snapshot_ref(service, commit), repo, digest,
                ):
                    refs[commit] = SnapshotRef(snapshot_id, service, commit, digest)
            scope.match(*refs.values())
        if not refs:
            return _empty_source(NO_DEPLOYMENT)

        # Pending rows without references can only be kept when the other candidates remain visible.
        if source["status"] == "ambiguous" and refs.keys() == versions.keys():
            return source
        deployments = [entry for entry in source["deployments"] if entry["snapshot"] is not None
                       and entry["snapshot"]["commit"] in refs]
        if source["status"] == "ambiguous":
            return {**source, "deployments": deployments, "locations": [], "coverage": []}

        commit, ref = next(iter(refs.items()))
        symbol = next((item["symbol"] for item in source["locations"] if item["matched_by"] == "symbol"), None)
        locations, coverage = self._locations(
            ref, versions[commit], row["id"], symbol=symbol, error_code=row["error_code"],
        )
        visible = {location["id"] for location in locations}
        return {
            **source, "deployments": deployments,
            "locations": [location for location in source["locations"] if location["id"] in visible],
            "coverage": [gap for gap in source["coverage"] if gap in coverage],
        }

    def _locations(self, ref, version: dict, event_ref: str, *, symbol=None, error_code=None):
        from dogstack.graph import graph, locate_error
        from dogstack.read import get

        query = {"service": ref.service, "commit": ref.commit}
        coverage = set()
        locations = {}

        def remember(evidence, symbol, matched_by):
            for item in evidence:
                file = item["file"]
                if (not text_value(file, 512) or "\\" in file
                        or any(part in ("", ".", "..") for part in file.split("/"))):
                    continue
                line = item.get("line")
                if line is None and symbol is None:
                    continue
                location_id = stable_id("L", event_ref, ref.content_digest, file, line, symbol)
                locations[location_id] = {
                    "id": location_id, "repo": version["repo"], "commit": ref.commit,
                    "snapshot_ref": version["snapshot_ref"], "file": file, "line": line,
                    "symbol": symbol, "matched_by": matched_by,
                }

        def collect_gaps(result):
            coverage.update((gap.kind, gap.reason) for gap in result.coverage_gaps if gap.snapshot == ref)
            if result.status == "partial_coverage":
                coverage.update(("path_stopped", path.stop_reason) for path in result.paths
                                if path.start.snapshot == ref and path.stop_reason != "leaf")

        if symbol:
            selected = get(self.connection, self.reader, **query, kind="symbol", symbol=symbol)
            if selected.snapshot == ref:
                for entity in selected.entities:
                    evidence = list(entity["evidence"])
                    definitions = graph(
                        self.connection, self.reader, **query, kind="symbol", entity_id=entity["id"],
                        relation_kinds=("defined_in",),
                    )
                    collect_gaps(definitions)
                    for node in definitions.nodes:
                        if node.ref.snapshot == ref and node.ref.kind == "evidence":
                            evidence.extend(node.evidence)
                    remember(evidence, symbol, "symbol")

        if not locations and error_code:
            result = locate_error(self.connection, self.reader, **query, code=error_code)
            collect_gaps(result)
            nodes = {node.ref: node for node in result.nodes if node.ref.snapshot == ref}
            raises = {
                relation.ordinal: relation for path in result.paths for relation in path.relations
                if relation.kind == "raises" and relation.snapshot == ref
                and relation.target.snapshot == ref and relation.source in nodes
            }
            for relation in raises.values():
                node = nodes[relation.source]
                symbol = node.entity["attributes"].get("symbol") if node.entity else None
                evidence = relation.evidence or node.evidence
                if not evidence:
                    evidence = tuple(item for path in result.paths for edge in path.relations
                                     if edge.kind == "defined_in" and edge.source == relation.source
                                     and edge.target in nodes for item in nodes[edge.target].evidence)
                remember(evidence, symbol, "error_code")

        return (
            sorted(locations.values(), key=lambda row: (row["file"], row["line"] or 0, row["id"])),
            [{"kind": kind, "reason": reason} for kind, reason in sorted(coverage)],
        )


def verified_tool_grant(metadata: dict, binding: dict, task_id: str) -> dict:
    """Validate the claims supplied by the host after Corgi tool authentication."""
    try:
        expires = metadata["expires_at"]
        if isinstance(expires, str):
            expires = parse_timestamp(expires)
        user = metadata["user_id"]
        if (not gateway_id(user) or not gateway_id(task_id) or metadata["task"] != task_id
                or metadata["project"] != binding["project_id"] or metadata["workspace"] != binding["workspace_id"]
                or not isinstance(expires, datetime) or expires.utcoffset() is None or expires <= datetime.now(UTC)):
            raise ValueError
    except (KeyError, TypeError, ValueError):
        raise PermissionError("Corgi 工具授權無效") from None
    return {"user_id": user, "task_id": task_id, "expires_at": expires}


@contextmanager
def open_dogstack(config: dict | None, *, principal: str, repos, tool_grant=None):
    if config is None or not (dsn := environ.get(config["dsn_env"])):
        yield None
        return
    try:
        from dogstack.access import ReaderIdentity
        from psycopg import Error, connect
    except ImportError:
        yield None
        return

    identity = tool_grant if tool_grant is not None else {"user_id": principal}
    reader = ReaderIdentity(
        consumer=config["consumer"], purpose=PURPOSE,
        project=config["project"], workspace=config["workspace"], **identity,
    )
    try:
        connection = connect(dsn, autocommit=True, connect_timeout=5)
    except Error:
        yield None
        return
    with connection:
        yield DogstackResolver(connection, reader, config, repos=repos)
