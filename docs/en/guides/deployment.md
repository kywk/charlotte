English | [繁體中文](../../guides/deployment.md)

# Installation, upgrade and recovery

[Operations guide](operations.md) · [Release decision](../../adr/0011-release-preferences-and-telemetry.md) (Chinese)

This guide installs, upgrades, backs up and restores Charlotte on a Linux host from a release bundle. Choose systemd or Docker Compose first, then a single or split deployment. Bundles support amd64 and arm64. The executable already contains the workbench and time zone data.

| Method | Single | Split |
|---|---|---|
| systemd | `charlotte.service` | `charlotte-api.service` plus several `charlotte-worker@<port>.service` |
| Compose | `COMPOSE_PROFILES=single` | `COMPOSE_PROFILES=split`, with `CHARLOTTE_WORKERS` setting the number of Workers |

## Offline preflight and local CI

Run this at the root of a clean, isolated copy of the release candidate. It needs only Python 3.9 or later and Bash.

```bash
python3 -I -B deploy/preflight.py
```

On success it returns 0 and prints the schema version. On failure, fix the file it names and run it again. The preflight reads the public files of the current copy. It checks Bash syntax, that templates and bundle inputs exist, the three systemd entry points, image digests, the format of the Raggle pin, and that the migration sequence matches the readiness check. It does not load an environment file, write files, use the network or start Docker. If you reformat the readiness SQL, check the patterns in the preflight too.

For local CI, set up caches, the Go version and dependencies in an [isolated environment](verification.md), then run the commands below. The first module download needs the network. The evaluation uses synthetic answers and calls no model.

```bash
python3 -I -B deploy/preflight.py &&
  go test -mod=readonly -count=1 ./internal/sla ./internal/retention ./internal/routing ./tests/evaluation
```

These two steps release nothing. Before building a bundle, still confirm that the candidate commit matches the copy, the tool versions are right and the Raggle objects are readable. The preflight cannot confirm host permissions, real settings, image availability or service connections. Before a production release, also complete the [version lookup test](#run-the-version-lookup-test-before-deploying), the [bundle acceptance](#accept-a-release-bundle) and a private pilot.

## Run the version lookup test before deploying

`TestVersionEvidence` checks real Raggle and Bloodhound indexes. The default integration tests do not run it. Run it before every deployment in an environment that has both, and do not release if it failed or was not run.

It needs the Raggle commit in the [version file](../../../deploy/versions.sh), Bloodhound `81598e5`, a separate PostgreSQL 16 with pgvector and pg_trgm, Python 3.12 or later, CodeGraph and JDK 21. Prepare them as described in the [full replay](verification.md#full-replay-of-batches-17), then run this in an isolated worktree.

```bash
python3 -B -m fixtures.raggle.versions bash deploy/check.sh
```

Running the test directly fails because the synthetic release is missing. That is expected.

## Build and check a release bundle

Run this in a worktree under `~/workspace`, with the Go and Node versions from the [version file](../../../.tool-versions) on PATH. `RAGGLE_CHECKOUT` points to a Git checkout of [Raggle](https://github.com/kywk/raggle). The bundle always contains the commit in [versions.sh](../../../deploy/versions.sh), whatever branch that checkout is on.

```bash
# Set RAGGLE_CHECKOUT to the physical absolute path of Raggle first
export RAGGLE_CHECKOUT
: "${RAGGLE_CHECKOUT:?Set the Raggle directory}"
set -e
source deploy/versions.sh
git -C "$RAGGLE_CHECKOUT" cat-file -e "$RAGGLE_COMMIT:raggle"
bash deploy/release.sh            # uses the current commit, writes to .local/release
(cd .local/release && shasum -a 256 -c SHA256SUMS)
```

Only committed content is packaged. The same commit and toolchain give the same digest. The version comes from the Git tag, or from the first 12 characters of the commit when there is no tag. After installation, check it with `charlotte version` or in the startup log.

## Install with systemd

You need systemd 247 or later and PostgreSQL 16 with pgvector.

1. Create the database and its owner `charlotte`. The migration account must be able to create the pgvector extension.
2. Unpack the bundle and install as root.

   ```bash
   sudo ./systemd/install.sh
   ```

   The program goes to `/opt/charlotte/releases/<version>`, and `/opt/charlotte/current` points to the version in use. The service account is `charlotte` and data is in `/var/lib/charlotte`. The installer refuses to run while a service is still running.
3. Edit `/etc/charlotte/charlotte.env` and fill in the database connection and address. The file belongs to root with mode 0600, and the service account cannot read it. For optional features see the [operations guide](operations.md).
4. Run `migrate` and `validate` with Flyway 13.13.0 on `/opt/charlotte/current/db/migration`.
5. Start one of the two.

   ```bash
   sudo systemctl enable --now charlotte                                          # single
   sudo systemctl enable --now charlotte-api charlotte-worker@8081 charlotte-worker@8082   # split
   ```

A Worker's instance name is the local port of its probes and must be unique. A split deployment across hosts needs an S3-compatible service or a shared directory for attachments.

## Install with Compose

You need Docker Engine 25 and Docker Compose 2.24 or later. The commands below assume the default account 10001 and the default directories.

1. Create the directories. Every container runs as the same non-root account, which must own these directories and files. If a directory is missing, startup stops. It is not created for you.

   ```bash
   sudo install -d -o 10001 -g 10001 -m 0700 /etc/charlotte /srv/charlotte/{postgres,files,clamav}
   sudo install -o 10001 -g 10001 -m 0600 charlotte.env.example /etc/charlotte/charlotte.env
   openssl rand -hex 32 | sudo install -o 10001 -g 10001 -m 0600 /dev/stdin /etc/charlotte/db-password
   cp compose/.env.example compose/.env
   ```

2. Edit `charlotte.env` and `compose/.env`. Compose supplies the database address, listen address and password, so the same settings in the first file have no effect.
3. The account that runs `docker compose` must be able to read `charlotte.env`, so this is normally run as root.

   ```bash
   cd compose && sudo docker compose up -d --build --wait
   ```

Migration starts once PostgreSQL is ready, and the services start once migration and validation succeed. The service image is built locally from the executable in the bundle and has a read-only root. The database is only on the internal network and is not exposed.

**Attachment scanning**: add `clamd` to `COMPOSE_PROFILES` and use `"scanner":{"clamd":"clamd:3310"}` in `CHARLOTTE_ATTACHMENTS`. clamd is only on a network without egress, and another container downloads the signatures. The first download is about 110 MB. Until it finishes, attachments stay in scanning and are then retried automatically.

**Lookup of the version at the time of the incident**: the default image has no Python. For this feature, add [versions.yaml](../../../deploy/compose/versions.yaml), which uses an image with Python 3.13 and the Raggle client (about 143 MB, against about 44 MB by default).

1. Create `knowledge.json` in the `CHARLOTTE_CONFIG` directory, owned by the container account with mode 0600. Fill it in as described in [Enable version lookup](operations.md#enable-version-lookup), with `bundleRoot` always `/var/lib/charlotte/bundles`. `dsn` and `base_url` must be reachable from inside the container, where `127.0.0.1` is the container itself.
2. Set the index directory in `compose/.env` and add the file. The container mounts the index read-only, and the container account must be able to read it.

   ```bash
   COMPOSE_FILE=compose.yaml:versions.yaml
   CHARLOTTE_BUNDLES=/srv/charlotte-bundles
   ```

3. Run `docker compose up -d --build --wait` again. The build downloads dependencies with pinned digests from PyPI and confirms that the adapter loads. The adapter path is already set, so leave it out of `charlotte.env`.

## Expose the service

- By default the service listens only on the local host. Put a reverse proxy with HTTPS in front of it and let the proxy set HSTS. The workbench's static files are already compressed, so the proxy must forward `Accept-Encoding` and need not compress again. API responses are not compressed, by design.
- The session cookie is sent only over HTTPS or on the local host. Sign-in does not work on other HTTP addresses.
- `/livez`, `/readyz` and `/metrics` need no sign-in and share the workbench's port. The proxy must block these three paths from outside, and monitoring must connect to the service directly from the operations network. Never expose Worker ports.
- The service sets security headers and caching. The proxy need not override them.

An nginx example follows. Replace the certificate and name. Apply the same limits with other proxies.

```nginx
server {
    listen 443 ssl;
    server_name charlotte.example.test;
    ssl_certificate     /etc/nginx/tls/charlotte.crt;
    ssl_certificate_key /etc/nginx/tls/charlotte.key;
    add_header Strict-Transport-Security "max-age=31536000" always;
    client_max_body_size 11m;

    # Matches the normalized path, so encoding or repeated slashes cannot bypass it.
    location ~ ^/(livez|readyz|metrics)(/|$) { return 404; }

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }
}
```

## Release checks

Run this on the host with the real listen port. Both must return HTTP 200 and `ok`.

```bash
for probe in livez readyz; do
  curl --noproxy '*' -fsS --max-time 5 -w ' HTTP %{http_code}\n' "http://127.0.0.1:8080/$probe" || exit 1
done
```

`livez` confirms that the process responds. `readyz` also checks the database and its version. In a split deployment, check each systemd Worker port, or use `docker compose ps` to check the number and health of Workers. On a 503, check the database and the Flyway validation first and keep traffic closed. After confirming that probes and metrics cannot be read from outside, use a synthetic case in an isolated tenant to check intake, completion by a Worker and that the original case is readable. Turn off outbound delivery and paid providers. Alerts must be confirmed by a person. On failure, keep a de-identified record and follow [Rollback](#rollback).

## Stop the service

On stop, requests in progress finish first (up to 10 seconds), then running jobs get one more lease (30 seconds). systemd and Compose both wait 60 seconds before killing the process. Do not lower this.

## Backup

`recovery/` in the bundle has the backup and restore scripts. The host needs Bash. Database tools must be the server's version or newer.

| Variable | Content |
|---|---|
| `CHARLOTTE_PG_EXEC` | Prefix that runs the database tools, for example `docker compose exec -T postgres`. When empty, the host's tools and the standard `PGHOST`, `PGPASSFILE` and similar variables are used. |
| `PGUSER`, `PGDATABASE` | Both default to `charlotte` |
| `CHARLOTTE_FILES` | The attachment directory. With S3, use `external` and keep the bucket version from the same moment yourself. |

This example uses a split Compose deployment and runs as root in `compose/`. In a single deployment the service is called `charlotte`. With systemd, use `systemctl stop`.

```bash
export CHARLOTTE_PG_EXEC="docker compose exec -T postgres" CHARLOTTE_FILES=/srv/charlotte/files
docker compose stop api worker
../recovery/backup.sh /srv/backup
docker compose up -d --wait
```

- Stop the API and all Workers during a backup, so that the database and attachments belong to the same moment. The script refuses to run while the database has other connections.
- Each backup creates one directory with the database, attachments, version information and a SHA-256 list. It fails if an attachment is missing or changed, and leaves no incomplete backup.
- A backup contains personal data and case text. Encrypt it, restrict access, and keep it no longer than the approved retention days of each data type. `charlotte.env` and the database password are not in the backup. Keep them separately.

**List of current rights**: only this list knows which articles and rights were withdrawn after a backup. Create it regularly and store it on another host. The service can keep running. The list has only identifiers and digests, no passwords or tokens.

```bash
../recovery/backup.sh --grants /srv/backup/grants.tsv
```

## Restore

A restore accepts only an empty database and an empty attachment directory. Do it in an isolated environment first, and switch after checking.

1. Work in the bundle's `compose/` directory on an isolated host. Prepare the settings and new empty directories as in the installation steps. Export the new data root as `CHARLOTTE_DATA` and the verified backup directory as `BACKUP_DIR`. Use split mode for now and start only the database.

   ```bash
   : "${CHARLOTTE_DATA:?Export the new directory}" "${BACKUP_DIR:?Export the backup directory}"
   export COMPOSE_PROFILES=split
   docker compose up -d --wait postgres
   ```

2. Restore. If the original database is still readable, create the list of rights again first. Without a list, use `--no-grants` and check for yourself what was withdrawn after the backup.

   ```bash
   export CHARLOTTE_PG_EXEC="docker compose exec -T postgres"
   export CHARLOTTE_FILES="${CHARLOTTE_DATA:?Export the new directory}/files"
   ../recovery/restore.sh "${BACKUP_DIR:?Export the backup directory}" --grants /srv/backup/grants.tsv
   ```

3. Save the report on the screen. The restore script starts no service. If it fails, stay isolated and check the database and attachments first. Row counts and ANALYZE run after the transaction commits, so after a failure the database may already hold data and attachments may have been removed. Keep the evidence and start again with another empty database and directory. Do not retry in place or open traffic.
4. If the backup has an older schema, run `docker compose run --rm migrate` first.
5. **Start only the API** with `docker compose up -d --wait api`, and check cases, attachments and rights. For a single deployment, use split mode for this step.
6. Compare the report with the records of external systems, then start the Workers. They immediately remove expired data.
7. An administrator selects the notification destinations again under "Site settings", then retries notifications or investigations as needed.

External systems may have received requests after the backup, so a restore does the following:

| Item | After the restore |
|---|---|
| Unfinished analysis and recognition | Marked as cancelled if not yet sent, and as unconfirmed if sent. Neither is sent again automatically. |
| Unfinished log investigations | Marked as failed. They can be run again. |
| Notifications waiting for delivery | Marked as failed. An administrator decides whether to retry. |
| External notification destinations | All disabled, so that due-date reminders sent after the backup are not repeated. In-app notifications work as usual. |
| Sign-in sessions | All removed. Everyone signs in again. |
| Access tokens | Only tokens in the list are kept. Without a list, all are removed. |
| Members, roles, teams and systems | Adjusted to the list. Rights outside it are removed. Members created after the backup appear in the report and must be created again. |
| Local passwords | A password changed after the backup stops working and must be set again. |
| Approved articles | Withdrawn if they are not in the list or have a different version |
| Retention days | The shorter of the backup and the list |
| Attachment scans and article vectors | Continue as usual. Article text may be sent to the approved vector service again, without creating duplicate records. |

Cases created after the backup cannot be recovered. Entering the same report again creates a new case and a new analysis.

## Upgrade

1. Check the new version's `SHA256SUMS` and read the new migration files.
2. Stop the API and all Workers. **Every old process must stop before migration.** An API from before batch 6 reports itself as not ready on the new database but still accepts writes. Since batch 7, the API always returns 503 on a version mismatch.
3. Back up and update the list of rights. This backup is what a rollback relies on.
4. Install the new version.
   - systemd: run the new `systemd/install.sh`, run `migrate` and `validate` with Flyway, then start the services.
   - Compose: copy `compose/.env` to the new version's directory and run `docker compose up -d --build --wait` there. It migrates automatically.
5. Check `/readyz` and one synthetic case before reopening.

### Versions that use Rudy

These versions (from `41963c4`) have no new migration but check endpoints more strictly. Old `a2a` and `corgi` settings may not carry over.

1. Check the endpoint, `cardUrl`, real Project ID and credential against [Analysis providers](operations.md#enable-an-analysis-provider). For `llm` and `multimodal` endpoints, also check the limits on host names, address ranges and proxies.
2. Before stopping, wait for running `a2a` and `corgi` rounds to end. After an endpoint or project changes, old rounds can no longer be looked up.
3. Stop all old processes, back up the original `charlotte.env`, then update the allowlist. Old versions cannot read `cardUrl`, so do not add it while one is running.
4. Start the new version, save the same new settings under "Analysis provider", and check with a synthetic case.

Unchanged old settings are never sent elsewhere. New rounds fail with `not_accepted` or `not_authorized`, and the timeline still works.

**Rollback**: the database need not be restored, but the original allowlist and provider settings must be put back together. If the list has even one `cardUrl`, the old version disables all analysis, including `llm`.

## Rollback

The program accepts only its own database version. There are no down migrations, and Flyway's history must not be edited.

| Situation | What to do |
|---|---|
| Both versions have the same schema | Stop the services. With systemd, run the old `systemd/install.sh` and start. With Compose, start in the old version's directory. All data is kept. |
| The new version added migrations | Stop the services, use the new version's `restore.sh` to restore the pre-upgrade backup to an empty database and attachment directory, **do not migrate**, and start the old version. Data added after the upgrade is lost. |

Batch 6 uses V7, batch 7 uses V8, and the fault location and alert version uses V13.

- **V12 and later**: when such a backup is restored, unclaimed alerts that are still scheduled become manual, and the report lists the number of `fault_page` rows. Check who claimed alerts and the on-call data after the backup, withdraw old alerts and confirm again where needed.
- **From V10**: after a backup with the service stopped, migrate the responsibility directory, alerts and reviews in order. Keep the tenant switch off and check old cases first. To roll back, stop every process, reconcile delivered items, restore the V10 backup and the original settings, and take over cases and alerts created after the backup by hand so that nothing is sent twice. Versions that use Rudy are also on V10. Rolling them back also means restoring their [settings](#versions-that-use-rudy).
- **V8 to V10**: V10 only adds records of unfinished uploads. V9 only adds a function and an index for clearing receipts. On sites with much data, writes to `operation_keys` pause while the index is built, so do this with the service stopped. V8 only adds the preferences table and the `jobs.traceparent` column and changes no existing content.
- **To batch 6**: the pre-upgrade backup must still be restored, because the old version is never ready on V8 and its Workers claim no jobs. Batch 6 has no bundle and must be built from source.

## Accept a release bundle

This checks four combinations on local Docker with empty databases. Each signs in through the embedded workbench, creates a case, uploads an attachment, waits for the Worker, restarts, and confirms that the case can still be followed and no job ran twice. `compose-split` also restores the backup to an empty database and directory, signs in again and repeats the check.

```bash
npm ci --prefix web
bash deploy/smoke.sh .local/release/charlotte-<version>-linux-<arch>.tar.gz
bash deploy/smoke.sh <bundle> compose-clamd      # optional: downloads signatures and confirms that the EICAR test file is blocked
bash deploy/smoke.sh <bundle> compose-versions   # optional: confirms that the adapter runs in a restricted container
```

To use Chrome, set `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome`. When Docker's address pool is used up, set `CHARLOTTE_SMOKE_SUBNET` to the first two parts of a free range, for example `10.214`. The systemd part runs in a privileged, disposable Linux container. Afterwards only the logs in `~/workspace/tests/charlotte/smoke-*/` are kept.

## Open work

Isolated acceptance of a candidate bundle is possible now. Do not release to production before P0 passes. Unapproved providers stay off, and staff check and contact the people on duty. Existing work is in the [task list](../../tracking/tasks.md) (Chinese). The items below say what evidence completes them. Private pilot results stay with the deployer.

### P0: before a production release

- [ ] **Alerts and outbound delivery**: synthetic receipts cannot rule out wrong routing or a resend after a dropped connection. Follow [CH-43 stage 4](../../tracking/handoff/start.md#ch-43-第-4-階段) to get a dedicated tenant and allowlist. With one synthetic case, confirm that reads are refused after withdrawal and across teams, and that substitutes, escalation and claims all reconcile in the original case. Check each direct model, A2A, Corgi and multimodal provider you plan to use. Drop the connection after sending, confirm from receipts and deliveries that nothing was sent twice, and have a second person review before opening it.
- [ ] **Data and entry rights**: the [Compose template](../../../deploy/compose/compose.yaml) uses one account for database setup, migration and the application, so the application may get administrative rights. Separate the admin, migration, backup and runtime roles, and test that the runtime role can handle cases but cannot manage roles or connect to other databases. Following [Expose the service](#expose-the-service), confirm that TLS is valid, the three operations endpoints are unreachable from outside, unauthorized accounts cannot read secret files, and attachments that fail the scan are refused.
- [ ] **Restore consistency**: the [restore script](../../../deploy/restore.sh) checks the attachment count only after commit, so a failed query may remove unpacked attachments and leave cases without files. Move the count into the transaction, and keep attachments when the commit result is unknown. With the real storage backend, rehearse a failure before commit, a dropped connection during commit and a failure after it. A count mismatch must roll back, and files must not be deleted when the commit succeeded or is unknown. Follow the [restore procedure](#restore) in isolation, check attachments and the latest list of withdrawals case by case, record the acceptable data loss and recovery time, and switch only when the targets are met.

### P1: candidate bundle and pilot

- [ ] **Target host and load**: synthetic results on another architecture cannot rule out missing host rights or a backlog at peak times. Follow the [checks before the pilot](../../tracking/handoff/start.md#試點前由部署端確認) and complete the [bundle acceptance](#accept-a-release-bundle), upgrade and [rollback](#rollback) on the target native Linux host (for amd64, a real machine of that architecture). With systemd, test version lookup and backup and restore with host tools under the hardened settings. With S3, check objects from the same moment. Confirm that the proxy cuts slow uploads and that clamd is unreachable from outside its isolated network. Following the [alert pilot specification](../../requirements/fault-routing.md) (Chinese), record waiting times at peak and at night, the wrong-routing rate, P90 time to claim and manual takeovers, and compare them with the pilot targets.

### P2: preflight automation

- [ ] **Fewer false alarms about format**: the [offline preflight](../../../deploy/preflight.py) compares the text of images and readiness SQL, so reformatting can trigger a false alarm. Let the preflight and the readiness check share one schema list, and add the existing seven negative cases to the regression tests. Reformatting alone must pass. Bash syntax errors, image mismatches, missing templates, a wrong readiness version, missing migration numbers, swapped systemd roles and a bad Raggle pin must each fail. In CI, keep the preflight without secrets apart from isolated integration acceptance. A person still decides on a release.

### What has been verified

The [release preflight record](../../tracking/handoff/start.md#發布預檢) covers the static V13 checks and nine synthetic tests in four packages. Seven negative cases of the preflight were tested separately. That round did not package or install, and did not run full integration, browsers, containers, database migration, live probes or backup and restore. It used no external knowledge service, real model or identity provider, and measured no real load. Synthetic scores say nothing about a model's accuracy, and a passing probe does not prove that a Worker finished a case.
