English | [繁體中文](../../requirements/spec.md)

# Charlotte intake and investigation specification

Support can create a case from a description alone. Once clues are added, the same case should show which operation failed, which system may be at fault, the evidence and gaps, whom to contact now, and whether anybody has taken over. The aim is to shorten the time from intake to the first correct alert and to avoid passing a case from team to team. Support still confirms everything that is said to the person who reported it.

This page and [fault location and direct alerts](../../requirements/fault-routing.md) (Chinese) together define the whole product. Check how it is used against [handling one case](../architecture/workbench.md#from-a-report-to-a-claimed-alert), and results against the [synthetic acceptance matrix](../../requirements/acceptance.md) (Chinese). Batches are the order of delivery. For what has been delivered and what still needs real tests see the [handoff notes](../../tracking/handoff/start.md) (Chinese).

| Design question | Where it is answered |
|---|---|
| What each role sees and does | [Glossary](../GLOSSARY.md), [workbench](../architecture/workbench.md), [visual specification](../../../DESIGN.md) |
| Services, states and consistency | [Architecture](../architecture/overview.md), [data model](../architecture/data-model.md), [decisions](../../adr/) |
| How to rebuild evidence and choose a contact | [Several log sources](../architecture/log-sources.md), [incident version](../architecture/index-contract.md), [analysis contract](../architecture/analysis.md), [location and alert rules](../architecture/fault-routing.md) |
| How to integrate | [Interfaces and sequences](../architecture/interfaces.md). [OpenAPI](../../architecture/openapi.yaml) defines REST fields, states and errors |

## Smallest end-to-end acceptance for a rebuild

Follow the one case "the application failed to send" in the table until it is closed. In each row, check the result that a user can see first, then the failure path. Keep the case number across pages, and record the case version, investigation revision, analysis round and alert separately. Writes and resends follow the [consistency constraints](../architecture/data-model.md) and [OpenAPI](../../architecture/openapi.yaml), and screens follow [DESIGN.md](../../../DESIGN.md).

| Person and action | Passes when | Negative cases to check |
|---|---|---|
| Support creates a case from a description, then adds the time and trace ID | A unique case number appears at once, the case goes from waiting for clues to searching, and the original report is kept | The same operation key adds no case. Several matches ask for a candidate first, and a source timeout keeps the gap |
| Support and an engineer each open the case | Support reads the business path. The engineer can go from a hypothesis to authorized events and versions. It can still be checked with AI off | A withdrawal limits visible content at once. A late result of the last investigation cannot overwrite this one |
| Support checks and confirms, with alerts enabled | The preview follows responsibility and valid shifts. After confirmation, delivery, reading and claiming are followed | A timeout alone does not decide responsibility. A changed shift or evidence needs a new preview. Nothing is sent when the feature is off |
| An engineer claims, checks the repair and hands over | Claiming an alert does not change the case owner. A new operation is retested, and the original clues and history are kept | Recovery cannot be declared without success evidence from the service that failed. Linked cases are still followed up one by one |
| Support records the contact, and a lead checks the statistics | The actual reply needs confirmation, and a closed case can be reopened with a reason. SLA is recalculated from the details | A version conflict keeps the input and asks for confirmation again. Reopening does not erase an earlier missed deadline |

"All" in the workbench covers every authorized case that matches the search, and the other six categories leave out resolved and closed cases. The counts use the conditions that were submitted, but not the quick category or page cursor. The number loaded counts only cases already on the screen. When either the list or the counts fail to load, old results must not appear as new ones.

Statistics are divided into days, weeks starting on Monday, or months in the site's time zone, by intake time including the start and excluding the end. Each period that has cases gives two rows in order, first reply and handling. An incident counts once in a period. Items that are neither due nor finished are not in the rate's denominator. Handling hours add up the working hours of each round less waiting, as configured, and only cases resolved in the last round count towards the average. See C17, C31, C36, C37 and C54–C66 in the [synthetic acceptance](../../requirements/acceptance.md).

## Intake and follow-up

Each report has its own case number and history. The number is `CS-` with at least six decimal digits, padded with zeros. Clients show it as returned, and use the case ID for links and writes. External support systems can create, add clues and search through the API. Sending the same content again with the same operation key must not create another case.

Support can save a draft or create a case directly. A case needs a description or at least one valid clue. When both are empty it is refused. After an error message is pasted, the screen marks the trace ID, error code and time it recognized for support to correct. Contact details and files can be added. The case number appears at intake, and a background investigation starts once there are enough clues.

| Known clues | How it is investigated |
|---|---|
| Full trace ID | Exact match within the approved scope. |
| On-screen trace ID and occurrence time | Searched by the first six or eight characters and grouped by full trace ID. |
| On-screen error code and occurrence time | Searched by the site's error code mapping, listing matching candidates. |
| Only a description, or incomplete clues | The case is created first and missing information is listed. |

The occurrence time and intake time are stored separately. A search by time keeps both the original input and the normalized time. Without a time zone or a reliable default, ask first. A screen name, error message, service or on-screen reference can be added as further clues.

### Case and investigation progress

The two are recorded separately. The table lists the states of each. A case can be investigated several times.

| Dimension | States |
|---|---|
| Case | New, To assign, In progress, Needs info, Needs reply, Resolved, Closed |
| Automatic investigation | Waiting for clues, searching logs, confirm candidate, checking code, AI analysis, analysis complete, not enough data, investigation failed |

Cases can be assigned to a team, claimed by a person and reassigned. P1 urgent is an outage of a core service or a large impact, P2 high an important function that fails, P3 medium a single failed operation, and P4 low a small problem or a question. An administrator sets the first reply and handling deadlines of each, and the workbench shows reminders for both.

The owner can claim a case, record actions, confirm the actual reply and close it, and reopen it with a reason if needed. A lead can reassign in bulk and read trends, efficiency and on-time rates by system and period. Lists and counts cover every authorized case that matches.

### Several ELK sites and search scope

One deployment can use several ELK sites, and one investigation may need several log sources. Intake must not assume that all services of an application write to the same site. The investigation keeps where each event came from and how complete each source's search was, so that "no events" and "not fully searched" can be told apart.

A search by occurrence time starts with 5 minutes either side by default, and widens to 15 and then 30 minutes only when nothing matched. If nothing is found at the limit, more clues are asked for. With several candidates, automatic selection stops. A site can set the windows and search limits. A timeout, truncation or failed source must never count as no match.

Possible entries are searched first. When the entry is unknown, every authorized possible entry is searched in parallel. A candidate is selected automatically only if this round's entry search is complete and has a single match. Related services are then searched in parallel, following known events, correlation IDs and call relations of the incident version. When downstream is incomplete, a limited assessment can be given with the gap marked, and only the failed source retried.

## From candidate to assessment

1. Support gives clues and the system, and need not know services or where they run. ELK is searched read-only by authorized environment, application, service and clues, showing the time of a match, the difference, the basis and any truncation. Ambiguous candidates are kept and support is prompted to ask more, so that evidence of different requests is not mixed in one assessment.
2. For a candidate that is selected or clearly identified, the timeline is rebuilt, following reissued IDs and asynchronous messages by approved correlation IDs. Raggle is asked by each event's instance, build and deployment period. Parallel versions and gaps are listed, and only a verifiable incident version is used to look up code.
3. Within that version, error codes, classes, methods, APIs and stack symbols are compared exactly first, then CodeGraph checks possible calls, and hybrid RAG search adds semantic clues last. Ranking only selects places to check. Without code evidence, the facts in the logs remain.
4. Charlotte gives AI only authorized, masked data. AI can ask for follow-up queries over several rounds, about related services, correlation IDs, code symbols and calls. Charlotte checks rights, case scope, kind of query, repeats, rounds and total time before running them and returns summaries.
5. The structured contract separates the summary, known facts, hypotheses, suspected system, scope, supporting and opposing evidence, missing information, suggestions and the reply for support. Each hypothesis cites events of this case or versioned code evidence, is ordered by its evidence and marked high, medium, low or not enough evidence. The service that reported the error is kept apart from the microservice or core platform that may be at fault.

## Fault location and on-call handover

Case handling, the automatic investigation and on-call alerts each have their own progress. An investigation candidate answers "which operation", a fault candidate "where it may have gone wrong", and the person on duty "who may take over". [Fault location and alerts](../../requirements/fault-routing.md) are enabled per tenant and off by default.

1. **Locate.** Execution evidence of the selected operation separates who reported, who passed on and the likely source. What the user saw, facts in events, AI hypotheses and causes confirmed by engineers appear separately. Events, location and handover still work when AI is unavailable or its citations are invalid.
2. **Preview.** The system finds a contact by the responsibility directory, the shifts at that moment and rights. With only a timeout, too little evidence, a tie or nobody eligible, a person coordinates. AI must not name the recipient.
3. **Confirm.** Support checks the team, reason, message and escalation times before sending. If a change to the case, evidence or shift invalidates the preview, it must be checked again. An on-call alert goes only to the in-app inbox of the named member.
4. **Take over.** Support follows sent, read and claimed in the case. In-app delivery is based on a read receipt. Reading does not stop escalation. An unclaimed alert escalates as configured and finally goes to a person. Only one person can claim first. A claim stops further escalation and does not change the case owner.

### Several reports and shared alerts

Support records the symptoms first, then checks the clues that are missing or the questions AI asks. Answers are stored apart from the error message, and the investigation continues once clues are added. The system counts only visible cases of the last 15 minutes with the same system and error code that are still unresolved, leaving out this one. When it cannot compare, it does not guess.

A hint must never link cases by itself. Once an engineer confirms a shared incident, its cases can share the cause analysis, repair progress and suggested reply. The scope counts cases and known systems over all visible links. Support confirms an alert, and names one incident when unrepaired links exist. A team is not alerted again while an alert for the same incident is pending or claimed. After a withdrawal it can be checked again. When an incident is repaired, the owners of linked cases are notified, and each case still needs its own retest, reply and closing. See C64–C66 in the [synthetic acceptance](../../requirements/acceptance.md).

### Retest and feedback on the assessment

Support must be able to tell the scope of the search, missing data and the state of the AI response apart. Engineers start a new revision of the same case with a new full trace ID and time, and the original clues stay unchanged. A retest is a successful response, still failing or not enough evidence, by the [criteria](../architecture/workbench.md#investigation-history-and-checking-a-repair). Recovery cannot be declared without new success evidence, and one retest does not change the case status by itself.

Engineers can report the system that was really responsible and the cause, compared with the single first choice of the same investigation and analysis round. The recommended contact, system match and cause comparison are viewed separately. When rights, retention or citations are not enough, an assessment that cannot be verified is hidden. Technical feedback goes to neither support nor the model. For acceptance see C61–C63 in the [synthetic matrix](../../requirements/acceptance.md).

## Tenants, roles and replies

Enterprise SSO, [LDAP sign-in](../guides/ldap.md) and local accounts for standalone deployments are supported. LDAP checks passwords over an encrypted connection and lets only provisioned identities into approved tenants. Each tenant sets its own ELK, AI, knowledge sources, case rights and roles. A role qualifies someone for an operation. What they can read still depends on the tenant, team, case and source.

| Reader | What a case provides |
|---|---|
| Support | Investigation candidates, progress, a plain preliminary assessment, the system that may be failing, questions to ask, suggestions and a suggested reply. |
| Support lead | The team's cases, assignment, SLA and statistics. |
| Engineer | Within their rights, the event timeline, call chain, services and source platforms, incident version, code locations, hypotheses, counterevidence and suggested checks. |
| Engineering lead | Authorized information needed for incidents and work across teams. |
| Knowledge reviewer | Articles to review, de-identified content and solutions. |
| System administrator | Settings for users, roles, sites, each log source's mapping and connection test, knowledge sources, AI and SLA. Administrative rights do not include reading case content. |

An auditor can trace the investigation identity, original operator, case number, sensitive queries and notification history. Support can read a summary marked as a preliminary assessment, edit the suggested reply, contact the person after confirming it, and record the actual time, channel and result. Even when support and engineers work on one case, content is produced by the reader's current rights, so that a summary does not reveal restricted information.

### Past cases

The knowledge base keeps problems, causes and solutions that a person has confirmed, that are de-identified and approved for sharing. It is searched and labelled separately from this case's ELK events and code knowledge of the incident version. An unconfirmed AI assessment must never enter it automatically. With only a similar article, the cause still has to be checked.

## Background analysis and rights

An administrator can set up three kinds of analysis provider. Before sending, the backend stores the original user, case, revision, selected candidate, follow-up round, destination and operation ID. With an external task ID, it can go on looking the task up. When the response to a request is lost, recovery depends on what the provider can do. If acceptance cannot be confirmed, the state says so, and work is not sent twice.

Data owners list the datasets and versions that may be shared. The backend's investigation identity can read only sources approved for the case, and each query records the original operator and case number. The identity, tenant, case and source rights that apply are checked again on search, sending, use of a result and reading. A result must match the current revision, candidate and evidence versions. After a failure or cancellation, the timeline can still be handed over.

## Delivery and integration

- A modular Go monolith provides REST, OpenAPI and read-only MCP. PostgreSQL holds job records, with a schema managed by Flyway. The API and Workers run on one machine or separately, with several Workers. A2A delegation to external agents and MCP read rights are granted separately. MCP reads this case's summary, candidates, evidence and shareable articles by [tool rights](../architecture/interfaces.md#read-only-mcp).
- The frontend uses Vue 3, TypeScript, Vite, Pinia, Vue Router and Element Plus. The workbench is in Traditional Chinese and English, with light and dark themes, keyboard use, custom columns, saved filters, and reading, claiming and replying on narrow screens. Support and engineers have different columns by role.
- Services use Bloodhound's scripts to index Nuxt/Vue and Spring Java, and separately record real deployments, retirement and rollback. Raggle provides controlled code search. Charlotte reads it through a separate Python adapter at first. Past cases use PostgreSQL and pgvector, with separate datasets and rights.
- Rudy connects OpenAI-compatible endpoints, direct A2A and A2A through Corgi. Input is reduced and masked first. Passing work to another destination after a failure is forbidden. The scope, rounds and total time of follow-up queries are limited.
- Images, PDFs and text files use a private disk or S3-compatible storage. OCR and multimodal recognition each need permission, and a person confirms results. Permission for analysis alone never sends original attachments.
- General notifications support in-app, email and Webhook. Notifications to outside and actual replies are recorded. A tenant can set working days, holidays, hours, and whether waiting for clues pauses the clock.
- Retention is managed separately for cases, masked summaries, citations, attachments, AI analysis, past knowledge and audit. ELK keeps raw logs. For code, versions and locations are kept first. The deployer sets the periods.
- Linux executables are released, with an optional embedded frontend, systemd and Docker Compose. OpenTelemetry and Prometheus follow job waiting, source searches and analysis failures. The old prototype can be replaced entirely, without compatibility or migration.

## Acceptance

1. The public HTTP API is the main entry for acceptance, with synthetic identities, a controllable clock, a real disposable PostgreSQL and controlled stand-ins for external services. Judge by the response, state changes, notifications received and audit records that a user can get, not by the order of internal functions.
2. Continue the prototype's cases C1–C9: across services, duplicate codes, timeouts, rollback, model failure, masking, restarts, withdrawn rights and other tenants. Reuse the synthetic logs, versions and HTTP stand-ins, and keep input and expected results that can be replayed.
3. The browser adds only interaction and accessibility that the API cannot show. Separate protocols are accepted with MCP and A2A clients and real index output. Each stage is rebuilt from an empty database and checks idempotency, concurrency, background recovery and negative cases.
4. Full public acceptance must pass the [whole table](../../requirements/acceptance.md) (now C1–C66) with synthetic data and no skips. A partial acceptance lists what was not covered. Performance on private sites and blind tests with real history stay with the deployer.

## Out of scope

Compatibility with the old CLI and SQLite, moving old data, copying a full ELK or source repository into Charlotte, letting a model operate internal systems, closing cases automatically, sending replies without confirmation, and training on or adding unreviewed guesses to shared knowledge. The first version does not promise to resolve every framework, reflection or dynamic call statically, and gaps must be visible.

## Contract summary for a rebuild

To rebuild Charlotte from nothing, use this specification and [DESIGN.md](../../../DESIGN.md) with [OpenAPI](../../architecture/openapi.yaml), the [data model](../architecture/data-model.md), [fault location and alerts](../architecture/fault-routing.md) and the [analysis contract](../architecture/analysis.md). The core states, limits and security rules below help to avoid differences between implementations.

### Three state machines and consistent writes

| Object | States and rules |
|---|---|
| Case (7 states) | `new` → `queued` / `working` / `waiting`; `queued` ↔ `working`; `working` → `waiting` / `pending_reply` / `resolved`; `waiting` / `pending_reply` → `working`; `pending_reply` → `resolved`; `resolved` → `closed`; `closed` → `working` (reopening needs a reason, and the site's transition table can add role and reason limits). Writes use the optimistic lock `If-Match: "<version>"` (412 on a conflict) and are deduplicated by `Idempotency-Key` (409 for the same key with different content). |
| On-call alert (7 states) | `proposed` (preview) → `pending` (confirmed, to be sent) → `waiting` (sent, to be claimed) → `escalated` (escalating) → `claimed` (the first to claim wins, escalation stops and the case owner does not change) / `manual` (nobody on duty, withdrawn rights, expiry, or unclaimed 5 minutes after the last level) / `cancelled` (withdrawn, case closed or shared incident repaired). The preview token is tied to the case, graph, directory revision and shift. |
| Analysis and recognition rounds | `pending` → `unknown` (written before the external request, so that a lost connection does not send work twice) → `running` → `completed` / `failed` / `cancelled`. A result must match the current case revision, selected candidate and evidence versions. |

Every table has `tenant_id`, and composite foreign keys enforce tenant isolation. Paging uses opaque cursors signed with HMAC-SHA256 and tied to the operator, path and conditions.

### Defaults, limits and algorithm bounds

| Area | Defaults and limits |
|---|---|
| SLA calendar | UTC all week by default, paused while waiting for clues. P1 15/240, P2 30/480, P3 60/1440, P4 240/2880 minutes. One target is at most 52 nominal working weeks. |
| ELK search and masking | Windows of `[5, 15, 30]` minutes. Per case at most 32 queries, 5 downstream rounds and 15 seconds in total. Per site 1–20000 ms and 1–1000 rows. An event's `message` is masked, then cut to 300 characters. |
| Fault graph and shifts | The graph is at most 128 calls / 512 edges / 16 levels. `supportPath` has at most 16 nodes and counts only verified calls. Responsibility takes the first of `operation → service → system → fallback`. P1 escalates at `[0, 5, 10, 15]` minutes by default, then waits 5 more. |
| Attachments and recognition | Up to 10 MiB per file and 20 files per case. PNG, JPEG, PDF and plain text are accepted only by content (magic bytes or UTF-8), and BiDi control characters are filtered. Orphaned uploads are removed after 1 hour. |
| Knowledge search | pgvector cosine distance ≤ 0.4 and literal coverage ≥ 0.3. A vector query longer than 3 seconds falls back to literal search. |
| Notifications and retries | A Webhook has `X-Charlotte-Event-ID`, `X-Charlotte-Timestamp` and `X-Charlotte-Signature` (`v1=` + HMAC-SHA256). Failures wait 30 s / 2 m / 10 m / 30 m, with 5 attempts in all. |
| Analysis and follow-up | An analysis request times out after 1–600000 ms. The isolated inspection sandbox has limits of 1 MiB / 4096 B / 3 s / 64 MiB / 0.5 CPU. |

### Security rules and core environment variables

- **Authentication and protection**: browser writes carry `X-Charlotte-CSRF: 1`. The session cookie lasts 8 hours (HttpOnly, SameSite=Lax). OIDC enforces PKCE, state and nonce. LDAP accepts only LDAPS. MCP limits the body to 64 KiB and checks `Origin`. Outbound endpoints refuse redirects, underscores in host names and the special range `100.64.0.0/10`. The reverse proxy must block `/livez`, `/readyz` and `/metrics`.
- **Core environment variables**: `CHARLOTTE_DATABASE_URL`, `CHARLOTTE_ADDR`, `CHARLOTTE_ORIGIN`, `CHARLOTTE_LOG_SITES`, `CHARLOTTE_ANALYSIS_SITES`, `CHARLOTTE_RECOGNITION_SITES`, `CHARLOTTE_EMBEDDING_SITES`, `CHARLOTTE_NOTIFY_SITES`, `CHARLOTTE_ATTACHMENTS`, `CHARLOTTE_RETENTION`, `CHARLOTTE_FAULT_TENANTS`, `CHARLOTTE_FAULT_LABELS`, `CHARLOTTE_INSPECTIONS`, `CHARLOTTE_OIDC_ISSUER`, `CHARLOTTE_OIDC_CLIENT_ID`, `CHARLOTTE_OIDC_CLIENT_SECRET`, `CHARLOTTE_LDAP_URL`, `CHARLOTTE_LDAP_BASE_DN`, `CHARLOTTE_LDAP_TENANTS`, `CHARLOTTE_LDAP_CA_FILE`, `CHARLOTTE_KNOWLEDGE_ADAPTER`, `CHARLOTTE_KNOWLEDGE_CONFIG` and `OTEL_EXPORTER_OTLP_ENDPOINT`. See the [configuration guide](../guides/configuration.md), [deploy/charlotte.env.example](../../../deploy/charlotte.env.example) and the [operations guide](../guides/operations.md).
