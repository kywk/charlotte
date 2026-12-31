English | [繁體中文](../../guides/verification.md)

# Acceptance guide by batch

Acceptance rests on the public results in the [synthetic matrix](../../requirements/acceptance.md) (Chinese). Keep the test environment and everything it produces in `~/workspace/tests/charlotte/<batch and task>/` on the host, or in an isolated worktree, and check the physical path first. Do not mistake a workspace shortcut in the current project for a test copy. Set TMPDIR, HOME, tool and browser caches, the database directory, container bind mounts, and build and report output.

## Lists and statistics

First run the [quick start in the README](../../../README.md#quick-start) and the [local checks](local-development.md#2-core-build--test-commands). Frontend time and category tests run in Playwright's Node environment. Layout cases intercept the API and read the production build. Set `SCREENSHOTS` to the absolute path of `.local/screens` in the isolated copy to check each size.

Also migrate an empty database to V13 and set `CHARLOTTE_DATABASE_URL`, `CHARLOTTE_BIN`, `CHARLOTTE_BROWSER=1` and Chrome as for the integration tests below. Build the executable with the embedded frontend, then run these in order at the root of the copy.

```sh
go test -run '^$' -bench '^BenchmarkWorked$' -benchmem -cpu=1 -count=3 -benchtime=300ms ./internal/sla
go test -count=1 -tags integration -parallel 1 -v ./tests/service -run '^Test(C37|MetricDates|AuditTrail|MetricsWorkbench|ContinuityWorkbench|AccessibilityWorkbench|OperationsWorkbench)$'
```

The working hours benchmark covers only the default round-the-clock calendar. Record the median and number of allocations for each span. C37 checks totals against the details, and the lists also check claims across pages, retries of failed counts and slow queries. These partial results do not stand for the whole matrix or the pilot P90.

## Batch 16: several reports and shared incidents

Prepare V13, the embedded frontend and Chrome with an isolated copy and empty database as below, and set CHARLOTTE_DATABASE_URL, CHARLOTTE_BIN and CHARLOTTE_BROWSER=1. Replay C64–C66 with synthetic data. The alert test also covers C54–C56.

```sh
go test -count=1 -tags integration -parallel 1 -v ./tests/service -run '^Test(CaseFormsWorkbench|SimilarReports|FaultPagesC54C56|SharedIncidentWorkbench)$'
```

To record only the handover of three cases, install an FFmpeg compatible with the frontend's pinned Playwright, set CHARLOTTE_FILM to the absolute path of .local/film in the isolated worktree, and run TestSharedIncidentWorkbench alone. Recording makes the simulated model wait longer and adds captions about each role at the bottom. Do not commit the resulting Charlotte.webm.

## Batch 15: assessment and repair checks

Replay the synthetic answers as described in the [evaluation notes](../../../tests/evaluation/README.md) and confirm that the negative cases are refused. C62–C63 use the isolated copy, empty V13 database, executable with embedded frontend, CHARLOTTE_DATABASE_URL, CHARLOTTE_BIN and CHARLOTTE_BROWSER=1 described below. For Chrome, set PLAYWRIGHT_CHROMIUM_CHANNEL=chrome.

```sh
go test -count=1 -v ./tests/evaluation
go test -race -count=1 ./internal/cases -run TestRetestRequiresFreshPositiveEvidence
go test -tags integration -count=1 -parallel 1 -v ./tests/service -run '^Test(CaseFormsWorkbench|RepairCheck|RepairWorkbench)$'
```

Confirm that wrong trace IDs, repeated operations, other teams, outdated versions and analysis rounds are all controlled. Before following up, check the original assessment, retest and cause as an engineer, then confirm as support that no technical feedback is received. Blind tests with a real model and reviews by a lead are recorded separately.

## Full replay of batches 1–7

This uses the empty database, tools and isolation of the next section. Use isolated worktrees of Bloodhound `81598e5` and the Raggle commit in [versions.sh](../../../deploy/versions.sh), and set `BLOODHOUND_CHECKOUT` and `RAGGLE_CHECKOUT` to their physical absolute paths. Prepare Python 3.12 or later, the Raggle CLI and packages, CodeGraph and JDK 21, and install the Nuxt extractor from Raggle's lock file. Provide pgvector and pg_trgm in a separate PostgreSQL 16 test cluster, and put a connection that can create test databases and roles in `RAGGLE_TEST_DSN`. Never connect to a shared environment.

Every worktree, HOME, TMPDIR and cache stays in the physical `~/workspace/`, and container data is bound only to test directories there. In a new isolated Charlotte worktree, this one command replays batches 1–7 in full.

```sh
python3 -B -m fixtures.raggle.versions bash deploy/check.sh
```

The [synthetic release](../../../fixtures/raggle/versions.py) creates a random database and readers with the least rights, builds and releases two services from Bloodhound, and selects one preview of the same version. The administrative connection is not passed to the product. It starts the [API integration test](../../../tests/service/versions_test.go) and [browser case](../../../web/e2e/versions.spec.ts), then checks parallel versions, instances, missing relations, mismatches and withdrawn rights. On exit it removes the temporary release directory, database and test roles. The lookup side can run on its own with the same Python module and no command after it. Afterwards, clean up Charlotte as in the next section, along with the dedicated Raggle container, data directory and worktrees.

This is also how `TestVersionEvidence` runs. The default integration tests leave it out, so it must be [run before every deployment](deployment.md#run-the-version-lookup-test-before-deploying).

To check the adapter in the Compose image, set `CHARLOTTE_TEST_IMAGE=charlotte:<version>-versions`. The same cases then run in a read-only container without privileges.

The C38 restore case runs `pg_dump` and `pg_restore` in the test database on local Docker. Browser cases always connect to the executable with the embedded frontend. To run them alone, first run `npm run build`, then build with `-tags embedweb`. Installation is accepted separately by the [deployment guide](deployment.md#accept-a-release-bundle).

Models, agents, recognition, vectors, email and Webhooks of batches 5 and 6 use protocol stand-ins and need no external accounts. Install the Raggle package in editable mode (`uv pip install -e "$RAGGLE_CHECKOUT"`), or the extractors will not be found.

| Check | Observed result |
|---|---|
| [C5–C8, C13, C14, C26, C27, C39](../../../tests/service/analysis_flow_test.go) | A real API, Worker and database, with a separate schema per case. One case gives the same result through all three providers, and a failed endpoint passes nothing on. After a Worker is killed, tasks are looked up and not sent again. Follow-up queries that cross cases, repeat, exceed the quota or come late send nothing. |
| [Analysis rounds](../../../internal/jobs/analysis_integration_test.go) | Lease renewal, timeouts, shutdown, changed providers, unapproved destinations and interrupted follow-up queries. |
| [Analysis projection](../../../tests/service/analysis_test.go) | After a code location is withdrawn, neither support nor engineers see conclusions based on it. Only member administrators see provider settings. |
| [C9, C19, C28](../../../tests/service/mcp_test.go) | Reads across tenants are refused, evidence is refused with only administrative or delegation rights, rights can be withdrawn, and the timeline still works with AI off. |
| [C32](../../../tests/service/attachments_test.go) | Only the author can read draft attachments. External endpoints without approval or consent receive nothing, and nothing is sent again after a timeout or interrupted Worker. |
| [C20](../../../tests/service/knowledge_test.go) | Only approved, readable articles are searched. After a withdrawal, REST, vectors and MCP no longer find them. Proposals mask the case's identifiers. |
| [C33](../../../tests/service/notifications_test.go) | Three channels deliver and retry separately, with one notification per event. Approval, member, team and owner are checked again before sending. |
| [C37](../../../tests/service/metrics_test.go) | Statistics match a recalculation from the details, retries add no cases, and earlier missed deadlines survive a reopening. |
| [C35](../../../tests/service/retention_test.go) | Each category is removed on expiry, and a scan of every text field finds nothing left. Without approval nothing is deleted, and a failed file deletion stays for a retry. |
| [Attachments and knowledge](../../../web/e2e/files.spec.ts), [operations pages](../../../web/e2e/operations.spec.ts), [statistics](../../../web/e2e/metrics.spec.ts) | In Chrome: using clues field by field, review and withdrawal, retrying deliveries, keeping input on a settings conflict, and going from statistics to details. |
| C36 [accessibility](../../../web/e2e/accessibility.spec.ts), [preferences](../../../web/e2e/preferences.spec.ts), [error recovery](../../../web/e2e/recovery.spec.ts), [roles](../../../web/e2e/roles.spec.ts) | Contrast, focus, names and touch targets on nine screens at widths 1280 and 390 in both themes. Intake and filters by keyboard, and personal settings after signing in again. Input is kept on lost connections, timeouts, withdrawn rights and conflicts. Pages and server rights agree for six roles. |
| [Continuity](../../../web/e2e/continuity.spec.ts), [case forms](../../../web/e2e/caseforms.spec.ts) | In Chrome: unsent content comes back after a page change, a claim updates only its row, items beyond the first page are counted and listed, and each form keeps input after a failed read or version conflict. |
| [Categories](../../../tests/service/views_test.go) | Lists and counts agree in every category, including paused clocks, overdue, resolved, other teams and filters. |
| C38 [observability](../../../tests/service/telemetry_test.go), [restore](../../../tests/service/recovery_test.go), [embedding](../../../tests/service/release_test.go) | Scans the real `/metrics` and OTLP content for fixed labels only. Restores a real backup and applies withdrawals and expiry again, with no more requests to the external stand-ins. The API refuses to serve on a version mismatch. |
| [Provider settings and two roles](../../../web/e2e/provider.spec.ts), [analysis results](../../../web/e2e/analysis.spec.ts) | In Chrome: disabling and changing the provider, version conflicts, confirming a reply after using the draft, and going from a hypothesis to its counterevidence. |

## Batches 1–3 from an empty database

Put Go 1.27.4, Node 22.24.0 and npm from [.tool-versions](../../../.tool-versions) on PATH. You also need Bash, Python 3, shasum, OpenSSL, a local Docker Unix socket, Chrome, and access to download public dependencies and images. The tests use a synthetic sign-in service and several Elasticsearch HTTP stand-ins that record requests. The replay script clears inherited site settings and needs no production directory or log cluster.

Run this at the root of the project with the version to check already committed. Each round uses a new isolated worktree, and existing databases are not overwritten.

```sh
mkdir -p "$HOME/workspace/worktrees/charlotte"
run=$(mktemp -d "$HOME/workspace/worktrees/charlotte/batch3-XXXXXX")
git worktree add --detach "$run" HEAD
(cd "$run" && bash deploy/check.sh)
```

The [acceptance script](../../../deploy/check.sh) checks the physical path, tool versions and any existing database, then starts PostgreSQL with [db.sh](../../../deploy/db.sh) and runs Flyway migrate and validate. After that it runs npm ci, the Vue type check and build, the Go build and `go test -count=1 -tags=integration -v ./...`. The tests start real services, and `CHARLOTTE_BROWSER=1` runs Playwright on C29, the case workbench and the investigation with three roles. `go test ./...` on its own runs the default tests and the synthetic evaluation, without the service acceptance tagged `integration`.

| Check | Observed result |
|---|---|
| [Job queue](../../../internal/jobs/jobs_integration_test.go) | Of two competing Workers only one succeeds, locked rows are skipped, and an expired generation can neither finish nor reschedule. |
| [Processes](../../../tests/service/process_test.go) | With a wrong version, the process lives but is not ready. A separate Worker that holds a lease is interrupted, the lease time is moved to its expiry, and the combined process takes over and records one completion. |
| [C29](../../../tests/service/c29_test.go) | An enterprise account in east and a local account in west have the same name. Reading across tenants returns 404 and missing rights 403. After sign-out or disabling, old credentials return 401. |
| [Browser](../../../web/e2e/access.spec.ts) | Enterprise sign-in, sign-out, local sign-in, choosing a system and team, refused reads, and disabling a member from another browser. |
| [LDAPS](../../../tests/service/ldap_test.go) | A local TLS directory checks DN escaping, the trust store, wrong passwords, unapproved tenants, suspension and sign-out. |
| [C11, C30, C31](../../../tests/service/cases_test.go) | A case from a description, then a new revision after adding clues. Of two claims at once only one succeeds, and a reopened case must be contacted again. Drafts, paging and version conflicts per case are checked too. |
| [C17](../../../tests/service/sla_test.go) and the [C31 calendar](../../../internal/sla/calendar_test.go) | An overdue case waiting for clues exists before the Worker starts. The first clock stops, handling stays overdue, and holidays and the pause setting are checked. |
| [C12, C18](../../../tests/service/incidents_test.go) | Two cases are replied to and closed separately. Of 300 reports only 280 are confirmed, and recipients are compared one by one. |
| [Case workbench](../../../web/e2e/cases.spec.ts) | In Chrome: continue a private draft, create and claim, then sign in as an engineering lead to register an incident, link it and return to the case. |
| [C10, C16, C40](../../../tests/service/sources_test.go) | Compares fields, time zones, connection tests, prefixes and full trace IDs of two sources. After correcting message times, the search widens only to the second window, and another tenant's source receives nothing. |
| [C2, C3, C21–C25](../../../tests/service/chain_test.go) | Adds an on-screen reference, checks quotas, revokes a source, and tells no match from a timeout. Checks mirrored origins, number conflicts, truncation, manual selection, retries of missing sources, events across IDs and downstream gaps. |
| [Investigation workbench](../../../web/e2e/investigation.spec.ts) | Support and engineers each confirm a candidate and read the case again. Checks technical data hidden from support, the engineer's event graph with the timeline, and an administrator's connection test. |

The script removes the worktree's containers and network on exit. If it was killed, first run `bash deploy/db.sh down` in the same worktree. Confirm that Docker has released the mounts and that the worktree has no changes to keep, then run the commands below from the original project. Go's downloaded modules are read-only by default, so change only this round's cache before removing it. Also remove the round's dedicated PostgreSQL directory named in the startup message. Never remove the shared test root.

```sh
find "$run/.local" -path '*/go/pkg/mod/*' -type d ! -perm -u+w -exec chmod u+w {} +
git worktree remove "$run"
```

## Checking from the outside

| Entry | What to observe | Existing reference |
|---|---|---|
| Public HTTP API | The same and conflicting requests from two tenants and different roles. Check states, response fields, history, visibility and side effects. | [Cases](../../../tests/service/cases_test.go), [incidents](../../../tests/service/incidents_test.go) |
| Controlled sources | Several HTTP stand-ins with different fields, time zones and ID scopes, recording the queries they receive. Inject timeouts, truncation, duplicates and withdrawn rights. | [Log sources](../../../tests/service/sources_test.go), [investigation](../../../tests/service/chain_test.go) |
| PostgreSQL, CI and background jobs | Flyway builds an empty database that takes synthetic snapshots, rollbacks and parallel deployments. Two Workers compete, and a new process recovers after the first is interrupted. | [Version lookup](../../../tests/service/versions_test.go), [restore and interruption](../../../tests/service/recovery_test.go) |
| Browser | One case with two roles, checking themes, keyboard, phones, charts and returning to a page. Responses must not contain fields that the role cannot read. | [Screen examples](../architecture/workbench.md) |
| External protocols | Synthetic agents, models and receivers check the fields sent, destinations, resends, refused reads and that nothing leaves. | [Interfaces](../architecture/interfaces.md) |

Use a controlled clock to replay wider windows, SLA, deadlines, withdrawn rights and cleanup. Use stand-ins only for the few external systems a test needs. Public cases must not depend on private networks, paid models or site credentials. Always check through the real public entry.

## Checking documentation

Run `node scripts/docs/check.mjs` for relative links, anchors and language pairs. In an isolated copy, run Git's whitespace check and parse the Markdown tables and Mermaid. Check [openapi.yaml](../../architecture/openapi.yaml) with an OpenAPI 3.1 validator, and compare the [intake example](../architecture/interfaces.md), [completeness](../architecture/log-sources.md) and [analysis result](../architecture/analysis.md) with CreateCase, CaseDetail, Coverage and AgentResponse. Negative cases such as a wrong prefix or empty supporting evidence must fail. Compare tasks, batches and acceptance numbers one by one.

## How to report

Record the batch, task, version, roles and input, commands, expected and actual results, numbers of passes, failures and skips, the scope of stand-ins, and risks that were not checked. Keep only summaries of public synthetic data. Update the [task list](../../tracking/tasks.md) and [handoff](../../tracking/handoff/start.md), clean up this round's containers, networks and temporary files, and leave a note to keep or delete where personal rules ask for it.

## Batches 8–13

Use the environment above with Raggle at cb15913, prepare the [isolated inspection image](../architecture/analysis.md#isolated-inspection-and-citations-in-the-graph) and set CHARLOTTE_TEST_INSPECT=1. Run the full replay first, including the fault graph, withdrawn sources, shifts, alerts, and disabling and recovery. Then migrate a separate empty Charlotte database to V13 and point CHARLOTTE_DATABASE_URL and CHARLOTTE_BIN to it and this version's executable. Run the cases below with the same isolated tools and a separate Raggle cluster.

```sh
python3 -B -m unittest fixtures.raggle.husky
python3 -B -m fixtures.raggle.release go test -count=1 -tags integration,faultrelease ./tests/service -run '^TestFaultReleaseC60$' -v
```

Check that web, alpha, beta and gamma are each released. After rolling back the frontend, create one case with AI off and one with the synthetic model. Check the four versions, the error thrown by gamma, the single alert and the claim, and store the times for locating, delivering and claiming. Husky uses a stand-in for the collector. The real platform, production models and on-call pilot are accepted separately.

## CH-43 private provider preflight

In an isolated worktree, run `go build -o .local/charlotte-preflight ./cmd/charlotte-preflight` after creating .local. Take only the tool to the deployment. The deployer supplies the same CHARLOTTE_ANALYSIS_SITES, CHARLOTTE_RECOGNITION_SITES and proxy settings as the Worker, and CHARLOTTE_PREFLIGHT_TENANT. Run `.local/charlotte-preflight`, and never pass credentials on the command line.

The preflight only creates analysis clients locally and checks multimodal sources. It does not connect, read the database or send a case. Run it per tenant. It exits with 0 when llm, a2a, corgi and multimodal are all ok. missing means not configured, invalid that the settings cannot be used, and duplicate that a grant cannot be chosen uniquely for one analysis destination. A site with only some of the providers can still use the enabled features, but cannot complete all four acceptances this way.

After it passes, DNS, the real Project ID, cards, signatures, receipts and the actual tenant selection still have to be checked. Send one synthetic case through each on the deployment, and record acceptance, lookup and citations for each round. When the response is interrupted after sending, a direct A2A round without a task ID should stay unknown, and Corgi is looked up by the original message ID. Check how many times the remote side accepted it, and never send it again. Use a synthetic image to check multimodal recognition and confirmation by the user. Results stay with the deployer.
