"""Controlled service evidence jobs. Policy comes from the runner, never the event."""
from datetime import datetime, UTC
import fcntl
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import sys
from tempfile import TemporaryDirectory

import jsonschema
import psycopg
import raggle
from raggle.deployment import record_deployment, end_deployment
from raggle.embeddings import OpenAIProvider, embed_snapshot
from raggle.snapshot import validate_snapshot

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "adapters"))
import knowledge
import ci_bundle

PINS = dict(python="3.13.15", node="v22.24.0", codegraph="1.6.7",
            raggle="cb15913b4b908b560635eeee0db3b3228f723c3c",
            bloodhound="81598e5428bb6d75716ee4a62855c8ebfc2c0734")


def require(ok):
    if not ok:
        raise ValueError("rejected")


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def absolute(value):
    path = Path(value)
    require(path.is_absolute() and path.resolve() == path)
    return path


def utc(value):
    t = datetime.fromisoformat(value)
    require(t.utcoffset() is not None)
    return t.astimezone(UTC)


def deploy(action, p, data, out):
    require(data.keys() <= {"start", "artifact", "instance", "release", "end"})
    require(("end" in data) == (action == "end"))
    start = utc(data["start"])
    for key in ("artifact", "instance"):
        require(isinstance(data[key], str) and data[key].strip())
    with psycopg.connect(os.environ["CHARLOTTE_CD_DSN"]) as db:
        args = dict(environment=p["environment"], service=p["service"], artifact=data["artifact"],
                    instance=data["instance"], commit=p["commit"], started_at=start, release=data.get("release"))
        if action == "record":
            out["deploymentId"] = record_deployment(db, **args)
        else:
            end = utc(data["end"])
            require(end > start)
            # Do not create an interval when a retirement arrives before the start.
            row = db.execute("""SELECT id FROM deployment WHERE service_id=%s AND environment=%s
                AND instance=%s AND artifact=%s AND started_at=%s AND commit_sha=%s
                AND release_label IS NOT DISTINCT FROM %s""",
                (p["service"], p["environment"], data["instance"], data["artifact"], start,
                 p["commit"], data.get("release"))).fetchone()
            require(row and end_deployment(db, row[0], end))
            out["deploymentId"] = row[0]


def check(p, data, storage, out):
    require(data.keys() <= {"at", "operation", "artifact", "instance", "code", "symbol"})
    target = data["operation"]
    require(target.startswith(p["service"] + ":") and not set("?#\r\n").intersection(target))
    event = dict(data, at=utc(data["at"]).isoformat(), id="check", service=p["service"],
                 environment=p["environment"])
    reader = knowledge.ReaderIdentity(p["consumer"], "incident-analysis", "release-check",
                                      p["project"], p["workspace"], task_id="release-check")
    out.update(commit=None, run=None, exact=False)
    with psycopg.connect(os.environ["CHARLOTTE_READER_DSN"], autocommit=True) as db:
        resolution = knowledge.deployment(db, reader, event)
        rows, gaps = knowledge.lookup(db, reader, dict(bundleRoot=str(storage)), event)
        out.update(resolution=resolution.status, references=rows, gaps=gaps)
        if resolution.status != "complete":
            return
        ref = resolution.candidates[0].snapshot
        out.update(commit=ref.commit)
        try:
            bundle = ci_bundle.load(storage, ref)
        except (ValueError, OSError):
            out.update(retryable=True, status="reconcile")
            return
        kind = "feature" if p["profile"] == "frontend" else "operation"
        selected = knowledge.get(db, reader, service=ref.service, commit=ref.commit, kind=kind, entity_id=target)
        require(knowledge.deployment(db, reader, event) == resolution)
        out.update(run=bundle.run, snapshotRef=f"dogstack:{ref.service}:{ref.commit}",
                   manifestDigest=digest(storage / ref.service / ref.commit / bundle.run / "manifest.json"))
        if selected.snapshot == ref:
            for entity in selected.entities:
                if knowledge.visible(entity, set()):
                    for proof in entity["evidence"]:
                        rows.append(dict(basis=kind, evidenceId=proof["id"], file=proof.get("file"),
                                         line=proof.get("line"), commit=ref.commit))
                        out["exact"] = True
        if not out["exact"]:
            gaps.append("no_exact_evidence")


def tools(env):
    def output(*args):
        return subprocess.check_output(args, env=env, text=True, stderr=subprocess.DEVNULL).strip()

    bh = absolute(os.environ["BLOODHOUND_CHECKOUT"])
    for name, root in (("bloodhound", bh), ("raggle", Path(raggle.__file__).resolve().parents[1])):
        require(output("git", "-C", root, "rev-parse", "HEAD") == PINS[name])
        require(not output("git", "-C", root, "status", "--porcelain", "--untracked-files=no"))
    require(platform.python_version() == PINS["python"] and output("node", "--version") == PINS["node"])
    return bh / "docs/examples/ci"


def index(action, p, storage, out):
    env = {k: os.environ[k] for k in ("HOME", "PATH", "TMPDIR", "LANG", "JAVA_HOME") if k in os.environ}
    env.update(PYTHONDONTWRITEBYTECODE="1")
    entry = tools(env) / (p["profile"] + ".sh")
    version = absolute(storage / p["service"] / p["commit"])
    bundle = absolute(version / p["run"])
    version.mkdir(parents=True, exist_ok=True)

    def invoke(job, path, *args):
        job_env = env.copy()
        if job in ("release", "preview"):
            job_env["RAGGLE_DSN"] = os.environ["CHARLOTTE_CI_DSN"]
        proc = subprocess.run(["sh", entry, job, "--service", p["service"], "--repo", p["repo"],
                               "--commit", p["commit"], "--bundle", path, *args],
                              env=job_env, cwd=entry.parent, capture_output=True, timeout=1200)
        if proc.returncode:
            if job == "verify":
                raise ValueError("bundle")
            raise RuntimeError(job)

    def verify(path):
        names = {"manifest.json", "snapshot.json", "evidence.json", "codegraph.db"}
        require({f.name for f in path.iterdir()} == names)
        for name in names:
            f = absolute(path / name)
            require(f.is_file() and f.stat().st_nlink == 1)
        manifest = json.loads((path / "manifest.json").read_bytes())
        snapshot = json.loads((path / "snapshot.json").read_bytes())
        evidence = json.loads((path / "evidence.json").read_bytes())
        require(not evidence["sources"] and isinstance(evidence["incident"], list))
        require(manifest["codegraph"]["version"] == PINS["codegraph"])
        require(manifest["approvedConfig"] == p["configDigest"] and manifest["tools"] == PINS)
        require(all(set(e.get("audiences", [])) <= set(p["audiences"]) for e in snapshot["entities"]))
        validate_snapshot(snapshot)
        invoke("verify", path)
        return digest(path / "manifest.json")

    with absolute(version / ".lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if action == "build" and not bundle.exists():
            root = absolute(p["root"])
            raw = subprocess.check_output(["git", "-C", root, "show", p["commit"] + ":config.json"],
                                          env=env, stderr=subprocess.DEVNULL)
            require("sha256:" + hashlib.sha256(raw).hexdigest() == p["configDigest"])
            with TemporaryDirectory(dir=version) as tmp:
                stage = Path(tmp) / p["run"]
                invoke("build", stage, "--root", root, "--config", "config.json", "--incidents")
                path = stage / "manifest.json"
                manifest = json.loads(path.read_bytes())
                manifest.update(approvedConfig=p["configDigest"], tools=PINS)
                path.write_text(json.dumps(manifest, sort_keys=True))
                sha = verify(stage)
                stage.rename(bundle)
                save(version / (p["run"] + ".sha256"), sha)
        else:
            sha = verify(bundle)
        require(absolute(version / (p["run"] + ".sha256")).read_text() == sha)
        out.update(manifestDigest=sha, snapshotRef=f'dogstack:{p["service"]}:{p["commit"]}')
        if action in ("verify", "build"):
            return
        if action == "preview":
            invoke(action, bundle)
            return
        pointer = absolute(version / "published.json")
        expected = dict(run=p["run"], manifest_sha256=sha)
        require(p["approvedManifest"] == sha)
        selection = absolute(version / ".release")
        if selection.exists():
            require(json.loads(selection.read_bytes()) == expected)
        if pointer.exists():
            require(json.loads(pointer.read_bytes()) == expected)
        queue = absolute(version / ".embedding")
        if action == "release":
            save(selection, json.dumps(expected))
            out.update(status="reconcile", retryable=True)
            invoke(action, bundle, "--select", "--skip-embed")
            require(json.loads(pointer.read_bytes()) == expected)
            if not queue.exists():
                save(queue, json.dumps(dict(status="pending", **expected)))
            out.update(status="complete", retryable=False, embedding=json.loads(queue.read_bytes())["status"])
        else:
            require(pointer.exists() and selection.exists() and queue.exists())
            provider = OpenAIProvider(**p["embedding"])
            with psycopg.connect(os.environ["CHARLOTTE_CI_DSN"]) as db:
                try:
                    stats = embed_snapshot(db, p["service"], p["commit"], provider)
                except ValueError as error:
                    raise RuntimeError("embedding") from error
            require(stats["status"] == "complete")
            stats.update(dimensions=provider.dimensions, coverage=stats["computed"] + stats["reused"])
            save(queue, json.dumps(stats | expected))
            out.update(stats)


def save(path, value):
    with TemporaryDirectory(dir=path.parent) as tmp:
        source = Path(tmp) / "value"
        source.write_text(value)
        source.replace(path)


def main():
    os.umask(0o077)
    out = dict(schemaVersion=1, action=None, service=None, commit=None, run=None, status="complete",
               snapshotRef=None, manifestDigest=None, gaps=[], retryable=False)
    rc = 0
    try:
        _, action, policy = sys.argv
        require(action in ("build", "verify", "preview", "release", "embed", "record", "end", "check"))
        p = json.loads(absolute(policy).read_bytes())
        jsonschema.validate(p, json.loads(Path(__file__).with_suffix(".schema.json").read_bytes()))
        data = json.load(sys.stdin)
        require(isinstance(data, dict))
        for key in ("tenant", "service", "run"):
            require(re.fullmatch("[A-Za-z0-9_-]+", p[key]))
        require(re.fullmatch("[0-9a-f]{40}", p["commit"]) and p["profile"] in ("frontend", "backend"))
        out.update(action=action, service=p["service"], commit=p["commit"], run=p["run"])
        storage = absolute(absolute(p["storage"]) / p["tenant"])
        if action in ("record", "end"):
            deploy(action, p, data, out)
        elif action == "check":
            check(p, data, storage, out)
        else:
            require(not data)
            index(action, p, storage, out)
    except (jsonschema.ValidationError, ValueError, KeyError, TypeError, AttributeError, FileNotFoundError, psycopg.IntegrityError):
        out.update(status="rejected", gaps=["input_or_policy"], retryable=False)
        rc = 2
    except Exception:
        if out["status"] != "reconcile":
            out["status"] = "failed"
        out.update(gaps=["execution"], retryable=True)
        rc = 1
    print(json.dumps(out, ensure_ascii=False))
    return rc


if __name__ == "__main__":
    sys.exit(main())
