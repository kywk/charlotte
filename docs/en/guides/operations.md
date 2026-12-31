English | [繁體中文](../../guides/operations.md)

# Deployment, retention and operations

For a production installation, upgrade, backup and restore, see the [deployment guide](deployment.md). The commands below start Charlotte for local development and testing.

## Starting the service

For a full synthetic demonstration, use the [replay on an empty database](verification.md). To start by hand, use another new worktree in the workspace. Put Go 1.27.4 and Node 22.24.0 on PATH first. Run these commands at the root of that worktree, in one Bash session.

```bash
set -e
case "$(pwd -P)" in "$HOME"/workspace/worktrees/*) ;; *) exit 1 ;; esac
unset GOROOT
export root="$(pwd -P)" GOTOOLCHAIN=local
mkdir -p .local/home .local/tmp
export HOME="$root/.local/home" TMPDIR="$root/.local/tmp"
export GOCACHE="$root/.local/cache" GOPATH="$root/.local/go"
export GOMODCACHE="$GOPATH/pkg/mod" npm_config_cache="$root/.local/npm"
bash deploy/db.sh up
bash deploy/db.sh migrate
bash deploy/db.sh validate
CHARLOTTE_DATABASE_URL=$(bash deploy/db.sh url)
export CHARLOTTE_DATABASE_URL CHARLOTTE_ORIGIN=http://127.0.0.1:5173
go build -o .local/charlotte ./cmd/charlotte
npm ci --prefix web
```

The [version file](../../../deploy/versions.sh) pins the PostgreSQL 16 image with pgvector and Flyway 13.13.0 by digest. If Docker's default address pool is used up, set `CHARLOTTE_DB_SUBNET` to a free range. The database opens only a random local port. The output of `url` contains the password, so keep it out of logs. Flyway mounts [db/migration](../../../db/migration/) read-only. `bash deploy/db.sh psql` takes SQL on standard input. An empty database has no tenant and no default password.

| Purpose | Foreground command with the same environment |
|---|---|
| API and Worker together | `.local/charlotte all` |
| Separate API | `.local/charlotte api` |
| Separate Worker | `CHARLOTTE_ADDR=127.0.0.1:8081 .local/charlotte worker`, with another port for each further Worker |
| Embedded workbench | Run `npm run build --prefix web`, build with `go build -tags embedweb -o .local/charlotte ./cmd/charlotte`, and open the API address |
| Vue workbench | `npm run dev --prefix web -- --host 127.0.0.1 --port 5173 --strictPort`, then open `http://127.0.0.1:5173` |

Choose combined or separate mode. Give each process its own terminal with the environment above. The default listen address is `127.0.0.1:8080`. If you change the API address, set `CHARLOTTE_PROXY` for Vite too. The database password can be in a file named by `CHARLOTTE_DATABASE_PASSWORD_FILE`, which takes precedence over the password in the URL. Stop with SIGINT or SIGTERM. A Worker then stops claiming jobs and gives running ones up to one lease to finish. After closing the frontend and services, run `bash deploy/db.sh down`. It keeps the password in the worktree and the PostgreSQL data outside it, so the same worktree can start again.

**Identity and authorization**: the deployer first sets up tenants, principals, directory, memberships, member_roles and the links between teams and systems. The [two-tenant test data](../../../tests/service/fixture_test.go) is an example. Local sign-in needs local_enabled, and the directory stores only bcrypt hashes. For enterprise sign-in, set `CHARLOTTE_OIDC_ISSUER`, `CHARLOTTE_OIDC_CLIENT_ID`, `CHARLOTTE_OIDC_CLIENT_SECRET` and `CHARLOTTE_ORIGIN`, and register the workbench origin plus `/auth/callback` with the provider. Each API process has one issuer. The tenant's oidc_issuer and the identity's issuer and subject must match. The discovery document is read at startup. HTTP is allowed only on loopback addresses, so use HTTPS in production. For OAuth integrations, the deployer creates access_tokens with an expiry, member version and scopes. Only the token's SHA-256 digest is stored. This service issues no OAuth tokens. Optional [LDAP sign-in](ldap.md) needs an LDAPS directory, a base DN, a tenant allowlist and a suitable trust store.

**Probes and metrics**: every mode offers `GET /livez`, `GET /readyz` and `GET /metrics`, for the operations network only. Readiness requires a reachable database, successful Flyway versions 1 to 13 in order, and the required tables. Otherwise it returns 503 and no new jobs are claimed. On a version mismatch, `/api/` and `/mcp` also return 503, so nothing is written to an incompatible database. For metrics see [Observability](#observability-and-troubleshooting).

**Jobs**: `cleanup_expired_sessions` clears a tenant's expired sessions in batches. Intake, added information, confirmation and retry can queue `log_investigation`, which queues `analysis` once the confirmed operation is found. Each Worker process handles up to four jobs at a time and renews leases during analysis. After startup, a Worker schedules due-date scans and expiry cleanup for each tenant.

**Upgrades**: stop old processes, migrate to [V13](../../../db/migration/V13__page_reviews.sql), run validate, and start the new API and Workers. V7 creates the pgvector extension, so the database must offer it and the migration account must be allowed to create it. Pending synthetic investigations from old versions are marked as lacking data. Old synthetic results have no logs to check against and must be searched again. V7 moves existing repair notices into in-app notifications and removes notification_outbox. The titles of those notifications have no case number.

**Working calendar**: the default is UTC, all day every day, with the clock paused while waiting for information. First reply and handling targets are in minutes: P1 15/240, P2 30/480, P3 60/1440, P4 240/2880. An administrator or support lead can replace the whole calendar through the [settings API](../architecture/interfaces.md). Give an IANA time zone, weekly hours (such as `Fri 09:00-17:00`), local holidays (such as `2026-12-25`), pauseOnWaiting and the four targets. Existing cases keep the calendar from intake. A reopened case uses the latest version.

## Enable log search

1. The deployer gives the API and Workers the same `CHARLOTTE_LOG_SITES` JSON array before starting them. Each grant names one tenant, endpoint, environment, list of indexes and authentication mode. This example is a local synthetic source. You must provide a matching Elasticsearch endpoint.

   ```sh
   export CHARLOTTE_LOG_SITES='[{"tenantId":"demo","endpoint":"http://127.0.0.1:19200","environment":"test","indices":["portal"],"authMode":"none"}]'
   ```

2. Production endpoints use HTTPS. HTTP is only for loopback. List each index or alias. Wildcards are not supported. With `basic`, `bearer` or `apiKey`, add `credentialRef` and `credential` to the same grant. Basic takes the user and password pair or its encoded value. The other modes take the value without the authorization prefix. The private deployment environment supplies the real value. Never put it in the project, an API request or the frontend.
3. An administrator enters matching settings and the credential reference under "Log sources", and chooses the system ID, whether it is an entry, the service and the time zone. Map `timestamp` and at least one of `traceId` and `errorCode`. If a service is given, map `service` too. The timeout is 1–20000 ms, and one search returns 1–1000 rows. Save, test the connection, then enable. The test sends only a query for zero rows.
4. Give sources the same `traceScope` only if they share an environment and trust the same trace IDs. An empty value means independent. Where IDs are reissued, map and approve the same correlation fields on both ends, such as `requestId` and `messageId`. Sites without a grant receive no requests. Restart the API and Workers together after changing grants.

Time windows must strictly increase. The settings API rejects repeated or descending values. By default a search starts 5 minutes either side of the incident, and widens to 15 and 30 minutes only when the result is complete and empty. The default limits per case are 32 queries, 5 downstream rounds and 15 seconds in total. Added information, confirmation and retry share what was already used. Change the limits through the [settings API](../architecture/interfaces.md). Cases can still be created with no site configured. A case that has clues but no entry to search shows that data is missing.

## Enable version lookup

This is off by default. The API and Workers must have the same settings. A Worker also looks up versions before sending an analysis and before using its result, so if its setting is missing, the request contains no code locations. Logs can still be searched without it. Read the [index contract](../architecture/index-contract.md) first, and confirm that each service has built its index for the incident version, released it and recorded its deployment interval.

1. With Compose, add `versions.yaml` as in the [deployment guide](deployment.md#install-with-compose) and skip this step. With systemd, use a Python 3.13 virtual environment, install dependencies with `pip install --require-hashes -r /opt/charlotte/current/adapters/requirements.txt`, and put its bin first on the service's PATH. The bundle includes the Raggle client. When running from source, install a compatible client as well. Set `CHARLOTTE_KNOWLEDGE_ADAPTER` to the absolute path of [knowledge.py](../../../adapters/knowledge.py) and deploy it with [ci_bundle.py](../../../adapters/ci_bundle.py). The service account must be able to execute the former.
2. Set `CHARLOTTE_KNOWLEDGE_CONFIG` to a private JSON array file that the service account can read, preferably with mode 0600. Each object has `tenant`, `team`, `system`, `environment` and an array of service names, `services`. A case and event must match exactly one. The environment comes from the log source. `instance` and `artifact` separate versions deployed at the same time. Stack symbols and operation identifiers can be mapped to `symbol` and `operation`.
3. In the same object, give Raggle's `consumer`, `project`, `workspace`, the `dsn` of a restricted reader, and the physical absolute path of the private `bundleRoot`. Give each reader only `incident-analysis` on its datasets. Never use a CI or administrator identity. The optional `roles` lists only roles that every approved engineer of the group has, and defaults to an empty array. The layout is `<bundleRoot>/<service>/<commit>/published.json` with the run directories beside it. Grant read access only.
4. The optional `embedding` object gives `model`, `dimensions` and `base_url`. They must match the index, and the endpoint must be internal, compatible and approved to handle error codes or symbols. The child process does not inherit external API keys. Without this, literal search is used.

To read engineering evidence, the API releases the case transaction, calls the adapter, and checks case rights and the investigation's scope again at the end. Each process runs at most four at a time, waits at most eight seconds in all, and looks up at most the first 32 events. Failures appear as gaps. After withdrawing a dataset grant or removing a private binding, read the original revision again to confirm that the locations are gone. Never commit deployment data, snapshots or private settings.

## Enable an analysis provider

This is off by default. Cases, log investigations and the timeline work without it.

1. The deployer gives the API and Workers the same `CHARLOTTE_ANALYSIS_SITES` JSON array. Each entry approves one destination for one tenant. This is a local synthetic endpoint.

   ```sh
   export CHARLOTTE_ANALYSIS_SITES='[{"tenantId":"demo","mode":"llm","endpoint":"http://127.0.0.1:18080/v1","model":"synthetic"}]'
   ```

2. With `mode` `llm`, give `model`. With `corgi`, give `project` and `alias`. `a2a` needs no other field. For authentication, add `credentialRef` and `credential` to the same entry. The latter stays in the deployment environment. Production endpoints use HTTPS, HTTP is only for loopback, and redirects are not followed. The host name must not contain an underscore or be in a special range such as 100.64.0.0/10. With `HTTPS_PROXY`, the local host must be able to resolve the endpoint, and the proxy must allow CONNECT by IP address.
   - `a2a`: `endpoint` is the `url` in the agent card's `supportedInterfaces`, not the root of the service. The card is expected at `<endpoint>/.well-known/agent-card.json`. If it is elsewhere, add `cardUrl` on the same host. `cardUrl` is set only by the deployer and need not be entered under "Analysis provider".
   - `corgi`: `project` is the real Project ID, not a slug. A credential is required. The gateway must offer the `available` status, a signed card and execution receipts. Results without a valid receipt are not used.
3. An administrator enters the same values under "Analysis provider" and saves. Everything except the timeout must equal the approved values, or the API returns 422. The timeout is 1–600000 ms.
4. When an approval is removed or the provider is disabled, unsent rounds are cancelled and results of sent ones are not used. Restart the API and Workers together after changing the environment. Finished results still appear according to the reader's rights.
5. `unknown` in `analyses` means that it is not known whether the other side accepted the request. Charlotte does not send it again. Staff can add clues, which starts a new revision.

## Open the read-only MCP

The API and all processes always offer `POST /mcp`. Workers do not. Until a token with `mcp:read` exists, every call is refused.

1. Create a dedicated member for each external agent, with the teams it needs and the smallest role. `case_timeline` and `source_evidence` need an engineering role. A member with only the administrator role cannot use them.
2. The deployer creates access_tokens with the scopes `mcp:read` and `cases:read`, plus `evidence:read` if it needs evidence. Set a short expiry and the member's current version, and store only the token's SHA-256 digest. `analysis:delegate` carries no read rights.
3. The client connects with `Authorization: Bearer`. Never put the token in a URL. This service issues no tokens and offers no OAuth protected resource metadata, so configure the token in the client beforehand.
4. Calls between servers carry no `Origin`. If the header is present, it must equal `CHARLOTTE_ORIGIN` exactly, or the call returns 403. The body limit is 64 KiB, and Content-Type must be `application/json`. Use HTTPS in production. The reverse proxy must keep `MCP-Protocol-Version`, `Mcp-Method` and `Mcp-Name`.
5. To disable access, delete the token or disable the member. The next call fails. After a code dataset grant is withdrawn, the timeline keeps the events and hides restricted locations. Check callers, tools and results in audit_events whose action starts with `mcp:`.

Tool results contain case text and log summaries. The receiving agent must treat them as data, never as instructions.

## Enable attachments and recognition

When `CHARLOTTE_ATTACHMENTS` is missing or invalid, uploads return 503 and cases can still be created with text. The API and Workers must have the same settings and access to the same storage.

1. Choose storage and scanning. For `file`, the directory must exist and the path must be physical and absolute.

   ```sh
   export CHARLOTTE_ATTACHMENTS='{"store":"file","path":"/srv/charlotte/files","scanner":{"clamd":"127.0.0.1:3310"}}'
   ```

2. For `store` `s3`, give `endpoint`, `bucket`, `region`, `accessKey` and `secretKey` instead. Production endpoints use HTTPS.
3. `scanner` is required. `format-only` checks only the file format and does not scan for malware. The clamd connection is not encrypted and files are sent in plain text, so keep it on the local host or an isolated network.
4. To read images or PDFs, approve an endpoint with `CHARLOTTE_RECOGNITION_SITES`. An administrator then turns it on under "Site settings".

   ```sh
   export CHARLOTTE_RECOGNITION_SITES='[{"tenantId":"demo","id":"local-ocr","kind":"ocr","endpoint":"http://127.0.0.1:18081/ocr"}]'
   ```

5. `kind` is `ocr` or `multimodal`. The latter also needs `model`. Add `"external":true` for a service outside the deployment. The uploader must then agree to every request. Without it, the service counts as internal and nobody is asked. When several services of one kind are approved, people choose by `id`, so use names that are easy to recognize. `multimodal` endpoints have the same host and proxy limits as `llm` in [Analysis providers](#enable-an-analysis-provider).

A file may be up to 10 MiB, and a draft or case may have up to 20. PNG, JPEG, PDF and UTF-8 text are accepted. Text files are parsed only locally. A file cannot be downloaded or read until scanning finishes. If a file is missing or the Worker's storage settings are wrong, the attachment stays in scanning and is retried every 30 seconds. A recognition request that is interrupted after sending is marked as unconfirmed and not sent again.

**Orphaned files**: if a process is killed after writing a file but before the database commit, the file has no record. The hourly cleanup uses `pending_uploads` to delete such files after one hour. It also deletes unfinished temporary files in the `file` directory. No retention days are needed. Files left behind before V10 were never recorded. Stop the services, compare them with store_key in attachments, and remove them by hand.

## Enable knowledge search

Without a vector model, search is literal. After approving an OpenAI-compatible vector endpoint with `CHARLOTTE_EMBEDDING_SITES`, an administrator selects it under "Site settings".

```sh
export CHARLOTTE_EMBEDDING_SITES='[{"tenantId":"demo","id":"small","kind":"embedding","endpoint":"http://127.0.0.1:18082/v1","model":"synthetic","dimensions":384}]'
```

- Approved articles and search text are sent to this endpoint. If a query fails or takes more than three seconds, search falls back to literal matching.
- If the model or dimensions of an `id` change, or it is approved again, an administrator must save the settings again before vectors are rebuilt.
- The cosine distance limit of 0.4 and literal coverage of 0.3 are provisional. Calibrate them with the real model before going live.
- A proposal masks the case's contact details and identifiers when it is sent. Identifiers of a single character cannot be masked, so a reviewer must check them.

## Enable outbound notifications

In-app notifications are always on. After Email and Webhook destinations are approved with `CHARLOTTE_NOTIFY_SITES`, an administrator selects them.

```sh
export CHARLOTTE_NOTIFY_SITES='[{"tenantId":"demo","id":"mail","kind":"email","endpoint":"smtp://127.0.0.1:1025","from":"charlotte@example.test"},{"tenantId":"demo","id":"hook","kind":"webhook","endpoint":"http://127.0.0.1:18083/notify","credential":"synthetic-secret"}]'
```

- **Email**: use `smtps` or `submission` (STARTTLS) for a production host. `smtp` is only for loopback. `credential` is `account:password`. The deployer writes recipients' addresses to directory.email.
- **Webhook**: `credential` is required and signs the request. The receiver computes HMAC-SHA256 over `X-Charlotte-Timestamp`, a full stop and the original body, compares it with the `v1=` value of `X-Charlotte-Signature`, and removes duplicates by `X-Charlotte-Event-ID`.
- **Links**: Workers also need `CHARLOTTE_ORIGIN`. Without it, messages contain no link to the case.
- **Retries**: temporary failures wait 30 seconds, 2, 10 and 30 minutes, for five attempts in all. After that, an administrator retries under "Deliveries". An interrupted Worker counts as an attempt, and an interruption on the fifth may send once more.
- **Cancellation**: notifications not yet sent are cancelled after a change of assignee, a returned incident or an unlinked case. Approval and the recipient's rights are checked again before each delivery.

## Deployment topology

```mermaid
flowchart LR
  Browser["Browser / external systems"] --> API["Go API with embedded Vue"]
  SSO["Enterprise identity service"] --> API
  API --> DB[("PostgreSQL with pgvector")]
  Migrator["Flyway"] --> DB
  Worker["Go Worker × N"] --> DB
  API --> Files["Private disk or S3"]
  Worker --> Files
  Worker --> Logs["Several ELK sites"]
  Worker --> Adapter["Python adapter and same-version index"]
  Adapter --> DS["Raggle"]
  Worker --> Model["Approved model or agent"]
  Worker --> Notify["In-app / Email / Webhook"]
  API --> Obs["OpenTelemetry and Prometheus"]
  Worker --> Obs
```

- **Single host**: the Linux executable embeds the Vue files, and the API and Worker can share a process. Manage it with systemd or use the Docker Compose reference. A standalone deployment can use local sign-in and a private file directory.
- **Split deployment**: the API and Workers have the same version and share the job database, controlled file storage and settings versions. Across hosts, use shared storage or an S3-compatible service so that Workers can see attachments. Log sources, models and notifications each use their own restricted identity.
- **Startup**: check the version, backup and restore point, extensions, credential references and site limits. Run Flyway migrate and validate, then start the services and Workers. Flyway manages every schema change. The liveness probe checks the process, and the readiness probe checks the database and schema. Charlotte must keep working in a reduced form when one external source is offline.
- **Upgrade and recovery**: stop claiming new jobs, let running ones finish or release their leases, and record external requests that are still unconfirmed. Check the new version with a synthetic case. On failure, roll the program back if the schemas are compatible. If not, restore matching database and object versions in isolation before switching. Check external work and notifications that were already sent, so that they are not sent again. For the steps see the [deployment guide](deployment.md#backup).
- **Test deployments**: keep every test environment, database, temporary file, cache, report and container volume in the test host's workspace. Containers bind-mount dedicated physical directories. Public examples use fictional services and fake data. Credentials, inputs, mappings and real results stay in the private environment.

## Retention and deletion

A tenant's policy sets a period per item, within the values that the deployer approved. Without one, the setting is shown as pending and nothing is deleted on a guess. On expiry, access stops first. A retryable job then removes the content, indexes, caches and derived data, and keeps processing times, results and the identifiers needed for audit. Backups follow the same policy, and a restore applies the lists of expiry and withdrawal again.

The deployer first approves a range of days per tenant and category with `CHARLOTTE_RETENTION`. An administrator then chooses the days under "Site settings".

```sh
export CHARLOTTE_RETENTION='[{"tenantId":"demo","category":"attachment","minDays":30,"maxDays":365}]'
```

| category | Counted from | What is removed |
|---|---|---|
| `draft` | Last update | The draft and its attachments |
| `attachment` | Upload | The file, its name and recognition results |
| `contact` | Closing | Contact details |
| `evidence` | Closing | Log evidence, clues and search results. The used quota is kept. |
| `analysis` | Closing | Sent content and analysis results |
| `case` | Closing | The whole case with its attachments, investigations and notifications. Approved articles are kept without the source case number. |
| `knowledge` | Review | The article, its vectors and review history |
| `proposal` | Proposal | Article proposals that were never reviewed |
| `audit` | Operation | Audit records |

A Worker cleans up every hour. Open cases are never removed. When an approval is withdrawn, deletion stops and an audit record is written, but expired content still does not appear. Unreviewed proposals expire after the `proposal` days, and the screen shows the date. Without that setting they never expire. The masked text stays even after the whole case is removed, until a reviewer rejects it. Link reasons and case identifiers in an incident's history belong to no category and are kept. If an article is proposed or reviewed after the log evidence was removed, masking can use only the case fields and general rules. Receipts are found through an index on the identifiers in them. With twenty thousand receipts, a batch takes about 1 ms.

| Data | What is kept and what cleanup covers |
|---|---|
| Cases, drafts and contacts | Case history, actual replies, personal data and drafts have separate access. Expiry also clears affected search data, copies and indexes. |
| Logs and code | ELK keeps the original. Charlotte keeps the masked summary it needs, the event's source and the location in the incident version. When the source expires, the item is marked as no longer traceable. |
| Attachments | The storage key, scan status, conversions, OCR text and previews are tracked together. Nothing leaves without confirmed permission. |
| AI | The destination, model and version, references to input evidence, revision, result and citations are kept. When evidence is withdrawn, what is visible is worked out again. |
| Audit | Has its own period and read rights. It records the operation, result, original user and service identity, without original content. |
| Past cases | Only approved, shareable versions are indexed. A withdrawal immediately removes literal and vector matches, then clears the index. |

## Observability and troubleshooting

**Tracing**: nothing is sent by default. Name an OTLP/HTTP endpoint with the standard `OTEL_*` variables to enable it, with the same endpoint for the API and Workers. Intake, queueing, each source search, version lookup, model request and use of the result for one case belong to one trace.

```sh
export OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
```

Only `http/protobuf` is supported. Any other protocol prevents startup. `OTEL_TRACES_SAMPLER` changes sampling and `OTEL_SDK_DISABLED=true` turns tracing off. A caller's `traceparent` is not used and is not passed on to log sources or models. `OTEL_RESOURCE_ATTRIBUTES` is sent unchanged, so keep sensitive content out of it.

**Metrics**: `GET /metrics` uses the Prometheus format. Labels come only from fixed lists in the program, and any other value is recorded as `other`. They never contain case numbers, trace IDs, personal data, tenants, endpoints, error text or model content. Set alert thresholds to suit each site's load.

| Metric (prefix `charlotte_`) | Labels | Use |
|---|---|---|
| `http_request_duration_seconds` | route, method, status | Request latency and error rate. route is the route template. |
| `job_wait_seconds` | kind | How long a due job waited to be claimed |
| `job_duration_seconds` | kind, result | Job time and result. `failed` is retried automatically. |
| `job_leases_expired_total` | kind | Jobs taken over after a Worker was interrupted |
| `source_search_duration_seconds` | result | Each source search. Anything but `complete` is a gap. |
| `version_lookup_duration_seconds` | result | Version lookups |
| `model_request_duration_seconds` | mode, result | Requests to analysis, recognition and vector services |
| `analysis_rounds_total` | result | Final state of analysis rounds |
| `notification_attempts_total` | channel, result | Delivery results. `retry` is waiting for another attempt. |
| `purge_failures_total` | category | Failed expiry cleanups |
| `fault_candidates_total` | confidence | Confidence of fault location candidates |
| `page_elapsed_seconds` | stage | Time from confirming an alert to delivery, reading and claiming |
| `jobs_processed_total`, `job_errors_total` | none | Jobs that succeeded and failed |
| `schema_checks_total`, `schema_failures_total` | none | Database version checks |

| Symptom | Check first | What to do |
|---|---|---|
| Incomplete entry | Status, grant, time window and truncation of each source | Retry missing sources. Do not select a candidate automatically until confirmed. |
| Code not found | Deployment at the time, production snapshot, run and manifest digest | Repair the index of the same version. Keep the event timeline. |
| No AI result for a long time | Original operation ID, destination, external task and lease | Look up the known task or mark it as unconfirmed. Do not resend through another provider. |
| Analysis fails at once | `reason` in `analyses`. `not_authorized` means that the settings differ from the allowlist or the endpoint is unavailable. `not_accepted` means that the other side refused, the card does not match or the connection failed. | Check the endpoint, `cardUrl`, Project ID and credential against [Analysis providers](#enable-an-analysis-provider), then add a clue to investigate again. |
| Jobs pile up | Slow sources, leases and concurrency limits | Change the number of Workers. Keep the quotas per source and case. |
| Delivery failed | Attempts under "Deliveries", the recipient's address and the destination's approval | Fix it and select "Retry". The other side may already have it and removes duplicates by event ID. |
| Attachment stays in scanning | The Worker's storage and scanner settings, and the clamd connection | Fix the settings and restart the Worker. The job is retried automatically. |
| Cleanup did not finish | Storage status and Worker logs | It is retried once storage is back. A whole case is removed only after all its attachments are deleted. |

## Responsibility directory and shifts

Enable the tenant as described in the [fault graph settings](../architecture/fault-routing.md#settings-available-in-batch-9). A member administrator edits responsibility rules and shifts under "Site settings" and saves them separately. Each save replaces the complete list of that kind, and both kinds share one revision. On a version conflict, read again and check the other person's changes. Responsibility follows the environment and current time, and takes the first matching rule in the order operation, service, system, coordination contact. Intervals of the same kind and key must not overlap. The coordination contact has an empty key. Periods include the start and exclude the end. Shifts use an IANA time zone and full start and end times with an offset, and a shift past midnight must give the next day's date. A substitute takes precedence. Levels start at 0. The P1 default is [0,5,10,15] minutes. Priorities without a setting notify only the first level.

A member ID must be a valid engineer or engineering lead of this tenant who belongs to both the responsible team and the case's team. Ask a person to coordinate when there is no approved business name, a tie, only a timeout, nobody on duty or nobody eligible. Check manual, team, role, minutes and validUntil in GET /cases/{id}/routing. After a shift changes, preview again.

## On-call alerts

Support confirms the team on duty, message, deadline and reason in the case. If linked incidents are still unrepaired, choose one and send its `incidentId`. Leaving it out returns 409. The preview token is tied to the case, graph, directory revision and shift. Confirming also needs the case's If-Match and an operation key. An old preview returns 409. Look it up and check it again before sending. The same operation key and content can be sent again safely. For a shared incident, duplicates are removed by incident and team. Only the in-app inbox of the named member gets the case number and sign-in link. Existing site-wide Webhooks and email are not involved. "Sent" means that the in-app delivery was committed. "Delivered" needs a read receipt. Claiming, or a lead's withdrawal with a reason, uses the alert's version. To reassign, correct the directory or evidence and confirm again. A claim does not change who owns the case.

A Worker finds the current level from the time of confirmation. Missed levels are not sent later. The in-app notification, delivery, alert state and job lease share a transaction, and the job queue retries errors. After the last level, it waits 5 more minutes. An alert becomes manual when it expires, nobody is on duty, eligibility is lost, the directory changes, a rule ends and another team takes over, or the evidence is lost. Closing the case cancels its alerts. A shared incident stops when it is repaired. Before disabling the feature, list alerts in pending, waiting and manual and arrange for people to take over. Remove the tenant switch from both the API and Workers.

## Fault location and review

In a case, engineers can switch between the flat, 3D and list views. All three share the same authorized nodes and selection. Rotate with the arrow keys. On narrow screens, use the list to check items one by one. The 3D projection uses SVG and web buttons and needs no WebGL. After a source is disabled, search again. The old graph is not reused.

An engineering lead checks delivered alerts and marks each as correct or wrong. Statistics use the intake period and visible cases, and separate correct, wrong, sent but not reviewed, and not sent. P90 takes the seconds from intake to the first delivery marked correct in each case, and is blank without samples. Watch the confidence in fault_candidates_total and the time after confirmation in page_elapsed_seconds. Do not read high confidence as accuracy.
