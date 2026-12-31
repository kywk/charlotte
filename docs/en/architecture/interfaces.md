English | [繁體中文](../../architecture/interfaces.md)

# API and integration guide

[OpenAPI 3.1](../../architecture/openapi.yaml) defines the REST methods, requests, responses and shared errors. Every path is under `/api/v1`. The screens and the server use the same contract, and the frontend keeps no case states of its own.

## Implemented operations

| Entry | Behaviour |
|---|---|
| `POST /auth/login`, `POST /auth/logout` | Local sign-in needs tenant, username and password. Sign-in and every write with a cookie carry `X-Charlotte-CSRF: 1`, or return 403. Sign-out invalidates the session or Bearer in use. |
| `POST /auth/ldap` | Uses the same Login and Session as local sign-in and needs the CSRF header. [LDAP provisioning](../guides/ldap.md) maps the directory URL and account to an existing principal. |
| `GET /auth/oidc/start`, `GET /auth/oidc/callback` | tenant selects a configured tenant. After enterprise sign-in, the browser returns to Vue's `/auth/callback`. The frontend calls the API with code and state, then clears them from the address. The one-time flow is tied to the original browser and lasts five minutes. |
| `GET /me` | Returns userId, tenantId, roles, teamIds and permissions. A cookie session lasts eight hours. Integrations use an opaque Bearer issued by the deployer, and rights are what the current roles and the token's scopes have in common. |
| `GET /teams`, `GET /systems` | Support, engineers and their leads have `cases:read` and get their own teams and the systems those teams can see. Cases also check team and system. |
| `GET /members`, `GET /members/{id}`, `POST /members`, `PATCH /members/{id}` | Needs `members:manage`. An administrator can add identities from the tenant's directory, change roles and teams, or disable members. Writes carry an operation key, and updates also If-Match. A successful update revokes the member's old credentials. |
| `POST /intake/parse`, `/drafts` | Parses a message for confirmation. Drafts can be created, read, replaced as a whole and discarded, only by their author. |
| `/cases`, `/cases/summary`, `/cases/{id}` | Create, list and read cases. Search by case number, summary, external number, team and owner within the role's scope, system, priority, status, progress and intake period. due filters by first, resolution or overdue (either one). view lists work with mine, unclaimed, urgent, soon, overdue or reply, together with other conditions. summary returns the total and each category's count for the same conditions and ignores view. |
| `/cases/{id}/actions`, `/cases/{id}/replies`, `/cases/batch-assign` | Follow allowedActions. A reply also records the actual time, channel and confirmation by a person. Bulk assignment by a lead reports each result by its version. |
| `/cases/{id}/investigations`, `/cases/{id}/investigations/{runId}` | Add clues, confirm a candidate and read past revisions. Answers to follow-up questions use `clues.callerAnswer` and keep the original error message. A full trace ID can be searched directly. A prefix or error code needs the occurrence time. candidateId needs the current previousRunId and a reason, and cannot be combined with new clues. |
| `POST /cases/{id}/investigations/{runId}/retry` | Engineers send a reason and optional sourceIds. Without them, every missing source is searched again. Returns 202 and keeps the revision and quota. |
| `GET /cases/{id}/similar` | count is the number of other visible, unresolved cases with the same system and error code in the last 15 minutes. impacts lists unrepaired incidents linked to this case or similar ones, with the visible scope. |
| `GET /cases/{id}/fault-graph` | Returns fault candidates and confidence by role. Engineers can check authorized nodes and how errors propagate. |
| `POST /cases/{id}/repair-checks` | A new trace ID and retest time start a new revision of the same case. Returns 202. Read repair.status of the latest investigation. |
| `POST /cases/{id}/analysis-feedback` | Records the system, cause and a person's judgement against the original investigation ID and analysis round. Returns 200. Both operations need the case version, an operation key, and rights to read and write the case and to see evidence. |
| `GET /cases/{id}/routing` | Previews the team on duty, roles, validity and escalation times. When manual is true, a person coordinates. |
| `GET /routing/directory`, `PUT /routing/directory`, `PUT /routing/rotations` | Manage responsibility rules and shifts, which share one directory revision. |
| `GET /cases/{id}/pages`, `POST /cases/{id}/pages` | Read alerts, or let support confirm an in-app alert with the preview token, reason and case version. `incidentId` is required when an unrepaired link exists. Nothing is sent again while an alert for the same incident and team is pending or claimed. |
| `POST /cases/{id}/pages/{pageId}/claim`, `cancel`, `review` | Claim, withdraw or review an alert, using the alert's version. See the [rules](../guides/operations.md#on-call-alerts). |
| `/log-sources`, `/log-sources/{id}`, `POST /log-sources/{id}/test` | With `sources:manage`, an administrator adds, reads, PATCHes and disables [authorized sources](../guides/operations.md). The connection test carries only an operation key and the authorization headers it needs, and returns ok, message and elapsedMs. |
| `/incidents`, `/incidents/{id}`, `/cases/{id}/incident-suggestions` | Read team incidents and suggested links. status active lists every unrepaired incident. Engineering roles can create and update incidents, and confirm or remove links through the cases subresource. Changing to fixed notifies the owners of linked cases. |
| `GET /settings`, `PATCH /settings` | Administrators and support leads can read and write calendar, transitions and the search limits windowsMinutes, maxCalls, maxRounds and totalSeconds. The analysis provider is only for `members:manage`. null disables it, and a value that the deployer has not approved returns 422. Transition rules can tighten the roles and reasons for certain source and target states. remindMinutes is how long before a deadline to remind. Notification destinations, recognition, vector models and retention days are also only for `members:manage` and must be within the range in `approved`. |
| `POST /attachments`, `GET /attachments/{id}`, `/attachments/{id}/content` | Upload by multipart to your own draft or a case you can write, with either draftId or caseId. Rights, scan status and the content digest are checked again before a download. |
| `POST /attachments/{id}/recognitions`, `GET /jobs/{id}` | Send for recognition and read the result. External services need `allowExternal: true`. Clues in the result are never written to the case automatically. |
| `/knowledge`, `/knowledge/{id}`, `/knowledge/{id}/reviews` | Propose from a resolved or closed case. Someone else with `knowledge:review` approves, rejects or withdraws it. With q and no status, only approved articles are searched. |
| `/notifications`, `/notifications/summary`, `/notifications/{id}/read` | Read your in-app notifications and mark them as read. summary returns only the unread count of the latest 200 and the newest ID, for regular updates. A notification disappears once you can no longer read the case. |
| `/deliveries`, `/deliveries/{id}/retry` | With `members:manage`, see deliveries and each attempt per channel, and retry failed ones. |
| `/metrics`, `/metrics/cases` | With `metrics:read`, read statistics and details by intake time. Both use the same calculation and list only periods that have cases. |
| `GET /audit` | With `audit:read`, read operations by time and resource. |

Cases need `cases:read`, and writes also `cases:write`. The team scope comes from the signed-in identity. Intake chooses the first of your teams that can handle the system, in ID order, or your first team when no system is given. ownerId is a principal ID. Actions and new clues on a case use the current ETag as If-Match. When you send the same write again, keep the content, path, version and operation key. After changing the content or version, use a new key.

Investigation details give candidates and completeness per stage by role. Engineers also need `evidence:read` to see each source's status, time window, event origins and links, and write access to retry. Adding clues during a search returns 409, and a used-up quota returns 429. When a source version or the case scope changes, old evidence and assessments are hidden, and confirming or retrying returns 409. Starting another revision with previousRunId and reason searches again within the current scope.

Lists return 50 per page by default and at most 200. A cursor is tied to the resource, tenant, member and rights and uses a key held in the process. If you get `invalid_cursor` after an API restart or a change of instance, start from the first page.

### Limits on attachments and knowledge

- attachmentIds at intake must come with draftId. Draft attachments not listed are removed. `DELETE /attachments/{id}` deletes one, only for its uploader or a lead. A closed case returns 409 `case_closed`. The file cannot be read from that moment, and the hourly cleanup removes it.
- When several services of one kind are approved, providerId is required, or the call returns 422 `provider_required`. The choices are in `providers` of `GET /attachments/{id}/recognitions`.
- `GET /attachments/{id}/recognitions` lists the latest 20, newest first, and the approved services. `GET /jobs/{id}` reads one result.
- After an article is withdrawn, sending the original proposal or approval again returns 404.
- When events from before a reopening have no calendar snapshot, statistics use the case's current calendar.

### Engineering evidence

On `GET /cases/{id}/investigations/{runId}`, members with `evidence:read` get version lookups for a finished revision with a selected candidate. `relatedIds` of each `evidence` item points back to an event, and `at` is the event time. `deployment` lists the commit, instance, artifact, release label and interval. `ambiguous_version` and `snapshot_not_ready` list only candidate deployments. `location` has the snapshot reference, digest, file name, line and symbol. If something could not be looked up, see `gaps`. The support view leaves out technical evidence and lookup gaps.

## One intake

The request below uses a trusted identity and an `Idempotency-Key` created for this intake. A case can be created from a description even when little is known. With only a full trace ID, site settings limit the search range. A prefix or error code without a time asks for clues first. A full ID and prefix given together must agree.

```json
{
  "systemId": "demo-portal",
  "description": "An error appeared when sending the application",
  "priority": "P2",
  "clues": {
    "tracePrefix": "ab12cd",
    "errorCode": "E-17",
    "occurredAt": "2026-12-23T14:03:00+08:00",
    "timeZone": "Asia/Taipei"
  }
}
```

`POST /cases` returns 201 and an ETag. The content is only what is visible at intake. Follow the progress with the case's runId. `nextStep` is a [system sentence](#shared-rules), so it is in Chinese and comes with a code for other languages.

```json
{
  "record": {
    "id": "case-42", "number": "CS-1042", "version": 1,
    "summary": "An error appeared when sending the application", "priority": "P2",
    "status": "new", "progress": "searching", "runId": "run-1",
    "receivedAt": "2026-12-23T06:05:00Z", "updatedAt": "2026-12-23T06:05:00Z"
  },
  "events": [{"at": "2026-12-23T06:05:00Z", "action": "received"}],
  "nextStep": "正在查詢獲准的日誌來源。", "nextStepCode": "next_searching",
  "allowedActions": ["assign", "start"]
}
```

```mermaid
sequenceDiagram
  actor C as Support
  participant W as Workbench
  participant A as Go API
  participant D as PostgreSQL
  participant B as Worker
  participant E as Approved ELK
  C->>W: Confirm clues
  W->>A: Create with an operation key
  A->>D: Store case, history and job in one transaction
  D-->>A: Committed
  A-->>W: 201 with case number, version and investigation ID
  B->>D: Claim a lease
  B->>E: Search possible entries in parallel
  E-->>B: Results and completeness per source
  B->>D: Store candidates and gaps
  W->>A: Read the case's progress
  A-->>W: Candidates by current rights
  alt Ambiguous
    C->>W: Add clues or confirm a candidate
    W->>A: Send the original revision, clues and version
    A->>D: New investigation revision
  else Confirmed
    B->>B: Trace downstream, look up versions and analyze
  end
```

## Shared rules

- **Identity**: enterprise OIDC, LDAP or enabled local sign-in creates a session. Browsers use a secure cookie with cross-site request protection, and integrations use an OAuth 2.0 Bearer. The tenant comes from the verified identity and a valid membership and cannot be changed in the body. The sign-in callback checks state, nonce and PKCE. Rights are checked again after a suspension, withdrawal or sign-out.
- **Resending**: writes marked in the contract use an operation key that is unique per intent. Rights are checked first, then the original key and content, and only then the version of a new operation. The same request returns the original case number or job ID under current rights. The same key with different content returns 409. While the first is still running, the call may return 409. Ask again with the same key.
- **Versions**: methods that need If-Match take the ETag from your read, for example `"3"`. Adding clues, confirming and retrying use the case's ETag. Incidents and settings use their own. Bulk assignment carries a version per case and reports each result. A failed item must not harm the successful ones.
- **Jobs**: 202 means accepted. Follow the returned ID. Adding clues creates a new revision. Choosing a candidate needs previousRunId and checks that it belongs to the case. Only authorized sources that are still missing are retried. Progress can appear before the model's result. When a result is outdated, visible records stay.
- **Lists**: use an opaque cursor and a stable order. A cursor is tied to the tenant and filters. Tenant and resource rights are applied before counting, ranking and paging. Search conditions, logs and monitoring must mask trace IDs and personal data. Statistics must be reproducible from the details.
- **Errors**: a Problem response has status, code, title and requestId. 400 format, 401 not signed in, 403 not allowed, 404 missing or not visible to you, 409 resend or state conflict, 412 outdated version, 422 invalid clue or candidate, 429 search limit, 503 temporarily unavailable. After acceptance, a partial failure across sources appears in the investigation content.
- **System sentences**: sentences that the server writes have the Chinese original plus `xxxCode` and optional `xxxParams`. Lists use `xxxCodes` in the same order, with an empty string for items without a code. User input, AI output, logs and old data have none. Programs decide by the code and never compare the Chinese text.
- **Files**: an upload must point to either a draft or a case that you can write now. Real format, size and scan status are checked first, and files that have not passed cannot be accessed. Without valid authentication or rights, downloading, recognition and sending out are refused. Downloads use an attachment response.
- **Administration**: people can choose only services and credential references that the backend has approved. Site limits apply to every destination. Neither connection tests nor administrative rights give access to case content. Settings updates check status transitions, deadlines, allowed sources, required provider fields and limits.

## Personal preferences

`GET` and `PUT /api/v1/me/preferences` read and write the current member's theme, list columns and saved filters in the current tenant. The address has no member ID. Any valid member, including an administrator without case rights, reaches only their own. `theme` is still required. The workbench now keeps its theme in the browser and sends back the original value.

- **Version**: without a save, defaults with version 0 are returned. `PUT` replaces everything and carries `If-Match` and `Idempotency-Key`.
- **Columns**: `number` (case number) and `summary` cannot be hidden.
- **Filters**: up to 20, with names of 1 to 50 characters. Only system, team, owner, priority, both kinds of progress, overdue conditions and the intake range are accepted. The range is stored as absolute times and does not move with the date. The free text search `q` may contain a case number or trace ID and returns 422.
- **Receipts**: an operation receipt says only that preferences were saved, without filter names or content. Sending it again returns the current preferences. Receipts older than a day are removed on the next save.

## Agent interfaces

| Direction | What is offered | Limits and results |
|---|---|---|
| Inbound MCP | `case_summary`, `case_candidates`, `case_timeline`, `source_evidence`, `search_cases_knowledge` | Checks the principal, tenant, purpose and expiry. Case tools take caseId, investigation tools also runId, and evidence also evidenceId. Past cases come only from the approved sharing scope. Output follows the same data projection as REST. |
| Outbound direct LLM | OpenAI-compatible Chat Completions | The backend sends masked evidence and checks the answer against AgentResponse. |
| Outbound A2A | Dispatch to an external agent, or after discovery through Corgi | The backend stores messageId and the destination, then task.id, follows the task to its final state and reads the structured answer from the artifact. Results through Corgi must pass the check of the execution receipt. If acceptance cannot be determined, the task stays unconfirmed. |

### Read-only MCP

`POST /mcp` uses Streamable HTTP of [MCP 2026-07-28](https://modelcontextprotocol.io/specification/2026-07-28). Each request stands alone and returns a single JSON, without sessions or SSE. Each request carries `MCP-Protocol-Version`, `Mcp-Method` and the required `_meta`. Tool calls also carry `Mcp-Name`. Headers must agree with the body. Clients of 2025-11-25 and 2025-06-18 that still use `initialize` can connect too.

| Tool | Parameters | Further scope | Content |
|---|---|---|---|
| `case_summary` | caseId | `cases:read` | The case's current state, history, linked incidents and next step. No contact details. |
| `case_candidates` | caseId, runId | `cases:read` | Candidates, the selected operation and completeness. Does not trigger a version lookup. |
| `case_timeline` | caseId, runId | `cases:read`, `evidence:read` | Evidence in time order, source status and gaps. No AI assessment, so it works with AI turned off. |
| `source_evidence` | caseId, runId, evidenceId | `cases:read`, `evidence:read` | One event, link, deployment or code location from the timeline. |
| `search_cases_knowledge` | query, up to 200 characters | `cases:read` | Up to 10 approved, readable past cases. They only suggest where to look. When nothing is found, an empty list and an explanation are returned. |

- **Authorization**: only Bearer is accepted, and cookies are ignored. The token needs `mcp:read`, which stands for the purpose, and the member needs a case role. Each tool runs the matching REST GET inside the process and checks expiry, member, teams and source scope each time. `tools/list` lists only the tools available now.
- **Refusal**: invalid credentials return 401 and a missing scope 403, both decided before any case is read. IDs from another tenant, out of scope or nonexistent all return the same `not_found` tool error. Wrong or extra parameters return `invalid_arguments`.
- **Audit**: each tool call with a verified identity is written to audit_events. The action is `mcp:` plus the tool name, with the result and the IDs of resources read. Parameters and responses are not recorded. If the audit record cannot be written, the call returns 503 and no data.

MCP has no tools for writing, free log queries or reading credentials. Neither direct delegation nor delegation through Corgi implies MCP rights. For AI requests, follow-up queries and checks see the [analysis contract](analysis.md).
