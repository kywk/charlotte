from __future__ import annotations

import json
import os
import sqlite3
import stat
from pathlib import Path


def _document(value: object) -> str:
    return json.dumps(value, ensure_ascii=False, sort_keys=True, allow_nan=False)


class RevisionConflict(ValueError):
    pass


class CaseStore:
    """Private incident records, with atomic append and a stable revision per investigation."""

    def __init__(self, path: Path, *, writable: bool = False):
        if writable:
            path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        flags = os.O_NOFOLLOW | (os.O_CREAT | os.O_RDWR if writable else os.O_RDONLY)
        descriptor = os.open(path, flags, 0o600)
        try:
            metadata = os.fstat(descriptor)
            if (not stat.S_ISREG(metadata.st_mode) or metadata.st_uid != os.geteuid()
                    or metadata.st_mode & 0o077):
                raise PermissionError("案件資料庫須為目前服務帳號獨有的檔案")
        finally:
            os.close(descriptor)
        mode = "rw" if writable else "ro"
        self.connection = sqlite3.connect(f"{path.absolute().as_uri()}?mode={mode}", uri=True)
        if writable:
            try:
                self.connection.executescript("""
                    CREATE TABLE IF NOT EXISTS case_revisions (
                        target TEXT NOT NULL, case_id TEXT NOT NULL, revision INTEGER NOT NULL,
                        document TEXT NOT NULL, PRIMARY KEY (target, case_id, revision)
                    );
                    CREATE TABLE IF NOT EXISTS case_background (
                        target TEXT NOT NULL, case_id TEXT NOT NULL, revision INTEGER NOT NULL,
                        version INTEGER NOT NULL, document TEXT NOT NULL, PRIMARY KEY (target, case_id, revision)
                    );
                    CREATE TABLE IF NOT EXISTS case_budgets (
                        tenant TEXT NOT NULL, target TEXT NOT NULL, case_id TEXT NOT NULL,
                        started REAL NOT NULL, deadline REAL NOT NULL, query_limit INTEGER NOT NULL,
                        PRIMARY KEY (tenant, target, case_id)
                    );
                    CREATE TABLE IF NOT EXISTS case_followups (
                        tenant TEXT NOT NULL, target TEXT NOT NULL, case_id TEXT NOT NULL, query_id TEXT NOT NULL,
                        operation TEXT NOT NULL, reserved_until REAL NOT NULL, result TEXT,
                        PRIMARY KEY (tenant, target, case_id, query_id)
                    );
                    CREATE TABLE IF NOT EXISTS background_results (
                        result_ref TEXT PRIMARY KEY NOT NULL, document TEXT NOT NULL
                    );
                """)
            except sqlite3.Error:
                self.connection.close()
                raise
        self.has_background = writable or self.connection.execute(
            "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'case_background'"
        ).fetchone() is not None

    def __enter__(self) -> CaseStore:
        return self

    def __exit__(self, *_):
        self.connection.close()

    def get(self, target: str, case_id: str, revision: int | None = None) -> tuple[int, dict] | None:
        if revision is None:
            row = self.connection.execute(
                "SELECT revision, document FROM case_revisions WHERE target = ? AND case_id = ? "
                "ORDER BY revision DESC LIMIT 1", (target, case_id),
            ).fetchone()
        else:
            row = self.connection.execute(
                "SELECT revision, document FROM case_revisions WHERE target = ? AND case_id = ? AND revision = ?",
                (target, case_id, revision),
            ).fetchone()
        return (row[0], json.loads(row[1])) if row else None

    def _require_revision(self, target: str, case_id: str, revision: int | None) -> None:
        current, = self.connection.execute(
            "SELECT MAX(revision) FROM case_revisions WHERE target = ? AND case_id = ?", (target, case_id),
        ).fetchone()
        if current != revision:
            raise RevisionConflict("案件已有新修訂，請讀取最新修訂後重試")

    def append(self, record: dict, *, previous: int | None, background: dict | None = None) -> int:
        target, case_id = record["scope"]["target"], record["intake"]["case_id"]
        with self.connection:
            self.connection.execute("BEGIN IMMEDIATE")
            self._require_revision(target, case_id, previous)
            revision = (previous or 0) + 1
            self.connection.execute("INSERT INTO case_revisions VALUES (?, ?, ?, ?)",
                                    (target, case_id, revision, _document(record)))
            if background is not None:
                self.connection.execute("INSERT INTO case_background VALUES (?, ?, ?, 0, ?)",
                                        (target, case_id, revision, _document(background)))
        return revision

    def background(self, target: str, case_id: str, revision: int) -> tuple[int, dict] | None:
        if not self.has_background:
            return None
        row = self.connection.execute(
            "SELECT version, document FROM case_background WHERE target = ? AND case_id = ? AND revision = ?",
            (target, case_id, revision),
        ).fetchone()
        return (row[0], json.loads(row[1])) if row else None

    def save_background(self, target: str, case_id: str, revision: int, version: int, document: dict) -> None:
        value = _document(document)
        with self.connection:
            self.connection.execute("BEGIN IMMEDIATE")
            self._require_revision(target, case_id, revision)
            result = self.connection.execute(
                "UPDATE case_background SET version = version + 1, document = ? "
                "WHERE target = ? AND case_id = ? AND revision = ? AND version = ?",
                (value, target, case_id, revision, version),
            )
            if result.rowcount != 1:
                raise RevisionConflict("背景調查已有更新，請讀取最新狀態後重試")

    def start_budget(self, scope: tuple[str, str, str], revision: int | None, now: float,
                     seconds: float, query_limit: int) -> float:
        with self.connection:
            self.connection.execute("BEGIN IMMEDIATE")
            self._require_revision(*scope[1:], revision)
            self.connection.execute(
                "INSERT INTO case_budgets VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (tenant, target, case_id) DO UPDATE "
                "SET deadline = MIN(deadline, started + ?), query_limit = MIN(query_limit, excluded.query_limit)",
                (*scope, now, now + seconds, query_limit, seconds),
            )
            deadline, = self.connection.execute(
                "SELECT deadline FROM case_budgets WHERE tenant = ? AND target = ? AND case_id = ?", scope,
            ).fetchone()
        return deadline

    def reserve_followup(self, scope: tuple[str, str, str], revision: int | None, query_id: str,
                         operation: str, now: float, query_seconds: float) -> tuple[str, float | dict | None]:
        with self.connection:
            self.connection.execute("BEGIN IMMEDIATE")
            self._require_revision(*scope[1:], revision)
            prior = self.connection.execute(
                "SELECT operation, reserved_until, result FROM case_followups "
                "WHERE tenant = ? AND target = ? AND case_id = ? AND query_id = ?", (*scope, query_id),
            ).fetchone()
            if prior is not None:
                owner, reserved_until, result = prior
                if result is not None:
                    return ("executed" if owner == operation else "duplicate"), json.loads(result)
                return ("in_progress" if now < reserved_until else "interrupted"), None
            deadline, limit = self.connection.execute(
                "SELECT deadline, query_limit FROM case_budgets WHERE tenant = ? AND target = ? AND case_id = ?", scope,
            ).fetchone()
            remaining = deadline - now
            if remaining <= 0:
                return "deadline", None
            used, = self.connection.execute(
                "SELECT COUNT(*) FROM case_followups WHERE tenant = ? AND target = ? AND case_id = ?", scope,
            ).fetchone()
            if used >= limit:
                return "limit", None
            timeout = min(remaining, query_seconds)
            self.connection.execute(
                "INSERT INTO case_followups VALUES (?, ?, ?, ?, ?, ?, NULL)",
                (*scope, query_id, operation, now + timeout),
            )
            return "reserved", timeout

    def finish_followup(self, scope: tuple[str, str, str], query_id: str, operation: str, result: dict) -> None:
        with self.connection:
            self.connection.execute(
                "UPDATE case_followups SET result = ? WHERE tenant = ? AND target = ? AND case_id = ? "
                "AND query_id = ? AND operation = ? AND result IS NULL",
                (_document(result), *scope, query_id, operation),
            )

    def publish_result(self, ref: str, answer: dict) -> None:
        document = _document(answer)
        with self.connection:
            self.connection.execute("INSERT OR IGNORE INTO background_results VALUES (?, ?)", (ref, document))
            existing, = self.connection.execute(
                "SELECT document FROM background_results WHERE result_ref = ?", (ref,),
            ).fetchone()
            if existing != document:
                raise ValueError("result reference is already bound to another answer")

    def result(self, ref: str) -> dict | None:
        row = self.connection.execute(
            "SELECT document FROM background_results WHERE result_ref = ?", (ref,),
        ).fetchone()
        return json.loads(row[0]) if row else None
