"""A disposable Raggle database with least-privilege logins."""

from contextlib import contextmanager
from secrets import token_hex

import psycopg
from psycopg import sql
from psycopg.conninfo import make_conninfo


@contextmanager
def sandbox(admin_dsn, migrations, data, *, deployers=None):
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
                    raise ValueError("找不到 Raggle 的 Flyway migration")
                for path in files:
                    db.execute(path.read_text(encoding="utf-8"))

                for dataset, owner in data["datasets"].items():
                    db.execute("INSERT INTO dataset (id, owner_id) VALUES (%s, %s)", (dataset, owner))
                writers = {}
                for number, (service, dataset) in enumerate(data["services"].items()):
                    name, writers[service] = role(f"ci_{number}", "dogstack_ci")
                    db.execute("INSERT INTO service (id, dataset_id, ci_role) VALUES (%s, %s, %s)",
                               (service, dataset, name))
                    if deployers is not None:
                        cd, deployers[service] = role(f"cd_{number}", "dogstack_cd")
                        db.execute("UPDATE service SET cd_role=%s WHERE id=%s", (cd, service))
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
