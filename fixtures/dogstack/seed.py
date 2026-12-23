"""Run a command against a disposable PostgreSQL database with synthetic fixtures."""

import argparse
import json
import os
import subprocess
import sys
from contextlib import contextmanager
from datetime import datetime
from pathlib import Path
from secrets import token_hex

import psycopg
from psycopg import sql
from psycopg.conninfo import make_conninfo

from dogstack.deployment import record_deployment


FIXTURES = Path(__file__).resolve().parent
DATASET = json.loads((FIXTURES / "dataset.json").read_text(encoding="utf-8"))


def cli(dsn, *args):
    result = subprocess.run(
        [sys.executable, "-B", "-m", "dogstack", *args],
        env={**os.environ, "DOGSTACK_DSN": dsn}, capture_output=True, text=True,
    )
    if result.returncode != 0:
        raise RuntimeError(f"Dogstack CLI {args[0]}: {result.stderr.strip()}")
    return json.loads(result.stdout)


@contextmanager
def sandbox(admin_dsn, migrations, data):
    prefix = f"charlotte_p3_{token_hex(5)}"
    database = sql.Identifier(prefix)
    admin_test_dsn = make_conninfo(admin_dsn, dbname=prefix)
    roles = []

    with psycopg.connect(admin_dsn, autocommit=True) as admin:
        admin.execute(sql.SQL("CREATE DATABASE {}").format(database))
        try:
            def role(kind, group):
                name = f"{prefix}_{kind}"
                identifier = sql.Identifier(name)
                password = token_hex(24)
                admin.execute(sql.SQL("CREATE ROLE {} LOGIN NOBYPASSRLS PASSWORD {}").format(
                    identifier, sql.Literal(password),
                ))
                roles.append(identifier)
                admin.execute(sql.SQL("GRANT {} TO {}").format(sql.Identifier(group), identifier))
                return name, make_conninfo(admin_test_dsn, user=name, password=password)

            with psycopg.connect(admin_test_dsn, autocommit=True) as db:
                files = sorted(migrations.glob("V*__*.sql"), key=lambda p:
                               tuple(map(int, p.name.split("__")[0][1:].split("_"))))
                if not files:
                    raise ValueError("找不到 Dogstack 的 Flyway migration")
                for path in files:
                    db.execute(path.read_text(encoding="utf-8"))

                for dataset, owner in data["datasets"].items():
                    db.execute("INSERT INTO dataset (id, owner_id) VALUES (%s, %s)", (dataset, owner))
                writers = {}
                for number, (service, dataset) in enumerate(data["services"].items()):
                    name, writers[service] = role(f"ci_{number}", "dogstack_ci")
                    db.execute("INSERT INTO service (id, dataset_id, ci_role) VALUES (%s, %s, %s)",
                               (service, dataset, name))
                readers = {}
                for number, (consumer, binding) in enumerate(data["consumers"].items()):
                    name, readers[binding["dsn_env"]] = role(f"reader_{number}", "dogstack_app")
                    db.execute(
                        "INSERT INTO consumer (id, project_id, workspace_id, audiences, db_role) "
                        "VALUES (%s, %s, %s, %s, %s)",
                        (consumer, binding["project"], binding["workspace"], binding["audiences"], name),
                    )
                    for dataset in binding["datasets"]:
                        db.execute("INSERT INTO dataset_reader (dataset_id, consumer_id, purpose) "
                                   "VALUES (%s, %s, %s)", (dataset, consumer, data["purpose"]))

            yield writers, readers, admin_test_dsn
        finally:
            admin.execute(sql.SQL("DROP DATABASE {} WITH (FORCE)").format(database))
            for identifier in roles:
                admin.execute(sql.SQL("DROP ROLE {}").format(identifier))


@contextmanager
def provision(admin_dsn, migrations):
    with sandbox(admin_dsn, migrations, DATASET) as (writers, readers, admin_test_dsn):
        for snapshot in DATASET["snapshots"]:
            writer = writers[snapshot["service"]]
            cli(writer, "import", str(FIXTURES / snapshot["file"]))
            cli(writer, "promote", "--service", snapshot["service"], "--commit", snapshot["commit"])
        for row in DATASET["deployments"]:
            deployment = {key: datetime.fromisoformat(value) if key in {"started_at", "ended_at"}
                          else value for key, value in row.items()}
            with psycopg.connect(writers[row["service"]], autocommit=True) as db:
                record_deployment(db, **deployment)
        yield readers | {"CHARLOTTE_TEST_DB_ADMIN_DSN": admin_test_dsn}


def verify_cli(readers):
    dsn = readers["CHARLOTTE_BLUE_DOGSTACK_DSN"]
    identity = ("--consumer", "charlotte-blue", "--project", "charlotte-blue", "--workspace", "blue-sandbox",
                "--user-id", "synthetic-blue-owner", "--purpose", DATASET["purpose"])
    deployments = ("resolve-deployment", "--service", "counter",
                   "--environment", "replay-demo-blue-sandbox", *identity)
    for time, expected, commits in (
        ("06:30", "complete", ["2" * 40]),
        ("06:38", "complete", ["1" * 40]),
        ("06:40", "ambiguous_version", ["1" * 40, "3" * 40]),
    ):
        result = cli(dsn, *deployments, "--at", f"2026-01-15T{time}:00Z")
        assert result["status"] == expected, result
        assert [candidate["commit"] for candidate in result["candidates"]] == commits, result

    found = cli(dsn, "graph", "--service", "counter", "--commit", "2" * 40, "--kind", "error_code",
                "--id", "CHECKOUT_FAILED", "--direction", "incoming", "--relation-kind", "raises", *identity)
    path, = found["paths"]
    relation, = path["relations"]
    assert relation["source"]["id"] == "render_panel", relation
    assert [(item["file"], item["line"]) for item in relation["evidence"]] == [("src/panel.py", 28)], relation
    print("Dogstack CLI 通過 C4 三個部署時間點與 C1 錯誤碼證據。", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verify-cli", action="store_true")
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    admin_dsn = os.environ["DOGSTACK_TEST_DSN"]
    migrations = Path(os.environ.get("CHARLOTTE_DOGSTACK_MIGRATIONS",
                                     "~/workspace/dogstack/db/migrations")).expanduser()
    with provision(admin_dsn, migrations) as readers:
        if args.verify_cli:
            verify_cli(readers)
        if args.command:
            return subprocess.run(args.command, env={**os.environ, **readers}).returncode
    return 0


if __name__ == "__main__":
    sys.exit(main())
