from __future__ import annotations

import importlib
import os
import re
from dataclasses import fields
from pathlib import Path

from .domain import Event, Grant, Scope, Target, identifier, parse_timestamp, read_json, text_value
from .gateway import GatewayClient, gateway_id, gateway_origin
from .logs import ElkLogSource, ElkTransport, MemoryLogSource
from .report import project_timeline
from .source import open_dogstack, verified_tool_grant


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
        self.bindings: dict[str, dict] = {}
        self.project_keys: dict[str, str] = {}
        self.snapshot_versions: dict[str, set[tuple[str, str, str, str]]] = {}
        self.pilot = None
        if "gateway" in config:
            self._configure_gateway(config["gateway"])

    def _configure_gateway(self, config: dict) -> None:
        origin = gateway_origin(config["origin"])
        tenants = config["tenants"]
        projects = set()
        for tenant, settings in tenants.items():
            project, key = settings["project_id"], settings["project_key_env"]
            if (not identifier(tenant) or not gateway_id(project) or project in projects
                    or not re.fullmatch(r"[A-Z_][A-Z0-9_]*", key) or key in self.project_keys.values()):
                raise ValueError("each tenant requires its own Corgi Project and key")
            projects.add(project)
            self.project_keys[tenant] = key
            self.snapshot_versions[tenant] = set()

        for dataset in config.get("source_datasets", []):
            tenant_ids = dataset["tenant_ids"]
            if (not text_value(dataset["owner"]) or not isinstance(tenant_ids, list) or not tenant_ids
                    or any(tenant not in tenants for tenant in tenant_ids)):
                raise ValueError("source dataset requires an owner and explicit tenant grants")
            for version in dataset["snapshots"]:
                service, repo, ref, digest = (version[key] for key in
                                              ("service", "repo", "snapshot_ref", "content_digest"))
                if (not identifier(service) or not text_value(repo, 512) or not text_value(ref, 512)
                        or not re.fullmatch(r"sha256:[a-f0-9]{64}", digest)):
                    raise ValueError("source dataset requires exact snapshot versions")
                for tenant in tenant_ids:
                    self.snapshot_versions[tenant].add((service, repo, ref, digest))

        environments = {}
        workspaces = {}
        log_partitions = {}
        for name, target in self.config["targets"].items():
            settings = target.get("gateway")
            if settings is None:
                continue
            tenant, workspace, agent = (settings[key] for key in ("tenant_id", "workspace_id", "agent_id"))
            if tenant not in tenants or not all(map(gateway_id, (workspace, agent))):
                raise ValueError("invalid Gateway target binding")
            environment = target["environment"]
            if (environments.setdefault((tenant, workspace), environment) != environment
                    or workspaces.setdefault((tenant, environment), workspace) != workspace):
                raise ValueError("each environment requires a distinct Workspace within the tenant")
            elk = target.get("elk")
            synthetic = target.get("synthetic_events")
            partitions = []
            if elk is not None:
                endpoint = elk["endpoint"].lower().rstrip("/")
                partitions = [("elk", endpoint, index) for index in elk["indices"]]
                partitions.append(("elk_key", elk["api_key_env"]))
            if synthetic is not None:
                path = (self.base / synthetic).resolve()
                partitions += [("fixture", path, environment, target["application"], service)
                               for service in target["services"]]
            if any(log_partitions.setdefault(partition, tenant) != tenant for partition in partitions):
                raise ValueError("Gateway tenants require separate log partitions and credentials")
            self.bindings[name] = {
                "tenant_id": tenant, "project_id": tenants[tenant]["project_id"],
                "workspace_id": workspace, "agent_id": agent, "origin": origin,
            }
        pilot = config.get("pilot")
        if pilot is not None:
            self.pilot = (pilot["tenant_id"], pilot["workspace_id"])
            if self.pilot not in environments:
                raise ValueError("pilot Workspace has no target binding")

    def grant(self, principal: str, target: str, case_id: str) -> Grant:
        record = self.config.get("readers", {}).get(principal, {}).get(target)
        if record is None or target not in self.config["targets"]:
            raise PermissionError("沒有此案件的存取權限")
        tenant = self.bindings.get(target, {}).get("tenant_id")
        if record.get("tenant_id") != tenant:
            raise PermissionError("沒有此案件的存取權限")
        cases = record.get("cases", [])
        if cases != "*" and (not isinstance(cases, list) or not all(map(identifier, cases))):
            raise ValueError("reader grant requires a case list or an explicit target-wide grant")
        grant = Grant(target, record["role"], None if cases == "*" else frozenset(cases),
                      _pairs(record.get("source_repos", [])), tenant_id=tenant)
        grant.require(target, case_id, tenant_id=tenant)
        return grant

    def target(self, target: str) -> Target:
        record = self.config["targets"][target]
        if not isinstance(record["services"], list) or not isinstance(record["codes"], dict) or any(
            not isinstance(values, list) for values in record["codes"].values()
        ):
            raise ValueError("site requires explicit lists of services and mapped error codes")
        binding = self.bindings.get(target)
        tenant = binding["tenant_id"] if binding else None
        scope = Scope(target, record["environment"], record["application"], tuple(record["services"]), tenant)
        codes = {code: tuple(values) for code, values in record["codes"].items()}
        options = {field.name: record[field.name] for field in fields(Target)
                   if field.name in record and field.name not in {"scope", "codes", "source_repos", "source_versions"}}
        versions = frozenset(self.snapshot_versions[tenant]) if tenant is not None else None
        return Target(scope, codes, source_repos=_pairs(record.get("source_repos", [])),
                      source_versions=versions, **options)

    def background_enabled(self, target: str) -> bool:
        binding = self.bindings.get(target)
        return binding is not None and self.pilot == (binding["tenant_id"], binding["workspace_id"])

    def gateway_client(self, binding: dict) -> GatewayClient:
        key_env = self.project_keys[binding["tenant_id"]]
        return GatewayClient(binding["origin"], os.environ.get(key_env))

    def _resolver(self, target: Target, grant: Grant, principal: str, *, tool_grant=None, report=False):
        config = self.config.get("dogstack", {}).get("targets", {}).get(target.scope.target)
        binding = self.bindings.get(target.scope.target)
        if config is not None and binding is not None and (
            config["project"], config["workspace"]
        ) != (binding["project_id"], binding["workspace_id"]):
            raise ValueError("Dogstack requires the same Corgi Project and Workspace as the target")
        repos = target.source_repos
        if binding is not None or report:
            repos = repos & grant.source_repos if grant.role == "engineer" else frozenset()
        return open_dogstack(config, principal=principal, repos=repos, tool_grant=tool_grant)

    def resolver(self, target: Target, grant: Grant, principal: str):
        return self._resolver(target, grant, principal)

    def tool_resolver(self, target_name: str, case_id: str, metadata: dict, *, task_id: str):
        binding = self.bindings.get(target_name)
        if binding is None:
            raise PermissionError("Corgi 工具授權無效")
        identity = verified_tool_grant(metadata, binding, task_id)
        principal = identity["user_id"]
        grant = self.grant(principal, target_name, case_id)
        return self._resolver(self.target(target_name), grant, principal, tool_grant=identity)

    def project_timeline(self, timeline: list[dict], target: Target, grant: Grant, principal: str) -> list[dict]:
        visible = project_timeline(timeline, target, grant)
        if not any(row["source"]["status"] in ("resolved", "ambiguous", "pending_snapshot") for row in visible):
            return visible
        with self._resolver(target, grant, principal, report=True) as resolver:
            for row in visible:
                source = row["source"]
                if source["status"] in ("resolved", "ambiguous", "pending_snapshot"):
                    row["source"] = (
                        resolver.revalidate(row, source, environment=target.scope.environment)
                        if resolver is not None else {"status": "unavailable"}
                    )
        return visible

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
        config = self.config["targets"][target.scope.target]
        return CallableModel(config["model_adapter"]) if (
            "gateway" not in self.config and "synthetic_events" in config and config.get("model_adapter") is not None
        ) else None

    def case_database(self) -> Path:
        return self.base / self.config["case_db"]
