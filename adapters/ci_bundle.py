"""Read a published Bloodhound incident index for an authorized Dogstack snapshot."""

from __future__ import annotations

from contextlib import closing, contextmanager
from dataclasses import dataclass, field
import hashlib
import json
from pathlib import Path
import re
import sqlite3
from dogstack.snapshot import validate_snapshot
from dogstack.store import SnapshotRef


def _require(ok):
    if not ok:
        raise ValueError("invalid published CI bundle")


def _relative(name):
    return (isinstance(name, str) and bool(name) and "\\" not in name
            and ":" not in name and "\x00" not in name
            and all(part not in ("", ".", "..") for part in name.split("/")))


def _file(path):
    _require(path.resolve(strict=True) == path and path.is_file())
    return path


def _unique(pairs):
    obj = dict(pairs)
    _require(len(obj) == len(pairs))
    return obj


def _read(path, expected):
    data = _file(path).read_bytes()
    _require(hashlib.sha256(data).hexdigest() == expected)
    return json.loads(data.decode("utf-8"), object_pairs_hook=_unique)


def _identity(path):
    stat = _file(path).stat()
    return stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns


@contextmanager
def _graph(path, identity):
    try:
        _require(_identity(path) == identity)
        with closing(sqlite3.connect(path.as_uri() + "?mode=ro&immutable=1", uri=True)) as db:
            db.execute("PRAGMA trusted_schema=OFF")
            db.execute("PRAGMA query_only=ON")
            db.execute("PRAGMA temp_store=MEMORY")
            yield db
            _require(_identity(path) == identity)
    except (OSError, RuntimeError, sqlite3.Error) as error:
        raise ValueError("invalid CodeGraph database") from error


def _location(file, line):
    return _relative(file) and type(line) is int and 0 < line < 2**63


@dataclass(frozen=True)
class Bundle:
    run: str
    records: list[dict]
    _database: Path = field(repr=False)
    _identity: tuple = field(repr=False)

    def contains(self, file: str, line: int, symbol: str) -> bool:
        if not _location(file, line) or not isinstance(symbol, str):
            return False
        name = symbol.rsplit("#", 1)[-1]
        if not name:
            return False
        with _graph(self._database, self._identity) as db:
            return db.execute("""
                SELECT 1 FROM nodes
                WHERE file_path = ? AND ? BETWEEN start_line AND end_line
                  AND lower(kind) IN ('method', 'function') AND name = ?
                LIMIT 1
            """, (file, line, name)).fetchone() is not None

    def calls(self, source_file: str, source_line: int, target_file: str, target_line: int) -> bool:
        if not (_location(source_file, source_line) and _location(target_file, target_line)):
            return False
        with _graph(self._database, self._identity) as db:
            return db.execute("""
                SELECT 1 FROM edges e
                JOIN nodes s ON s.id = e.source
                JOIN nodes t ON t.id = e.target
                WHERE e.kind = 'calls'
                  AND s.file_path = ? AND ? BETWEEN s.start_line AND s.end_line
                  AND t.file_path = ? AND ? BETWEEN t.start_line AND t.end_line
                  AND lower(s.kind) IN ('method', 'function')
                  AND lower(t.kind) IN ('method', 'function')
                LIMIT 1
            """, (source_file, source_line, target_file, target_line)).fetchone() is not None


def _records(directory, snapshot, evidence):
    proofs = snapshot["evidence"]
    ids = {proof["id"] for proof in proofs}
    for item in proofs + snapshot["entities"]:
        if "file" in item:
            _require(_relative(item["file"]))

    # Only check metadata and path components. Never open a source file.
    for name, digest in evidence["sources"].items():
        _require(_relative(name) and re.fullmatch("[0-9a-f]{64}", digest))
        _file(directory / "source" / name)

    records = evidence["incident"]
    _require(isinstance(records, list))
    fields = {"kind", "basis", "evidence_id", "source", "target", "code", "exception",
              "message_sha256", "field", "source_field", "part", "length", "channel"}
    for record in records:
        _require(isinstance(record, dict) and record.keys() <= fields
                 and record["evidence_id"] in ids
                 and all(isinstance(record[k], str) and record[k] for k in ("kind", "basis"))
                 and all(type(v) is int if k == "length" else isinstance(v, str)
                         for k, v in record.items()))
    return records


def load(root: Path, ref: SnapshotRef) -> Bundle:
    """Bind all three artifacts to the release pointer and the caller's authorized ref."""
    try:
        _require(re.fullmatch(r"[A-Za-z0-9_-][A-Za-z0-9_.-]*", ref.service))
        _require(re.fullmatch(r"[0-9a-f]{40}(?:[0-9a-f]{24})?", ref.commit))
        version = root.absolute() / ref.service / ref.commit
        pointer = _file(version / "published.json")
        selected = json.loads(pointer.read_text(encoding="utf-8"), object_pairs_hook=_unique)
        run = selected["run"]
        _require(re.fullmatch(r"[A-Za-z0-9_-]+", run))
        directory = version / run
        manifest = _read(directory / "manifest.json", selected["manifest_sha256"])
        hashes = manifest["sha256"]
        _require(manifest["run"] == run and manifest["schema_version"] == 3
                 and manifest["dogstack"]["state"] == "complete"
                 and manifest["codegraph"]["index"]["state"] == "complete"
                 and set(hashes) == {"snapshot.json", "codegraph.db", "evidence.json"})

        snapshot = _read(directory / "snapshot.json", hashes["snapshot.json"])
        evidence = _read(directory / "evidence.json", hashes["evidence.json"])
        for item in (manifest, snapshot, evidence):
            _require(item["service"] == ref.service and item["commit"] == ref.commit)
        _require(all(snapshot[k] == manifest[k] for k in ("schema_version", "repo", "extractor")))
        _require(evidence["snapshot_sha256"] == hashes["snapshot.json"])
        canonical = json.dumps(snapshot, ensure_ascii=False, sort_keys=True,
                               separators=(",", ":"), allow_nan=False).encode("utf-8")
        digest = "sha256:" + hashlib.sha256(canonical).hexdigest()
        _require(digest == ref.content_digest == manifest["content_digest"])
        validate_snapshot(snapshot)
        records = _records(directory, snapshot, evidence)

        database = directory / "codegraph.db"
        identity = _identity(database)
        with database.open("rb") as stream:
            _require(hashlib.file_digest(stream, "sha256").hexdigest() == hashes["codegraph.db"])
        with _graph(database, identity) as db:
            _require(db.execute("PRAGMA quick_check").fetchall() == [("ok",)])
            db.execute("SELECT id, kind, file_path, name, start_line, end_line FROM nodes LIMIT 0")
            db.execute("SELECT source, target, kind FROM edges LIMIT 0")
        return Bundle(run, records, database, identity)
    except (AttributeError, KeyError, TypeError, OSError, RuntimeError, ValueError, OverflowError) as error:
        raise ValueError("invalid published CI bundle") from error
