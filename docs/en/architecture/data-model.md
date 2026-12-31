English | [繁體中文](../../architecture/data-model.md)

# Case data model and consistency

Flyway manages PostgreSQL. This page gives the logical model and its constraints. The actual DDL came with each batch. Within a tenant, every identifier and relation carries tenant_id, and foreign keys check the tenant and ID together. A global account is only an identity for sign-in. Membership decides what it can do in each tenant.

```mermaid
erDiagram
  TENANT ||--o{ MEMBERSHIP : grants
  PRINCIPAL ||--o{ MEMBERSHIP : joins
  TENANT ||--o{ CASE_FILE : owns
  CASE_FILE ||--o{ FAULT_PAGE : confirms
  ROUTING_VERSION ||--o{ FAULT_PAGE : authorizes
  FAULT_PAGE ||--o{ FAULT_DISPATCH : escalates
  CASE_FILE ||--|{ CASE_EVENT : records
  CASE_FILE ||--o{ INVESTIGATION : revises
  CASE_FILE ||--o{ ATTACHMENT : holds
  CASE_FILE ||--o{ INCIDENT_CASE : links
  INCIDENT ||--o{ INCIDENT_CASE : groups
  INVESTIGATION ||--o{ SOURCE_QUERY : searches
  LOG_SOURCE ||--o{ SOURCE_QUERY : answers
  INVESTIGATION ||--o{ CANDIDATE : finds
  CANDIDATE ||--o{ EVIDENCE : explains
  INVESTIGATION ||--o{ ANALYSIS : requests
  ANALYSIS ||--o{ CITATION : cites
  EVIDENCE ||--o{ CITATION : supports
  CASE_FILE ||--o{ KNOWLEDGE_REVIEW : proposes
```

## Ownership of writes and constraints

| Module | Main records | Required constraints and queries |
|---|---|---|
| Identity | Tenants, accounts, external issuers and subjects, members, roles, teams, service identities | An external identity is unique by issuer and subject. Member state, permission version and sessions are separate. Never merge automatically by name or email. |
| Intake | Private drafts, cases, case numbers, clues, contact details, priority, application, owner, state, version | The case number is unique in a tenant. Times keep the original input, time zone and UTC. Common indexes cover team, state, deadline, update time and a stable ID. A draft can become a case only once. |
| Handling | Case events, actual replies, deadlines, calendar versions, pauses, history | Event numbers are unique in a case. The person, time, reason and states before and after are kept. A reply has the actual contact time and channel. |
| Incidents | Incidents, repair progress, linked cases | A pair cannot be linked twice. The shared summary has no personal data of other cases. A repair does not close cases in bulk. |
| Investigation | Revisions, snapshots of clues, source settings versions, candidates, basis for the selection, quota and receipts | Case number and revision are unique together. Each case points to one current revision. Changes to notes, assignment or SLA do not invalidate evidence without reason. |
| Logs and evidence | Queries per source, event references, links between systems, version digests, code locations, gaps | The query key includes the tenant, case, revision, source version, time window and a digest of the conditions. Events keep the source, index and document ID. Evidence can cite only its own candidate and version. |
| Analysis | Rounds, provider version, message and external task IDs, results, citations, follow-up requests | Each round records the original operator and the evidence sent. Only citations within the same revision are allowed. Version and read rights are checked again before use. |
| Background jobs | Operation keys, jobs, leases, retry times, pending notifications and receipts | An operation key is unique by tenant, principal and operation scope. Jobs are claimed by state and due time. Notifications are deduplicated by event, recipient and channel. |
| Knowledge and files | Article proposals, approved versions, sharing scope, vectors, attachments, derived text | A vector and its text belong to the same approved version and period. A file has only an opaque storage key. Drafts and cases are authorized separately. |
| Settings and audit | Sites, sources, providers, limits, retention policy, operator, result, audit references | Credentials are stored only as controlled references. Audit has its own read right and keeps the metadata it needs, without original attachments, logs, model input or secrets. |

## Migrations

- **[V5](../../../db/migration/V5__investigations.sql)**: `log_sources` separates settings by tenant and source ID and stores only credential references. `investigations` keeps the version of the member who started it, team and system scope, source versions, query quota and report. A manual selection reuses the entry results already read. New clues inherit only the quota already used. `investigation_queries` records each source's condition digest and result by investigation, job, lease generation and sequence number. Reading a past revision checks the scope again.
- **[V6](../../../db/migration/V6__analyses.sql)**: `analyses` has one row per round, bound to the investigation revision, the version of the member who started it, the provider settings at the time and the message ID. `packet` is the masked content that was sent. `manifest` keeps the evidence ID, kind and digest behind each alias, without the original code locations. The state is written as `unknown` before sending. After that, Charlotte only looks the task up and never sends the same message again. Results keep aliases. On reading, digests are checked under current rights before aliases become evidence again. `investigation_queries` gains a case ID and a unique index that stops repeated follow-up queries in one case. The selected provider is in `case_policies.settings.provider`. Without it, analysis is off.
- **[V7](../../../db/migration/V7__operations.sql)**: adds attachments, knowledge articles and notifications. `attachments` belong to a draft or a case. After expiry or a discarded draft, the file waits for deletion, and `purged_at` is set only once it is deleted. `recognitions` work like analysis rounds and are written as `unknown` before sending. `articles` are stored apart from the source case, and the database forbids keeping vectors once an article is no longer approved. `embedding_ref` records the model and dimensions, and vectors of different models are not compared. `notifications` are deduplicated by event key and recipient. `deliveries` and `delivery_attempts` record each attempt per channel. Intake and reopening events keep the working calendar of that time, so that statistics can recalculate earlier deadlines.
- **[V8](../../../db/migration/V8__release.sql)**: adds `preferences`, one row per tenant member, with the theme, list columns and saved filters but no free text searches. `jobs.traceparent` keeps the W3C trace context from when a job was queued, which has only random identifiers. For the trade-offs see [ADR 0011](../../adr/0011-release-preferences-and-telemetry.md).
- **[V9](../../../db/migration/V9__upkeep.sql)**: adds an index to `operation_keys` on the identifiers inside receipts. Expiry cleanup uses it to find receipts that mention an item without scanning every text.
- **[V10](../../../db/migration/V10__pending_uploads.sql)**: adds `pending_uploads`. A row is committed before an attachment file is written, and removed once the attachment is stored or the file deleted. After an interruption it stays, so that cleanup can find the orphaned file.
- **[V11](../../../db/migration/V11__routing.sql)**: rules and shifts write new versions and share one revision per tenant.
- **[V12](../../../db/migration/V12__fault_pages.sql)**: links alerts, directory revisions and jobs. A case or shared incident has at most one open alert per team. Deleting a case also deletes its alerts and deliveries.
- **[V13](../../../db/migration/V13__page_reviews.sql)**: keeps the lead's review, time and identity. The value is null until reviewed.

Since batch 4, `deployment` and `location` are produced under current rights when an engineer reads a finished revision, and `relatedIds` points to that revision's events. The original log references are kept. Code evidence, whose rights can change, is not written to the report.

## Workflow

```mermaid
stateDiagram-v2
  [*] --> New : create
  New --> Queued : assign
  New --> Working : support handles it
  Queued --> Working : claim
  Working --> Queued : reassign
  Working --> Waiting : ask for clues
  Waiting --> Working : clues added
  Working --> PendingReply : submit the result
  PendingReply --> Working : send back for checking
  PendingReply --> Resolved : confirm the solution and record contact
  Resolved --> Closed : close by hand
  Closed --> Working : reopen with a reason
```

A tenant can set which transitions are enabled and the roles and reasons they need. Clues can be added from intake on, and a case waiting for clues can go straight to needing information. The progress of an investigation never closes a case. Support can handle a case or reassign it. After engineering submits a result, it goes back to support, and closing needs a recorded contact from this round. Reopening keeps the history, and a new round cannot use an old reply to close.

- **Two versions**: a case's version prevents claims or edits at the same time from overwriting each other. An investigation's revision increases with valid clues, candidates or a change of source scope, and past revisions stay readable. Retrying the same query adds no case.
- **Atomic intake**: one transaction writes the operation key, case, first event, deadlines and the jobs needed. If it fails, no work is sent out. The same key with the same content returns the original result, and with different content it is refused. External calls never hold a database transaction.
- **Claiming and recovery**: a Worker locks runnable jobs in a short transaction and skips locked rows. The lease generation stops an expired holder from writing back. External tasks that were accepted are followed under the original identity. If it is unclear whether something was sent, acceptance is checked first. If it cannot be sent again safely, it is marked as unconfirmed. A follow-up query reserves quota before storing its receipt, so parallel work cannot overspend.
- **Notifications**: the event and pending notification are stored in one transaction, and the recipient's rights are checked again on delivery. External delivery may repeat, and the event ID lets the receiver remove duplicates. Temporary errors back off and retry. Beyond the limit, a person can see and retry them. Only a person confirms a reply, and a notification is not a reply.
- **Deadlines**: both are calculated from the intake time, priority and calendar version. The first reply by a person stops the first clock, and resolving stops the handling clock. Waiting for clues can pause each clock within working hours, by policy. Reassigning does not reset them, and reopening starts another handling interval. A missed deadline does not disappear after a change of owner or settings.
- **Statistics**: filtered by tenant and readable scope. Reports are counted by case number and faults by incident ID. The rate for a deadline divides cases finished in time by applicable cases that are due or finished within the period. Cases not due, without a setting, or reopened are listed separately. Handling time leaves out applicable pauses, and the details can be looked up.
