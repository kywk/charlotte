English | [繁體中文](../../architecture/overview.md)

# Charlotte intake and investigation architecture

[Data model and case states](data-model.md) · [API and sequence diagrams](interfaces.md) · [OpenAPI](../../architecture/openapi.yaml) · [Index handoff](index-contract.md) · [Deployment and retention](../guides/operations.md)

The [product specification](../requirements/spec.md) defines behaviour. [AI analysis](analysis.md) gives a first assessment and a suggested reply from authorized evidence. [Fault location and alerts](fault-routing.md) are enabled per tenant and off by default. Fault location works from events and how errors propagate, and does not wait for a model. See [handling one case](workbench.md#from-a-report-to-a-claimed-alert).

```mermaid
flowchart TD
  UI["Workbench for support and engineers · Vue 3"] --> API["Go case API · OpenAPI"]
  Other["External support systems"] --> API
  External["Authorized external agents"] --> MCP["Read-only MCP tools"]
  MCP --> View
  API --> Cases[("PostgreSQL · cases and background jobs")]
  Cases -->|claim pending jobs| Runner["Go Worker"]
  Runner -->|investigation identity and case scope| Logs["Search each source and check completeness"]
  Logs --> A["ELK A"]
  Logs --> B["ELK B … N"]
  A --> Match{"Can the operation be identified?"}
  B --> Match
  Match -->|needs clues| Cases
  Match -->|identified| Events["Event timeline"]
  Events --> Resolve["Incident version and code lookup"]
  Resolve -->|Python client| DS["Raggle deployment history and RAG"]
  Resolve -->|compare version and manifest| CG["CodeGraph and same-version evidence"]
  CI["Service CI · Bloodhound scripts"] --> DS
  CI --> CG
  CD["Service CD · records real deployments"] --> DS
  Events --> Evidence["Case evidence and gaps"]
  Resolve --> Evidence
  Evidence --> Cases
  Evidence --> Fault["Locate likely sources and gaps"]
  Fault --> Route{"One first choice with eligible staff on duty?"}
  Route -->|no| Manual["Manual coordination"]
  Route -->|yes| Preview["Support checks the preview and escalation times"]
  Preview -->|confirm and recheck| Page["Worker delivers an in-app alert"]
  Page -->|not claimed| Escalate["Escalate on time, then hand to a person"]
  Page -->|claimed on duty| Claim["Escalation stops, support follows up in the case"]
  Claim --> Cases
  KB["Approved past cases"] -->|for reference only| Filter["Authorization and masking"]
  Evidence --> Filter
  Filter --> AI["Selected model or agent"]
  AI -->|asks for a follow-up query| Check["Scope, duplicate and quota checks"]
  Check --> Runner
  AI -->|hypotheses| Verify["Recheck revision, candidate, citations and read rights"]
  Verify --> Cases
  API --> View["Summary or technical evidence by the reader's rights"]
  View -->|read| Cases
```

## Case service and workbench

The Go backend handles [cases and incidents](../../adr/0001-cases-and-incidents.md), investigations, permissions and the public API. The Vue 3 [workbench](workbench.md) uses TypeScript and Vite. A case has a number as soon as it is created. Nobody has to wait for ELK, the knowledge base or a model.

Charlotte is a [modular Go monolith](../../adr/0009-postgresql-workers.md). The API and Workers share a domain model and run together or separately. PostgreSQL holds cases and job progress, and several Workers can claim different jobs at once. Sending and recovery keep the original case, revision, operation ID and destination, so an interrupted process does not send work twice.

| Work | What the service offers | What the screen keeps apart |
|---|---|---|
| Report | Takes in a description and clues, and keeps the occurrence time, time zone and intake time | On-screen trace ID, full trace ID, on-screen error code and description |
| Follow-up | View, assign, add clues, record work, reply, close and reopen | Progress of people and of the automatic investigation |
| Linked incidents | Suggests similar reports. Once an engineer confirms, they share an incident and alert. | The shared problem and each case's own reply history |
| Checking | Candidates, investigation revisions, evidence, analysis and gaps | What support can see and what engineers can verify |
| Reply | Staff confirm a suggested reply and record what was said | Preliminary assessment, suggested reply and what was actually replied |

## Interfaces and authorization

| Interface | Direction | What it does |
|---|---|---|
| REST API and OpenAPI | The Vue workbench and external support systems call Charlotte | Intake, clues, assignment, handling, tracking and administration. Every public HTTP operation needs a contract. |
| MCP server | Authorized agents call Charlotte | The first version reads case summaries, candidates, timelines, code evidence and past cases. It uses case permissions and audit, and cannot query ELK or the database directly. |
| A2A client | Charlotte calls external agents, or dispatches through Corgi | Sends approved analysis content and follows the task. Dispatching gives no MCP read rights. |

Enterprise sign-in uses OIDC with OAuth 2.0 authorization. A [trusted LDAPS directory](../guides/ldap.md) and local accounts are also supported. Each tenant manages its own ELK, AI, knowledge sources and case visibility. Every entry point checks rights by identity, tenant, case and operation. Reading across tenants is limited to knowledge and versions that the owner has explicitly shared. For roles see the [specification](../requirements/spec.md).

## Investigation interfaces

| Boundary | Input | Returned |
|---|---|---|
| [Several ELK sites](log-sources.md) | The authorized scope and time window of each source, with a full ID, prefix or error code depending on the clues. Follow-up queries use the selected full ID or approved correlation IDs. | Event source, reference, time, service, identifiers, available version hints, and search completeness per source and overall. |
| Raggle adapter | Reader and purpose, service, environment, event time, and any instance and build identifiers. | Candidate deployed versions, readable snapshots and their digests, symbols, links to error codes, search matches and gaps. |
| Same-version CI evidence | An authorized snapshot, service, commit, snapshot digest and matching build manifest. | Verifiable call relations and source locations. A gap remains when they do not match. |
| [Past cases](../../adr/0007-reviewed-case-knowledge.md) | The scope allowed for sharing, de-identified symptoms and clues. | References to cases confirmed by a person and approved for sharing, with their causes and solutions, kept apart from the facts of this case. |
| AI cause analysis | Masked events and approved code evidence, evidence aliases and available kinds of follow-up query. | Hypotheses with evidence aliases, missing information, suggested checks or a request for a follow-up query. |

Charlotte first checks whether the person may investigate the case. The backend then gathers evidence from each source with a [restricted read-only identity](../../adr/0006-investigation-identity.md), and the audit record keeps both the case number and the original operator. Every follow-up query checks rights, time window and case scope again. A round ends when the query has already been run, the deployer's count or time limit is reached, or there is enough evidence. The source system authorizes again when someone opens a source link. Raw logs and secrets stay with the deployer.

## Versions and search

1. The [service build scripts from Bloodhound](../../adr/0003-versioned-evidence.md) produce a Raggle v3 snapshot, CodeGraph index and manifest from the same Git version. CD separately records the real start and end times, environment, instance and artifact. When CI finished does not tell when a deployment went live.
2. Charlotte looks up the version for each event through Raggle's `resolve_deployment`, for the purpose `incident-analysis`. If versions live at the same time cannot be told apart, or there is no snapshot, candidates and gaps remain. The latest or preview version is never used to fill in.
3. Within the authorized, fixed version, `get` finds stack symbols and `locate_error` follows `raises` relations to where an error is thrown. `graph` and the same version's CodeGraph then check the relations, and hybrid `search` adds operations and code locations that may be related. Static calls are only possible paths. Whether they ran must be checked against events.
4. Before reading the same-version index, the service, commit, manifest and snapshot digest are checked. If the index is missing or does not match, it is not used, and the original events and verified knowledge base results remain.

**What can be located**: with `--incidents`, Bloodhound extracts certain Java throws and conversions. Charlotte locates a throw only through readable `symbol → raises → error_code` relations of the same version. Dynamic code, a missing index or missing read rights leave a gap.

## Background analysis

An administrator chooses the [analysis provider](../../adr/0004-analysis-providers.md). The backend can call an OpenAI-compatible endpoint, dispatch directly over A2A, or first find an agent in a project through Corgi and then dispatch over A2A. [Rudy](https://github.com/kywk/rudy) handles connections, the A2A protocol, and checks of cards and receipts. Charlotte handles authorization, masking, citation checks and job recovery.

All three follow the same [order of evidence and structured analysis contract](analysis.md). Summary, facts, hypotheses, suspected system, scope, supporting and opposing evidence, missing information, suggested checks and the reply for support are separate fields.

Case revisions and analysis results are stored separately. Before sending, Charlotte records the revision, original user, candidate, evidence version and provider. Recovery asks the original provider, and rights, citations and the revision are checked again before a result is used. An outdated result cannot overwrite a newer investigation. The number of follow-up queries and the deadline are shared across revisions and rounds.
