"""C41–43. Exercise the public CLI against disposable source trees and Raggle."""
import hashlib
import json
import os
import pwd
import shutil
import subprocess
import sys
from http.server import ThreadingHTTPServer
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Thread

from .seed import sandbox
from .versions import DATA

RAGGLE = Path(os.environ["RAGGLE_CHECKOUT"])
SERVICES = ("web", "alpha", "beta", "gamma")
START = "2026-01-01T00:00:00Z"


def checkout(base, service, run):
    web = service == "web"
    root = base / (service + run)
    shutil.copytree(RAGGLE / "fixtures" / ("nuxt" if web else "spring"), root)
    config = root / "config.json"
    settings = json.loads(config.read_bytes())
    repo = "https://example.invalid/" + service
    if web:
        settings.update(service=service, repo=repo)
        settings["api_prefixes"][1].update(service="alpha", target_prefix="/demo/widgets")
        page = root / "app/pages/claims/index.vue"
        page.write_text(page.read_text().replace("policyholder", "staff"))
    else:
        controller = root / "src/main/java/demo/spring/WidgetController.java"
        controller.write_text(controller.read_text().replace('return Map.of("items"',
            'if (limit < 0) throw new IllegalStateException("E-17");\n        return Map.of("items"'))
    config.write_text(json.dumps(settings))
    (root / "build-id").write_text(service + run)
    # Deterministic fixture history, confined to the disposable directory.
    def git(*args):
        return subprocess.check_output(["git", "-C", root, *args], text=True, env={
            **os.environ, "GIT_AUTHOR_DATE": START, "GIT_COMMITTER_DATE": START}).strip()
    git("init", "-q")
    git("add", ".")
    git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
        "commit", "-qm", "test: synthetic " + service + run)
    return dict(tenant="demo", service=service, repo=repo, commit=git("rev-parse", "HEAD"),
                run=run, root=str(root), profile="frontend" if web else "backend",
                configDigest="sha256:" + hashlib.sha256(config.read_bytes()).hexdigest(),
                audiences=["policyholder", "staff", "sales_agent"], storage=str(base / "store"))


def replay(base, writers, deployers, reader, url):
    versions = {}
    for service in SERVICES:
        web = service == "web"
        policy = checkout(base, service, "one")
        versions[service] = policy["commit"]
        policy.update(environment="test", consumer="charlotte-replay", project="demo", workspace="desk",
                      embedding=dict(model="demo", dimensions=4, base_url=url))
        target = "web:feature/claims%2Findex" if web else service + ":POST /demo/widgets/search"
        event = dict(at=START, operation=target)
        deployment = dict(start=START, artifact="asset-one", instance="slot1")

        def job(action, expected=0, **data):
            role = {"check": "READER", "record": "CD", "end": "CD"}.get(action, "CI")
            env = {**os.environ, "CHARLOTTE_" + role + "_DSN": {"READER": reader, "CI": writers[service], "CD": deployers[service]}[role]}
            path = base / "policy.json"
            path.write_text(json.dumps(policy))
            p = subprocess.run([sys.executable, "-I", "deploy/evidence.py", action, path],
                               input=json.dumps(data), capture_output=True, text=True, env=env)
            assert p.returncode == expected and len(p.stdout.splitlines()) == 1, (service, action, p.stdout, p.stderr)
            return json.loads(p.stdout)

        result = job("build")
        assert result["manifestDigest"] == job("verify")["manifestDigest"]
        folder = Path(policy["storage"]) / "demo" / service / policy["commit"]
        bundle = folder / "one"
        if web:
            assert job("build") == result
            for name in ("manifest.json", "codegraph.db", "evidence.json", "snapshot.json"):
                path = bundle / name
                saved = path.read_bytes()
                path.unlink()
                job("verify", 2)
                path.write_bytes(saved + b" ")
                job("verify", 2)
                path.write_bytes(saved)
            job("release", 2)
            original = policy["configDigest"]
            policy["configDigest"] = "sha256:" + "0" * 64
            job("build", 2)
            policy["configDigest"] = original
        first = job("record", **deployment)
        assert first == job("record", **deployment)
        job("preview")
        assert job("check", **event)["resolution"] == "snapshot_not_ready"
        policy["approvedManifest"] = result["manifestDigest"]
        job("release")
        if web:
            (folder / "published.json").unlink()
            assert job("check", **event)["gaps"]
            job("release")
            policy["embedding"]["base_url"] = url + "/bad"
            assert job("embed", 1)["retryable"]
            policy["embedding"]["base_url"] = url
        checked = job("check", **event)
        assert checked["exact"] and checked["commit"] == policy["commit"], checked
        if not web:
            found = job("check", **event, code="E-17")
            assert any("raises" in r["basis"] for r in found["references"]), found
        assert job("embed")["coverage"] > 0
        if web:
            old = policy.copy()
            policy.update(checkout(base, service, "two"))
            policy["approvedManifest"] = job("build")["manifestDigest"]
            job("release")
            next_start = "2026-01-01T01:00:00Z"
            end = "2026-01-01T02:00:00Z"
            second = dict(start=next_start, artifact="asset-two", instance="slot2")
            job("record", **second)
            assert job("check", at=next_start, operation=target)["resolution"] == "ambiguous_version"
            assert job("check", at=next_start, operation=target, artifact="asset-one")["commit"] == old["commit"]
            job("end", **second, end=end)
            new = policy.copy()
            policy = old
            job("end", **deployment, end=next_start.replace("01:00:", "01:30:"))
            assert job("check", at="2026-01-01T01:30:00Z", operation=target)["commit"] == new["commit"]
            job("record", **(deployment | {"start": end}))
            assert job("check", at=end, operation=target)["commit"] == old["commit"]
        print(service, "passed", flush=True)
    if len(sys.argv) > 1:
        binding = dict(tenant="TestFaultReleaseC60", team="desk", system="portal", environment="test",
                       services=list(SERVICES), consumer="charlotte-replay", project="demo", workspace="desk",
                       dsn=reader, bundleRoot=str(base / "store/demo"))
        config = base / "binding.json"
        config.write_text(json.dumps([binding]))
        subprocess.run(sys.argv[1:], check=True, env={**os.environ,
                       "CHARLOTTE_KNOWLEDGE_CONFIG": str(config),
                       "CHARLOTTE_KNOWLEDGE_ADAPTER": str(Path("adapters/knowledge.py").resolve()),
                       "CHARLOTTE_TEST_COMMITS": json.dumps(versions)})


def main():
    assert Path(pwd.getpwuid(os.getuid()).pw_dir) / "workspace" in Path.cwd().parents
    sys.path.insert(0, str(Path(os.environ["BLOODHOUND_CHECKOUT"]) / "tests"))
    from ci_postgres import Gateway
    data = DATA | {"services": dict.fromkeys(SERVICES, "incident-demo")}
    Path(".local").mkdir(exist_ok=True)
    deployers = {}
    with sandbox(os.environ.pop("RAGGLE_TEST_DSN"), RAGGLE / "db/migrations", data, deployers=deployers) as (writers, readers, _), \
            TemporaryDirectory(dir=".local") as tmp, ThreadingHTTPServer(("127.0.0.1", 0), Gateway) as server:
        Thread(target=server.serve_forever, daemon=True).start()
        try:
            replay(Path(tmp).resolve(), writers, deployers, readers["reader"], f"http://127.0.0.1:{server.server_port}/v1")
        finally:
            server.shutdown()


if __name__ == "__main__":
    main()
