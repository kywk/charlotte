English | [繁體中文](../../architecture/analysis.md)

# Evidence and AI analysis contract

All three [analysis providers](../../adr/0004-analysis-providers.md) share the input and output rules below. AgentResponse in [OpenAPI](../../architecture/openapi.yaml) defines the final Analysis and the Followup request. A response is one or the other.

## Fix the version that was running

Charlotte first identifies the operation from [approved log sources](log-sources.md), then resolves the deployment for each event by its time, environment, service, instance and artifact. A request across services may pass through different versions, so one version cannot be used for the whole trace.

| Order | Data used | Question it can answer |
|---|---|---|
| 1. Exact lookup | Error codes, classes, methods, APIs, stack locations and their sources in the same-version snapshot | Which code locations throw this error? Where does the stack point? |
| 2. CodeGraph | Same-version symbols and call relations, after comparing the build manifest | Which other callers, downstream services and branches are worth checking? |
| 3. Hybrid RAG search | Literal and semantic matches within authorized versions, with approved [past cases](../../adr/0007-reviewed-case-knowledge.md) listed separately | Which business logic may be related? Which verifiable solutions were used before? |

Without a snapshot from the time of the incident, the case's events can still be analyzed and the gap is marked. The latest version never fills in. Past cases or static paths alone are not evidence that this operation did something.

## What each round sends

The backend keeps the tenant, original operator, case, investigation revision, candidate, round, list of authorized evidence, source versions and destination. The model gets only what this round allows: symptoms, order in time, masked event summaries, service aliases, available code location aliases, known gaps, past references and the kinds of follow-up query it may ask for.

The content is an AnalysisPacket. Service and version aliases are valid only in this round. The example below goes with the assessment further down.

```json
{
  "symptoms": "The screen showed an error after the application was sent",
  "events": [
    {"id":"E1","serviceAlias":"A","offsetMs":0,"outcome":"error","summary":"The entry reported a failure"},
    {"id":"E2","serviceAlias":"B","offsetMs":-30,"outcome":"timeout","summary":"Timed out waiting for the downstream response"},
    {"id":"E3","serviceAlias":"B","offsetMs":3000,"outcome":"ok","summary":"A later retry succeeded"}
  ],
  "locations": [],
  "gaps": ["Downstream logs are not available yet"],
  "allowedLookups": ["correlation", "service"]
}
```

Trace IDs, reference numbers and contact details in the symptoms are masked first, and services are replaced by aliases. `allowedLookups` lists only kinds that can produce a new query now and still have quota. Version lookup already includes symbols and call relations, so those two are not offered separately.

A request for a follow-up query must name existing evidence aliases and the question to test. Charlotte uses the aliases to find the IDs and services that the site allows, checks rights again and checks the query budget. A model cannot choose an index, query syntax, path or credential.

## Structured result

A case can have several hypotheses, ordered by how well the evidence supports them. Each lists its supporting and opposing evidence separately. Confidence has four levels, 高 (high), 中 (medium), 低 (low) and 證據不足 (not enough evidence), with the reason for the choice. The contract uses the Chinese values, and the interface translates them. When there is not enough for a hypothesis that can cite evidence, hypotheses may be empty and the missing information is listed. `questions` is optional and holds only questions that the caller can answer. After checking, they appear in the preliminary assessment for support. Technical gaps go in `gaps`, for engineers only.

The model is asked to put first in `nextSteps` what support should ask the person on duty to check and report. A support assessment has `aiAssisted: true` only when it uses an analysis whose citations were checked again. The contact note can use this suggestion, while the call path comes separately from the [fault graph](fault-routing.md). The responsibility directory and on-duty eligibility decide who is alerted. Model text cannot change the recipient.

In the synthetic case below, the entry operation is confirmed. Event E1 is the failed send, E2 a timeout waiting for downstream, and E3 a later successful retry of the same operation. The successful retry weakens the idea of a lasting outage, but whether the first request completed still has to be checked. The search of the downstream log source itself also timed out.

```json
{
  "summary": "The user saw an error when sending an application.",
  "facts": [
    {"statement": "The entry reported a failure, and the caller timed out waiting for downstream.", "evidenceIds": ["E1", "E2"]},
    {"statement": "A later retry of the same operation got a successful response.", "evidenceIds": ["E3"]}
  ],
  "hypotheses": [
    {
      "cause": "The response time of the downstream service may be unstable.",
      "suspectedSystem": "Downstream of B",
      "confidence": "低",
      "basis": "Only the caller's waiting time was found, so network delay and slow processing cannot be told apart.",
      "support": ["E2"],
      "against": ["E3"],
      "counterpoint": "The retry succeeded, and there is no evidence of a lasting outage."
    }
  ],
  "impact": {"statement": "Only this operation is confirmed to have shown an error.", "evidenceIds": ["E1"]},
  "gaps": ["The log search downstream of B timed out. The result of the first request is still to be checked."],
  "nextSteps": ["Check when the service downstream of B received and finished the request, and the actual state of the application."],
  "suggestedReply": "We found that the connection timed out when you sent the application, and we are checking the result. To avoid sending it twice, please keep your case number for now."
}
```

## Request states and quota for follow-up queries

| State | Meaning | What happens next |
|---|---|---|
| pending | Not sent yet | Rights are checked again, then it is sent once |
| unknown | May have been accepted, no confirmation | Through Corgi, it is looked up by message ID. A direct agent can be asked only by task ID. Without one, it stays to be checked after the deadline. An OpenAI-compatible endpoint cannot be asked, so the round ends. None is sent again. |
| running | The other side confirmed that it is working | The original task is followed, and marked as failed on timeout |
| completed / failed / cancelled | This round has ended | The timeline and gaps are kept. A failure is not passed to another provider. |

The case shares its number of follow-up rounds and queries, and neither a new revision nor another provider resets them. Quota is taken before a query is sent and is not returned if the Worker is interrupted. Requests that repeat, cross cases or exceed the quota are not sent. The round after a follow-up query uses the provider set at that time, while rounds already sent keep theirs. The same revision cannot be retried during lookup or analysis. Adding clues starts another revision, and old answers are no longer used.

## Checking and showing the result

1. The backend checks the request record, case revision, selected candidate, original provider and evidence versions. Evidence from another case, an outdated revision or an alias that was never provided cannot support a conclusion.
2. Each citation must still be readable, and known facts must be found in the original investigation. A model cannot rewrite events, versions, the case status or confirmed causes.
3. Support gets a visible summary and a reply to confirm. Engineers get authorized hypotheses and citations. A draft must not be sent out before it is confirmed. If a check fails, the timeline and gaps remain.

## Isolated inspection and citations in the graph

With fault location and an analysis provider enabled, a Worker also reads the deployer's CHARLOTTE_INSPECTIONS JSON array. Each entry is limited to a Tenant, Case, Run, Actor, Round, Service, full Commit, snapshot Digest, read-only Root, relative File, the file's SHA256, Line and an Expires time (RFC3339). Nothing is authorized by default. Only locations of the current round that Raggle and CodeGraph have confirmed are inspected. Search ranking never becomes a citation. Each round inspects at most one location and checks investigation rights before and after. The result follows the original citation and withdrawal rules and cannot rewrite how errors are judged to propagate.

The [inspector](../../../internal/analysis/inspection.go) uses a preloaded Python image with a fixed digest and the Docker CLI. Enable it only in a separate, controlled environment, and never mount the host's Docker socket into the application or the inspection container. A single line is sent on standard input. There are no mounts, network, logs, writable root or custom commands. Limits are a 1 MiB file, a 4096-byte line, 3 seconds, 64 MiB and half a core. It recognizes only the syntax of throwing a Java exception, and the main process verifies the result on its own. Cleanup relies on --rm and, after a failure, removal by a fixed name. Look for leftovers by the job ID in the log line "inspection cleanup check required". To disable it, remove the setting and restart the Worker.
