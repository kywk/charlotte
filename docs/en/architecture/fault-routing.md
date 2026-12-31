English | [繁體中文](../../architecture/fault-routing.md)

# From incident evidence to a claimed alert

[Specification](../../requirements/fault-routing.md) (Chinese) · [Decision](../../adr/0012-fault-routing.md) · [Current architecture](overview.md) · [Batch plan](../../tracking/implementation-plan.md) (Chinese)

For the interface see [OpenAPI](../../architecture/openapi.yaml). The design uses the existing modular Go monolith, PostgreSQL transactions and Worker leases. New features are enabled per tenant and off by default.

## Release and evidence

```mermaid
flowchart LR
  CI["Fixed frontend or backend version"] --> Build["Offline build and verification"]
  Build --> Bundle["Private index bundle and manifest"]
  H["Release event approved in Husky"] --> Trigger["Isolated plugin outputs a job ID"]
  Trigger --> Broker["Controlled release side checks source and rights"]
  Bundle --> Broker
  Broker --> R["Raggle production snapshot and vectors"]
  Broker --> P["Production CodeGraph selection"]
  CD["Actual start, retirement and rollback"] --> D["Raggle deployment intervals"]
  D --> V["Resolve the version for each event"]
  V --> Q["Read-only lookup and digest check"]
  R --> Q
  P --> Q
  Q --> E["Case citations and evidence gaps"]
```

### Contract for release scripts that run on their own

Under deploy in Charlotte, CH-44 delivers a command-line entry that can be packaged separately, a parameter schema, fixed tool versions, example settings, a guide and a synthetic replay. A service's CI or the controlled release side runs it, and Charlotte need not be running. It follows the [index handoff](index-contract.md) and gives Raggle a v3 snapshot that it can verify, import and search directly. It must not write Raggle's tables itself. For how to use it see the [release guide](../guides/evidence.md).

| Subcommand | Required input | Behaviour and observable result |
|---|---|---|
| build | profile, service, repo, full commit, run, root, bundle and approved settings | Checks the source and version in an isolated copy, calls build of Bloodhound's frontend.sh or backend.sh with --incidents, and creates manifest.json, snapshot.json, codegraph.db and evidence.json |
| verify | service, repo, commit, run and bundle | Verifies offline, checking v3 references, audiences, manifest digests, tool versions and the four files. Refuses path escapes, symbolic links and mixed versions |
| preview | A verified bundle and the service's CI identity | Imports with preview. Limits who can read it and must not update the production pointer |
| release | A verified bundle, a protected release proof and the service's CI identity | Verifies again, uses release --select --skip-embed, checks Raggle's production reference and published.json, and queues embed |
| embed | service, commit, released bundle and approved vector endpoint | Calculates what is missing for the same version and records the model, dimensions and coverage. Can be run again after a failure, and literal search remains |
| record / end | Environment, service, artifact, instance, commit, actual start and optional release label, plus the end on retirement | The CD identity registers with record_deployment, stores the returned ID and closes the same interval with end_deployment. UTC half-open intervals. Refuses conflicts |
| check | Synthetic incident time, service, environment, operation and a read-only identity | Charlotte's existing adapter resolves the version and looks up the exact operation and citations, and returns the state and gaps |

- Frontend input includes pages, feature declarations, JS/TS, HTTP wrappers and API prefix mappings. The call location from page to operation, the frontend build ID and the asset version are kept. An old tab must be identifiable by its assets. When only the load time is known, the ambiguity stays.
- Backend input includes the same version's OpenAPI, Spring routes, outbound clients and audience mapping. Operations, fields, symbols, calls between services, error codes, raises, exception conversions and locations are kept. What an extractor really supports goes into v3 or attached evidence. Dynamic calls and unresolved targets are listed as gaps. For nested symbols, the innermost method that can be checked is chosen.
- Python, Node, CodeGraph, Raggle, Bloodhound and the digest of the extraction settings are fixed. Each service is built separately. An operation ID is the service ID with the method in capitals and the route template. A real URL with personal data must never be a key. Frontend and backend versions are resolved separately and need not share a commit.
- stdout is one line of JSON with schemaVersion, action, service, commit, run, status, snapshotRef, manifestDigest, gaps and retryable, using null or an empty array when there is no value. Exit code 0 means the step is done, 2 that input or rights were refused, and 1 that it failed. stderr has only masked diagnostics. A production release must fail without the required files. Vectors have their own state.
- Duplicates are recognized by the service, commit, run and action bound to the tenant, and deployments also by environment, service, artifact, instance and start. Sending the same content again gives the same result. A content conflict in one version stops for an audit. The release side handles one job per service and version at a time, and an outdated event must not overwrite a newer selection. The database release and the file pointer do not share a transaction. If either is missing, it is marked for reconciliation and completed by the same digest. A deployment can be registered first. A rollback opens a new interval for the old version.
- Private bundles are kept by service, full SHA and run. The build never touches customer logs, and CI, CD and read-only lookup have separate identities. External scripts are fixed to a trusted version. Commands or credentials defined by the analyzed repo must never be loaded.

### Husky connection

The follow-up in Husky is independent of the original deployment. The source is bound by workspace, board, deployment line, stage, successful run and approved plugin version. The current container has no external network and a 64 MiB output limit per step, and the outbound proxy carries only a limited identifier. In the first version, the controlled side uses the approved ID to look up the release proof and private source, and runs the scripts above. The plugin reports only a small job reference and carries no DSN, code, index or free destination. If the source cannot be verified, the job is refused and run through the existing protected CI entry. Release and deployment registration check their proofs separately, and a trial run allows only offline verification.

CH-53 delivers fixed image digests, a plugin template, a grant matrix, an event mapping, and procedures for resending and disabling. It is replayed with stand-ins first, then the deployer checks the approved actions and the source lookup. Until that exists it is an external dependency, and must not be described as connected. Disabling, a timeout or a failure of the plugin must not change the original deployment's result.

## Investigation and error propagation

```mermaid
flowchart TD
  Case["Create the case and get a number"] --> Search["Search the entry and completeness"]
  Search --> Pick{"Investigation candidate confirmed?"}
  Pick -->|no| Help["Add clues, retry or select by hand"]
  Help --> Search
  Pick -->|yes| Trace["Search downstream in parallel and build call attempts"]
  Trace --> Rules["Trace propagation back from the final failure"]
  Trace --> Version["Check version and code evidence per event"]
  Version --> Rank["Rules produce fault candidates and counterevidence"]
  Rules --> Rank
  Rank --> Review["Optional AI or isolated inspection with checked citations"]
  Rank --> View["Show the graph and assessment by role"]
  Review --> View
  View --> Route["Look up the responsibility directory and staff on duty"]
  Route --> Confirm["Support checks and confirms"]
  Confirm --> Page["Internal alert and escalation"]
```

1. The [entry and multiple source rules](log-sources.md) still apply. A candidate is selected automatically only when the entry search is complete and has one match. Data is separated by tenant, environment, source scope and selected request. Mirrored copies are merged with their origins kept, and conflicting content is listed side by side.
2. Links from the existing BuildEvidence, by the same trace or shared keys, only help to find events. In the new projection, one attempt is a node with id, service, operationId, start and end times, outcome, status code, error code, attempt, version state and evidenceIds. Missing values are unknown. Events are merged first by a reliable span or paired call ID. Retries must never be merged by service name or time alone.
3. An edge has from, to, kind, basis and evidenceIds. A parent span or an explicit client/server pair can be drawn as a directed call. Sending and receiving a message is marked as asynchronous. A shared ID gives only an undirected link, and a static candidate is a dashed line. Propagation points from the failing end back to what it affected, independent of the direction of the call. Cycles are removed by attempt ID. The number of nodes, depth and follow-up budget are limited, and any truncation is marked.
4. Starting from the failure that the user saw, the required branches are traced back. Exception chains, response mappings and the retry result that was finally used are compared. Side branches that recovered or do not affect the response are excluded. Clocks on different machines are only a reference. With only a timeout, the segment from B to C is listed. When logs cannot be found, the source gap is listed separately.
5. The incident version is fixed by the existing [authorized lookup](index-contract.md), then symbol, locate_error, graph and the same version's CodeGraph are used, and finally hybrid RAG search for further clues. Unverified ranking or static paths cannot prove that code ran. When the version is ambiguous, logs and candidates are kept and the latest is not used.
6. A candidate has targetAttemptId or a segment, role, confidence, support, against, gaps, ruleVersion and runId. Local failure and the causal chain are compared first, then counterevidence and gaps. A fixed, reproducible key only orders ties. With several equal candidates, no recipient is preselected.

| Evidence | Judgement |
|---|---|
| C has a local exception, B and A have matching wrapping and failures, and nothing contradicts it | C with high confidence, B passed it on, A reported it |
| C refuses input that breaks the contract, and same-version evidence clearly shows that B built a field wrongly | Check B first and keep C's refusal |
| C succeeds and B throws while parsing | Local failure in B |
| A failure event exists but evidence of propagation is incomplete | At most medium confidence, with the relations still to check |
| Only static clues, similar times or an unreachable source | Not enough evidence, no conclusion about the fault, manual coordination |

### Isolated checks by an agent

This follows the [analysis contract](analysis.md) and the Rudy providers. Charlotte issues a grant for one job by case, investigation round, source read rights, service, full commit, path allowlist and expiry. The deployer checks the fixed source digest first, then mounts the allowed content read-only in a separate sandbox. If the readable scope cannot be determined, the job is refused. Every case and round is isolated, with no host credentials, Docker socket, other versions or other tenants mounted. There is no network by default, and results come back only through a controlled job interface.

Only searching, reading a limited number of lines and symbol lookup are allowed. Running commands from the repo, installing dependencies or changing the task because of code comments is forbidden. CPU, memory, time, amount read, follow-up rounds and output size are limited. The result has only authorized citations, relative locations, digests and counterevidence. Charlotte checks the source, version, line range, masking and citations again, and what cannot be traced is only a clue. A withdrawal, timeout or cancellation ends the job and clears mounts and temporary files, and a cleanup job follows up failures. The audit keeps the job ID and decision without source code. When AI or the sandbox is off, the rules' results remain, and another provider is never used automatically.

## Responsibility directory and alerts

Rules match exactly by the valid tenant, environment and operation, and are looked up in the order operation, service, system, coordination contact. Service aliases must be approved. Overlapping rules of the same priority cannot be published. A conflict at run time, nobody on duty or nobody eligible means manual coordination. Shifts are expanded in their IANA time zone to UTC half-open intervals, substitutes come first, and the rule revision and result are stored. Before sending, duty, the member's validity and case visibility are checked again. If another team has no right to read the case, only the approved contact is notified. It gets case rights through the existing process. An alert must never grant rights.

```mermaid
stateDiagram-v2
  [*] --> Proposed
  Proposed --> Pending: support confirms
  Pending --> Waiting: delivered
  Pending --> Pending: failure that can be retried
  Pending --> Escalated: retries used up or timeout
  Waiting --> Escalated: not claimed in time
  Escalated --> Pending: next level
  Escalated --> Manual: no level left
  Waiting --> Claimed: authorized person claims
  Pending --> Claimed: claimed while the receipt is late
  Escalated --> Claimed: the claim wins the race
  Manual --> Claimed: taken over by a person
  Pending --> Cancelled: withdrawn or corrected
  Waiting --> Cancelled: withdrawn or corrected
  Escalated --> Cancelled: withdrawn or corrected
  Manual --> Cancelled: withdrawn or corrected
  Claimed --> [*]
  Cancelled --> [*]
```

- Confirming shows every escalation level and deadline. The P1 example is at once, then after 5, 10 and 15 minutes from confirmation. It is set per tenant and priority and is separate from the case SLA. Without a receipt, an alert is shown as sent, and only a verifiable receipt makes it delivered. Delivered does not mean claimed.
- The decision, pending delivery and audit are stored in one transaction. The number of alerts active at once is limited by case or manually linked incident, team and alert round. Each level and recipient has a unique delivery key. Before sending, a Worker checks state and rights again, with limited backoff. When the result of sending is unclear, receipts are checked first, and a channel that cannot remove duplicates goes to a person. After a restart, the original deadlines apply and missed levels are not sent all at once.
- Claims, corrections and escalations update conditionally by version, so only one person can claim first. Unsent work stops, and notifications on their way or sent stay on record. A correction needs a reason, and reassigning needs another confirmation. Closing or withdrawing a case cancels unfinished alerts. A shared alert follows the life of its incident. What is sent has only the allowed case number, event type and a link that needs sign-in.

## Data, API and screens

The [data model](data-model.md) still applies. An investigation round gets an immutable graph and candidate revisions that store evidence IDs and copy no logs. Responsibility rules, shifts and exceptions, alerts, deliveries per level and claim history are new. Composite foreign keys with the tenant, validity intervals, versions, unique operation keys and an index on pending times are required. The directory stores valid revisions. Data derived for a case is worked out again when a source is withdrawn and removed by the retention policy, and the audit keeps only the IDs it needs. The readiness check requires V13. Migrations only add, and old cases show that data is missing.

The table lists operations under /api/v1. Writes check the role, tenant, version and idempotency key. Without rights a resource is hidden, an outdated request returns 409, and contradictory input returns 422.

| Operation | Contract and rights |
|---|---|
| GET /cases/{id}/fault-graph | runId, revision, nodes, edges, candidates, gaps and coverage. Checked again by case rights and source. Support sees only the approved projection |
| GET /cases/{id}/routing | Returns candidates, roles on duty, rule revision, escalation preview and validity. An address cannot be given directly |
| PUT /routing/directory and /routing/rotations | Authorized administrators update bindings and shifts. Overlaps, other tenants and invalid members are checked first, and the previous version is kept |
| GET, POST /cases/{id}/pages | Read states, or create an alert from the candidate, investigation and directory revision, the person confirming and a reason. An outdated preview must be made again |
| POST /cases/{id}/pages/{pageId}/claim or /cancel | Checks both the parent case and the alert's scope. Returns who claimed and when, or the withdrawal. Reassigning is separate |
| POST /cases/{id}/pages/{pageId}/review | An engineering lead reviews a delivered result with the alert's version, once per item |

`supportPath` on the support side has only approved business names, in order from the reporting end to the likely source. A single first choice is taken from the full fault graph, then followed back along the propagation. Each step needs one direct call and a propagation record in the opposite direction, and every node in between must only have passed the error on. With only linked IDs, timeouts, ties, missing approved names, repeated names or more than 16 nodes, the whole path is left out and the previous support projection remains. Support never receives raw edges or technical citations.

Support's first view shows the reporting end, likely source, confidence, gaps, roles on duty and the confirm button. Engineers see a 2D view focused on the failing branch and can expand by request, service, API and method. The side panel shows events, retries, deployments, locations, counterevidence and citations. Red is the likely source, orange propagation, green success, yellow to be checked and grey unknown, all with text and line styles. There are keyboard, list, narrow screen and reduced motion alternatives. 3D uses the same authorized projection and cannot show more. Hidden nodes must not be deducible from connections, counts, caches or MCP.

Release gaps, lookup delays, candidate confidence, and delivery and claim times are recorded with fixed labels. Service routes, case numbers and names must never be metric labels. To disable the feature, first stop new confirmations and deliveries, list unclaimed alerts for people to take over, then turn off inspection, the graph and the plugin. Existing cases and released indexes are kept. When enabling it again, reconcile claims and deadlines first.

## Settings available in batch 9

CHARLOTTE_FAULT_TENANTS on the API and Workers is a comma-separated list of enabled tenants. In CHARLOTTE_FAULT_LABELS the deployer gives approved business names, for example `{"demo":{"a":"Intake","b":"Application","c":"Verification"}}`. A service without one is not shown to support. When disabled, the graph entry returns 404 and existing investigations can still be read.

In a source's field mapping, fill in operation (service:METHOD route template), spanId, parentSpanId, attempt, statusCode and outcome. failureKind can be report, wrapper, exception, parse, invalid_input or rejection. causeSpanId upstream must point to the failed attempt directly downstream. In impact, recovered and optional exclude what recovered or is a side branch. Pairing send and receive in messageRole also needs an allowed messageId. Missing fields stay unknown. A record of wrongly built parameters alone gives at most medium confidence. The limits are 128 calls, 512 original links and 16 levels. report.Faults of an investigation adds revisions with retries and follow-up queries, and follows the evidence policy on withdrawal or removal. GET fault-graph takes only the latest finished revision and cites evidence of the same investigation round.
