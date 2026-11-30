from __future__ import annotations

import hashlib
import json
import re
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from pathlib import Path
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError


class IntakeError(ValueError):
    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code


def read_json(path: Path):
    def unique_members(pairs):
        result = dict(pairs)
        if len(result) != len(pairs):
            raise ValueError("duplicate JSON member")
        return result

    with path.open(encoding="utf-8") as stream:
        return json.load(stream, object_pairs_hook=unique_members)


def identifier(value: str) -> bool:
    return isinstance(value, str) and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,63}", value) is not None


def text_value(value: object, limit: int = 256) -> bool:
    return isinstance(value, str) and 0 < len(value) <= limit and value.isprintable()


def stable_id(prefix: str, *parts: object) -> str:
    encoded = json.dumps(parts, sort_keys=True, ensure_ascii=False, separators=(",", ":"))
    return f"{prefix}-{hashlib.sha256(encoded.encode()).hexdigest()[:24]}"


def utc_text(value: datetime) -> str:
    return value.astimezone(timezone.utc).isoformat().replace("+00:00", "Z")


def parse_timestamp(value: str) -> datetime:
    if not isinstance(value, str) or not re.fullmatch(
        r"\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d{1,9})?)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)?", value
    ):
        raise ValueError("expected an ISO 8601 timestamp with time of day")
    return datetime.fromisoformat(value.removesuffix("Z") + "+00:00" if value.endswith("Z") else value)


def parse_timezone(label: str):
    if not text_value(label, 64):
        raise ValueError("invalid time zone")
    if re.fullmatch(r"[+-](?:[01]\d|2[0-3]):[0-5]\d", label):
        sign = 1 if label[0] == "+" else -1
        return timezone(sign * timedelta(hours=int(label[1:3]), minutes=int(label[4:])))
    try:
        return ZoneInfo(label)
    except (ValueError, ZoneInfoNotFoundError) as error:
        raise ValueError("invalid time zone") from error


@dataclass(frozen=True)
class Scope:
    target: str
    environment: str
    application: str
    services: tuple[str, ...]
    tenant_id: str | None = None

    def __post_init__(self):
        values = (self.target, self.environment, self.application, *self.services)
        if (not self.services or not all(map(identifier, values))
                or self.tenant_id is not None and not identifier(self.tenant_id)):
            raise ValueError("scope requires a target, environment, application and explicit services")
        object.__setattr__(self, "services", tuple(sorted(set(self.services))))

    def record(self) -> dict:
        record = {
            "target": self.target,
            "environment": self.environment,
            "application": self.application,
            "services": list(self.services),
        }
        if self.tenant_id is not None:
            record["tenant_id"] = self.tenant_id
        return record

    def contains(self, event: Event) -> bool:
        return (
            event.environment == self.environment
            and event.application == self.application
            and event.service in self.services
        )


@dataclass(frozen=True)
class Target:
    scope: Scope
    codes: dict[str, tuple[str, ...]]
    default_timezone: str | None = None
    window_seconds: int = 60
    result_limit: int = 100
    query_seconds: float = 3
    correlation: bool = False
    followup_limit: int = 2
    analysis_seconds: float = 5
    source_repos: frozenset[tuple[str, str]] = frozenset()
    source_versions: frozenset[tuple[str, str, str, str]] | None = None
    legacy_tenant_id: str | None = None

    def __post_init__(self):
        limits = (
            (self.window_seconds, 1, 3600, int), (self.result_limit, 1, 500, int),
            (self.query_seconds, 0.01, 60, float), (self.followup_limit, 0, 10, int),
            (self.analysis_seconds, 0.01, 60, float),
        )
        for value, minimum, maximum, kind in limits:
            types = (int, float) if kind is float else (int,)
            if type(value) not in types or not minimum <= value <= maximum:
                raise ValueError("investigation limit is out of range")
        if self.default_timezone is not None:
            parse_timezone(self.default_timezone)
        if type(self.correlation) is not bool or not self.codes:
            raise ValueError("target requires an error code mapping and a boolean correlation policy")
        if any(not text_value(code) or not values or not all(map(text_value, values))
               for code, values in self.codes.items()):
            raise ValueError("invalid error code mapping")
        if any(service not in self.scope.services or not text_value(repo, 512)
               for service, repo in self.source_repos):
            raise ValueError("source permission is outside the target")
        if self.legacy_tenant_id is not None and self.legacy_tenant_id != self.scope.tenant_id:
            raise ValueError("legacy cases must be assigned to the target tenant")

    def allows_snapshot(self, service: str, repo: str, ref: str, digest: str) -> bool:
        return (service, repo) in self.source_repos and (
            self.source_versions is None or (service, repo, ref, digest) in self.source_versions
        )

    def require_record(self, record: dict, grant: Grant) -> None:
        grant.require(self.scope.target, record["intake"]["case_id"], tenant_id=self.scope.tenant_id)
        expected = self.scope.record()
        if self.legacy_tenant_id is not None and "tenant_id" not in record["scope"]:
            del expected["tenant_id"]
        if record["scope"] != expected:
            raise PermissionError("案件的原始調查範圍與目前授權不符")


@dataclass(frozen=True)
class Grant:
    target: str
    role: str
    cases: frozenset[str] | None = frozenset()
    source_repos: frozenset[tuple[str, str]] = frozenset()
    tenant_id: str | None = None

    def __post_init__(self):
        if self.role not in ("support", "engineer"):
            raise ValueError("unknown reader role")

    def require(self, target: str, case_id: str, *, tenant_id: str | None = None) -> None:
        if (self.target != target or self.tenant_id != tenant_id
                or self.cases is not None and case_id not in self.cases):
            raise PermissionError("沒有此案件的存取權限")


@dataclass(frozen=True)
class Intake:
    case_id: str
    code: str
    reported_at: str
    timezone: str
    at: datetime
    screen: str | None = None
    service: str | None = None
    reference: str | None = None

    @classmethod
    def create(cls, target: Target, case_id: str, code: str, reported_at: str,
               *, tz: str | None = None, screen: str | None = None,
               service: str | None = None, reference: str | None = None) -> Intake:
        if not identifier(case_id):
            raise IntakeError("invalid_case", "案件識別須為 1 到 64 個英數字元或 ._-，並以英數開頭")
        if code not in target.codes:
            raise IntakeError("unknown_code", "目標範圍未設定此畫面錯誤碼")
        if service is not None and service not in target.scope.services:
            raise IntakeError("invalid_service", "服務超出案件範圍")
        if any(value is not None and not text_value(value) for value in (screen, reference)):
            raise IntakeError("invalid_clue", "畫面或參照編號格式不符")
        try:
            clock_time = parse_timestamp(reported_at)
        except ValueError as error:
            raise IntakeError("invalid_time", "請以 ISO 8601 輸入日期及發生時間") from error

        if clock_time.utcoffset() is not None:
            label = tz if tz is not None else clock_time.isoformat()[-6:]
        else:
            label = tz if tz is not None else target.default_timezone
        if label is None:
            raise IntakeError("timezone_required", "請補充發生時間的時區或 UTC 位移")
        try:
            zone = parse_timezone(label)
            wall = clock_time.replace(tzinfo=None)
            instants = set()
            for fold in (0, 1):
                candidate = wall.replace(tzinfo=zone, fold=fold)
                instant = candidate.astimezone(timezone.utc)
                if instant.astimezone(zone).replace(tzinfo=None) == wall and (
                    clock_time.utcoffset() is None or clock_time.utcoffset() == candidate.utcoffset()
                ):
                    instants.add(instant)
            if len(instants) != 1:
                raise ValueError("local time is ambiguous, nonexistent or inconsistent")
            at, = instants
            window = timedelta(seconds=target.window_seconds)
            at - window, at + window  # Check that the full search window is representable.
        except (ValueError, OverflowError) as error:
            raise IntakeError("invalid_timezone", "時區與時間不符或時間有歧義，請確認 UTC 位移") from error
        return cls(case_id, code, reported_at, label, at, screen, service, reference)

    def record(self) -> dict:
        return {
            "case_id": self.case_id, "code": self.code, "reported_at": self.reported_at,
            "timezone": self.timezone, "at": utc_text(self.at), "screen": self.screen,
            "service": self.service, "reference": self.reference,
        }


@dataclass(frozen=True)
class Event:
    event_id: str
    timestamp: datetime
    environment: str
    application: str
    service: str
    index: str
    document_id: str
    error_code: str | None = None
    screen: str | None = None
    reference: str | None = None
    trace_id: str | None = None
    span_id: str | None = None
    parent_span_id: str | None = None
    correlation_id: str | None = None
    instance_id: str | None = None
    artifact_id: str | None = None
    symbol: str | None = None
    outcome: str | None = None

    def __post_init__(self):
        if self.timestamp.utcoffset() is None:
            raise ValueError("event time must have a UTC offset")
        object.__setattr__(self, "timestamp", self.timestamp.astimezone(timezone.utc))
        for name, value in vars(self).items():
            if name != "timestamp" and value is not None and not text_value(value):
                raise ValueError("invalid event field")
        if not all((self.event_id, self.index, self.document_id, self.service,
                    self.environment, self.application)):
            raise ValueError("event identity and scope are required")
        if self.outcome not in ("error", "timeout", "ok"):
            object.__setattr__(self, "outcome", "unknown")


@dataclass(frozen=True)
class Search:
    scope: Scope
    start: datetime
    end: datetime
    limit: int
    kind: str
    values: tuple[str, ...]
    service: str | None = None
    screen: str | None = None
    reference: str | None = None

    def __post_init__(self):
        if (self.start.utcoffset() is None or self.end.utcoffset() is None
                or not timedelta(0) < self.end - self.start <= timedelta(hours=2)
                or type(self.limit) is not int or not 1 <= self.limit <= 500):
            raise ValueError("search requires a bounded time window and hit limit")
        if (self.kind not in ("error_code", "trace", "correlation") or not self.values
                or not all(map(text_value, self.values)) or (self.kind != "error_code" and len(self.values) != 1)
                or (self.service is not None and self.service not in self.scope.services)):
            raise ValueError("invalid search scope or selector")

    def matches(self, event: Event) -> bool:
        if not self.scope.contains(event) or not self.start <= event.timestamp < self.end:
            return False
        if self.kind == "trace":
            return event.trace_id in self.values
        if self.kind == "correlation":
            return event.correlation_id in self.values
        return (
            self.kind == "error_code" and event.error_code in self.values
            and (self.service is None or event.service == self.service)
            and (self.screen is None or event.screen == self.screen)
            and (self.reference is None or event.reference == self.reference)
        )

    def record(self) -> dict:
        return {
            "scope": self.scope.record(), "start": utc_text(self.start), "end": utc_text(self.end),
            "limit": self.limit, "kind": self.kind, "values": list(self.values),
            "service": self.service, "screen": self.screen, "reference": self.reference,
        }
