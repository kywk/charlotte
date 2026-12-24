"""Run a command with disposable CI releases and a read-only incident binding."""
from datetime import datetime
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
import pwd
import shlex
import subprocess
import sys
from tempfile import TemporaryDirectory
from threading import Thread

import psycopg
from raggle.deployment import record_deployment
from raggle.embeddings import OpenAIProvider, embed_snapshot

from .seed import sandbox

DATA = {
    "purpose": "incident-analysis",
    "datasets": {"incident-demo": "synthetic-owner"},
    "services": {"portal": "incident-demo", "core": "incident-demo"},
    "consumers": {"charlotte-replay": {
        "project": "demo", "workspace": "desk", "audiences": ["staff"],
        "datasets": ["incident-demo"], "dsn_env": "reader",
    }},
}


def publish(storage, writers):
    # Bloodhound still uses the old names of Raggle.
    os.environ["DOGSTACK_CHECKOUT"] = os.environ["RAGGLE_CHECKOUT"]
    sys.path.insert(0, str(Path(os.environ["BLOODHOUND_CHECKOUT"]) / "tests"))
    from ci_incident import CI, build

    for service, version, run in (("portal", "1", "approved"), ("portal", "1", "preview"),
                                  ("portal", "2", "next"), ("core", "3", "downstream")):
        args, _ = build(storage, service, version * 40, run, offset=4 if version == "2" else 0)
        mode = ["preview"] if run == "preview" else ["release", "--skip-embed"]
        subprocess.run(["sh", CI / "backend.sh", *mode, "--service", service, "--repo", args.repo,
                        "--commit", args.commit, "--bundle", args.bundle, "--select"],
                       env={**os.environ, "RAGGLE_DSN": writers[service], "DOGSTACK_DSN": writers[service]}, check=True)

    def at(hm):
        return datetime.fromisoformat("2026-01-02T" + hm + ":00Z") if hm else None

    for service, version, start, end in (("portal", "2", "05:00", "06:00"), ("portal", "1", "06:00", "06:10"),
                                         ("portal", "2", "06:05", None), ("core", "3", "05:00", None)):
        with psycopg.connect(writers[service]) as db:
            record_deployment(db, environment="test", service=service, instance="pod-" + version,
                              artifact="image-" + version, commit=version * 40, release="demo-" + version,
                              started_at=at(start), ended_at=at(end))


def containerized(storage, image):
    """Look versions up inside the image, restricted like deploy/compose does it."""
    adapter = storage / "adapter.sh"
    command = ["docker", "run", "-i", "--rm", "--network=host", "--read-only", "--cap-drop=ALL",
               f"--user={os.getuid()}:{os.getgid()}", f"--volume={storage}:{storage}:ro",
               "--entrypoint=/opt/charlotte/adapters/knowledge.py", image]
    adapter.write_text(f'#!/bin/sh\nexec {shlex.join(command)} "$@"\n')
    adapter.chmod(0o700)
    return adapter


def verify(binding, admin, writer):
    sys.path.insert(0, str(Path("adapters").resolve()))
    import knowledge

    def query(time, **hints):
        event = dict(id="event", service="portal", environment="test",
                     at="2026-01-02T" + time + ":00Z", **hints)
        case = dict(tenant="TestVersionEvidence", team="desk", system="portal", actor="alice",
                    viewer="dev", runId="run", caseId="case", events=[event])
        result = knowledge.investigate(case, [binding])
        return result["references"], result["gaps"]

    rows, gaps = query("06:06", code="E-17")
    assert {row["deployment"]["commit"] for row in rows} == {"1" * 40, "2" * 40} and gaps, (rows, gaps)
    rows, gaps = query("06:06", code="E-17", instance="pod-2")
    located = [row["location"] for row in rows if row.get("location")]
    assert located and {item["commit"] for item in located} == {"2" * 40}, (rows, gaps)
    # Force a similar vector hit even for an absent code. The static proof must still be missing.
    from ci_postgres import Gateway
    with ThreadingHTTPServer(("127.0.0.1", 0), Gateway) as gateway:
        server = Thread(target=gateway.serve_forever, daemon=True)
        server.start()
        try:
            settings = dict(model="demo", dimensions=4, base_url=f"http://127.0.0.1:{gateway.server_port}/v1")
            with psycopg.connect(writer) as db:
                embed_snapshot(db, "portal", "1" * 40, OpenAIProvider(**settings))
            binding["embedding"] = settings
            rows, gaps = query("06:03", code="E-99")
            assert any("semantic" in row["basis"] for row in rows), (rows, gaps)
            assert any("拋出關聯" in gap for gap in gaps) and not any("raises" in row["basis"] for row in rows)
        finally:
            binding.pop("embedding", None)
            gateway.shutdown()
            server.join()
    manifest = Path(binding["bundleRoot"]) / "portal" / ("1" * 40) / "approved/manifest.json"
    original = manifest.read_bytes()
    try:
        manifest.write_bytes((manifest.parents[2] / ("2" * 40) / "next/manifest.json").read_bytes())
        rows, gaps = query("06:03", code="E-17")
        assert len(rows) == 1 and rows[0]["deployment"]["commit"] == "1" * 40 and gaps
    finally:
        manifest.write_bytes(original)
    with psycopg.connect(admin) as db:
        db.execute("DELETE FROM dataset_reader WHERE consumer_id='charlotte-replay'")
    rows, gaps = query("06:03", code="E-17")
    assert not rows and gaps
    print("C4/C15/C34 deployed versions, missing relation, manifest mismatch and withdrawal passed.")


def main():
    os.umask(0o077)
    workspace = Path(pwd.getpwuid(os.getuid()).pw_dir) / "workspace"
    root = Path.cwd()
    if workspace not in root.parents or not (root / ".git").is_file() or Path(".local").is_symlink():
        raise RuntimeError("run from a disposable worktree under ~/workspace")
    Path(".local").mkdir(exist_ok=True)
    migrations = Path(os.environ["RAGGLE_CHECKOUT"]) / "db/migrations"
    dsn = os.environ.pop("RAGGLE_TEST_DSN")
    with sandbox(dsn, migrations, DATA) as (writers, readers, admin), TemporaryDirectory(dir=".local") as tmp:
        storage = Path(tmp).resolve()
        publish(storage, writers)
        binding = dict(tenant="TestVersionEvidence", team="desk", system="portal", environment="test",
                       services=list(writers), consumer="charlotte-replay", project="demo", workspace="desk",
                       dsn=readers["reader"], bundleRoot=str(storage))
        config = storage / "config.json"
        config.write_text(json.dumps([binding]))
        extra = {"CHARLOTTE_VERSION_REPLAY": "1", "CHARLOTTE_TEST_BINDING": str(config)}
        if image := os.environ.get("CHARLOTTE_TEST_IMAGE"):
            extra["CHARLOTTE_TEST_ADAPTER"] = str(containerized(storage, image))
        if len(sys.argv) > 1:
            subprocess.run(sys.argv[1:], check=True, env={**os.environ, **extra})
        verify(binding, admin, writers["portal"])


if __name__ == "__main__":
    main()
