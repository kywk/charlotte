from __future__ import annotations

import json
import os
import sqlite3
import stat
from pathlib import Path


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
                self.connection.execute("""
                    CREATE TABLE IF NOT EXISTS case_revisions (
                        target TEXT NOT NULL, case_id TEXT NOT NULL, revision INTEGER NOT NULL,
                        document TEXT NOT NULL, PRIMARY KEY (target, case_id, revision)
                    )
                """)
            except sqlite3.Error:
                self.connection.close()
                raise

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

    def append(self, record: dict, *, previous: int | None) -> int:
        target, case_id = record["scope"]["target"], record["intake"]["case_id"]
        document = json.dumps(record, ensure_ascii=False, sort_keys=True, allow_nan=False)
        with self.connection:
            self.connection.execute("BEGIN IMMEDIATE")
            current, = self.connection.execute(
                "SELECT MAX(revision) FROM case_revisions WHERE target = ? AND case_id = ?", (target, case_id),
            ).fetchone()
            if current != previous:
                raise RevisionConflict("案件已有新修訂，請讀取最新修訂後重試")
            revision = (current or 0) + 1
            self.connection.execute("INSERT INTO case_revisions VALUES (?, ?, ?, ?)", (target, case_id, revision, document))
        return revision
