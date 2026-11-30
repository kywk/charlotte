from __future__ import annotations

import json
import re
from dataclasses import dataclass
from datetime import datetime, timedelta
from urllib.error import HTTPError
from urllib.parse import quote, urlsplit
from urllib.request import Request, build_opener

from .domain import parse_timestamp
from .logs import _NoRedirect


_MAX_JSON = 1024 * 1024
_STATES = {"queued", "running", "waiting_input", "cancelling", "succeeded", "failed", "cancelled"}
_REASONS = {
    "no_eligible_node", "capacity_exhausted", "project_concurrency_exhausted", "model_not_ready",
    "model_budget_exhausted", "model_cost_route_unavailable", "cancelled", "policy_revoked",
    "lease_expired", "execution_failed", "input_required",
}
_ERRORS = {
    400: "invalid_request", 401: "unauthenticated", 403: "forbidden",
    404: "not_found", 409: "idempotency_conflict",
}


def gateway_id(value: object) -> bool:
    return isinstance(value, str) and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:-]{0,127}", value) is not None


def result_id(value: object) -> bool:
    return isinstance(value, str) and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,511}", value) is not None


def gateway_origin(endpoint: str) -> str:
    url = urlsplit(endpoint)
    loopback = url.hostname in ("localhost", "127.0.0.1", "::1")
    if (not (url.scheme == "https" or url.scheme == "http" and loopback)
            or not url.hostname or not re.fullmatch(r"[A-Za-z0-9.\-:\[\]]+", url.netloc)
            or url.port == 0 or url.path not in ("", "/") or url.query or url.fragment):
        raise ValueError("Gateway requires an HTTPS origin or a loopback HTTP origin")
    return f"{url.scheme}://{url.netloc}"


def json_body(document: object) -> bytes:
    return json.dumps(document, ensure_ascii=False, sort_keys=True, separators=(",", ":"), allow_nan=False).encode()


class GatewayError(OSError):
    def __init__(self, code: str):
        super().__init__(code)
        self.code = code


def _timestamp(value: str) -> datetime:
    if not isinstance(value, str) or "T" not in value:
        raise ValueError("invalid Gateway timestamp")
    instant = parse_timestamp(value)
    if instant.utcoffset() != timedelta(0):
        raise ValueError("Gateway timestamp must use UTC")
    return instant


@dataclass(frozen=True)
class Task:
    status: str
    created_at: datetime
    updated_at: datetime
    reason: str | None
    attempt_id: str | None
    lease_version: int | None
    result_ref: str | None


class GatewayClient:
    """The Corgi v1 consumer API, using the site's key and verified original user."""

    def __init__(self, origin: str, key: str | None, *, opener=None):
        self.origin = gateway_origin(origin)
        self._key = key
        self._opener = opener if opener is not None else build_opener(_NoRedirect())

    def _request(self, path: str, user_id: str, *, status: int, data: bytes | None = None) -> dict:
        if not isinstance(self._key, str) or not re.fullmatch(r"[A-Za-z0-9._~+/=-]+", self._key):
            raise GatewayError("credentials_unavailable")
        if not gateway_id(user_id):
            raise GatewayError("invalid_user")
        headers = {
            "Authorization": f"Bearer {self._key}", "X-Gateway-User-ID": user_id,
            "Accept": "application/json",
        }
        if data is not None:
            if len(data) > _MAX_JSON:
                raise GatewayError("input_too_large")
            headers["Content-Type"] = "application/json"
        request = Request(self.origin + path, data, headers)
        try:
            with self._opener.open(request, timeout=5) as response:
                if response.status != status:
                    raise GatewayError("invalid_response")
                raw = response.read(_MAX_JSON + 1)
        except HTTPError as error:
            with error:
                code = _ERRORS.get(error.code, "unavailable")
                if error.code == 403:
                    try:
                        if json.loads(error.read(4096))["error"]["code"] == "policy_denied":
                            code = "policy_denied"
                    except (ValueError, KeyError, TypeError, OSError):
                        pass
                raise GatewayError(code) from None
        except GatewayError:
            raise
        except OSError:
            raise GatewayError("unavailable") from None
        try:
            if len(raw) <= _MAX_JSON:
                document = json.loads(raw)
                if isinstance(document, dict):
                    return document
        except (ValueError, RecursionError):
            pass
        raise GatewayError("invalid_response")

    def submit(self, user_id: str, body: dict) -> str:
        result = self._request("/v1/tasks", user_id, status=202, data=json_body(body))
        task_id = result.get("task_id")
        if not gateway_id(task_id):
            raise GatewayError("invalid_response")
        return task_id

    def task(self, user_id: str, task_id: str, binding: dict) -> Task:
        if not gateway_id(task_id):
            raise GatewayError("invalid_response")
        body = self._request("/v1/tasks/" + quote(task_id, safe=""), user_id, status=200)
        try:
            if (body["task_id"], body["user_id"], body["project_id"], body["workspace_id"]) != (
                task_id, user_id, binding["project_id"], binding["workspace_id"]
            ) or "agent_id" in body and body["agent_id"] != binding["agent_id"]:
                raise ValueError("Gateway task is outside its original binding")
            state = body["status"]
            created, updated = _timestamp(body["created_at"]), _timestamp(body["updated_at"])
            if state not in _STATES or updated < created:
                raise ValueError("invalid Gateway task state")
            reason = body.get("reason_code")
            attempt = body.get("attempt")
            attempt_id, version = None, None
            if attempt is not None:
                attempt_id, version = attempt["attempt_id"], attempt["lease_version"]
                if not gateway_id(attempt_id) or type(version) is not int or version < 1:
                    raise ValueError("invalid Gateway lease")
            ref = body.get("result_ref") if state == "succeeded" else None
            if ref is not None and not result_id(ref):
                raise ValueError("invalid Gateway result reference")
        except (ValueError, KeyError, TypeError):
            raise GatewayError("invalid_response") from None
        return Task(state, created, updated, reason if isinstance(reason, str) and reason in _REASONS else None,
                    attempt_id, version, ref)
