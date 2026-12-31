English | [繁體中文](../../architecture/log-sources.md)

# Searching several ELK sites for one case

Every case can be traced across several ELK sites within the authorized scope. Charlotte [judges the completeness of the entry and downstream searches separately](../../adr/0008-multi-source-investigation.md) and keeps each source's origin and gaps. All cases here are synthetic, and the examples use the Coverage fields of [OpenAPI](../../architecture/openapi.yaml).

## Only one match: can the analysis start?

Support reports 14:03 and the on-screen trace ID `ab12cd`. The system has three possible entries that write to three ELK sites. A and B both receive events of request 1. The time window is 13:58 to 14:08.

| Source | First search | What happens next | Mistake to avoid |
|---|---|---|---|
| A | Matches request 1, event `e1` | The original match is kept | Finding only one request in one site does not rule out other candidates. |
| B | Matches request 1, with an event also called `e1` | Two services have one event each | The same event number does not mean the same event. |
| C | Times out | A retry finds request 2 with the same first six characters | Selecting request 1 and writing a reply first could blame the wrong operation. |

At first the screen says that one candidate was found and some logs are still to be searched. Once C is back, it shows two candidates and suggests asking for the last two characters or an on-screen reference. If C later has only events of request 1, each source's identification rules and completeness still have to be checked.

## Source settings and search rules

Each tenant can add several ELK sites. Each can be enabled, disabled and tested on its own, with its endpoint, authentication and credential reference, indexes or aliases, time zone, field mapping, timeout and row limit. One ELK site can serve several applications. Fields are normalized by each site's settings, and the original time and origin are kept.

1. **Choose sources.** The settings define many-to-many relations between applications, environments, services and readable log sources. After support selects the system, the server decides what to search by the case's authorization. When there is no single known entry, every approved possible entry is searched in parallel.
2. **Distribute the work.** Each source due in this round is searched with limited concurrency, recording its time window, duration, matches, truncation and errors. Each site has its own timeout and row limit, and the case has a total quota. Follow-up queries have the same scope and quota.
3. **Identify requests.** A prefix only finds candidates. Sources that share trace rules can be linked by the full trace ID. If a platform reissues IDs, approved correlation fields and event references are followed. When only the time or error message is similar, the result is a candidate, and different traces stay separate.
4. **Identify events.** The source, index and document ID keep the origin. A mirrored copy is shown as one event only when a trusted shared event ID and the content agree. Every origin can still be looked up. When the event ID is the same but the content differs, both are kept and the conflict is shown.
5. **Handle incomplete results.** Only when every source due in this round is complete and not truncated may no match widen the time window, or a single match be selected automatically. If any source times out, fails, is truncated or does not support the search, the results are kept and the gap is marked. A retry fills only what is missing, after checking read rights, source settings and the case revision again. If the scope has changed, the search starts afresh, so old and new results are not mixed.

### Optional event summary

- `outcome` can be mapped from result text or an HTTP status code. Success, 2xx and 3xx become `ok`. Failure, 4xx and 5xx become `error`. Timeouts, 408 and 504 become `timeout`. Anything unrecognized becomes `unknown`. Without a mapping but with an error code, it becomes `error`.
- `message` is masked for personal data, credentials and known identifiers when it is read, and only the first 300 characters are kept as the event summary. Without a message, the summary is a generic "log event" text.

Neither field takes part in searches or links between sources. Map them separately.

## Finding candidates and tracing downstream

If the entry service has an ELK site to itself, candidates can be looked for there first. If the first six characters may come from several entries, all of them are due in this round. After one is selected, the full trace ID, correlation IDs in events and call relations of the same version point to the next services to search. Static relations only choose where to look. They cannot prove that a request actually called a downstream service.

Completeness is recorded for each stage. For example, the operation is known but the source platform cannot be searched for now. A limited first assessment is then possible from the events at hand, with a clear statement that the source platform is still to be checked. A failed downstream search must never be read as a fault of that platform.

### What links requests when the trace ID changes

| Available clue | Synthetic example | How it is checked |
|---|---|---|
| Trace ID, span ID and parent span ID | The entry and outbound call of one request | Check where the IDs are valid and the parent and child events. |
| Correlation ID, request ID or transaction ID | Upstream logs the request number it sent. Downstream logs the number it received and issues a new trace ID. | Connect both ends by the site's approved field mapping and time window. |
| Message ID | The sender and consumer use different trace IDs | Keep the send and receive events. With repeated delivery, keep each processing. |
| Approved business fields | The same business reference was sent twice | The reference narrows the search. If the two operations cannot be told apart, both stay candidates. |

Each cross-system link keeps the events at both ends, the correlation field, the basis and any ambiguity that could not be ruled out. A follow-up query first narrows the target services to what the case can read, then searches with the ID obtained. A reissued ID must never bring an unauthorized source into the investigation.

## Screen and API example

| Reader | What appears when a search is incomplete |
|---|---|
| Support | Visible candidates, whether one can be selected automatically, questions to ask, and that some logs were not fully searched. |
| Authorized engineer | Each source's status and time window, event origins, truncation, what can be retried, and the basis for ranking or linking. |
| Administrator | Source settings, scope, field mapping and connection checks. Only a reference to the credential is kept. |

This is the engineer's view of the first round. Completeness is returned separately from the number of candidates, so that a screen does not decide by the count whether an analysis can start.

```json
{
  "phase": "candidate_search",
  "coverage": "partial",
  "candidateCount": 1,
  "canAutoSelect": false,
  "sources": [
    {"sourceId": "demo-a", "status": "complete", "hits": 1},
    {"sourceId": "demo-b", "status": "complete", "hits": 1},
    {"sourceId": "demo-c", "status": "timeout", "hits": null}
  ]
}
```

## Implementation in batch 3

The [Worker](../../../internal/jobs/investigation.go) checks identity, team, revision, lease and source version before sending a query and when writing results. No database transaction is held during external searches. The [search engine](../../../internal/investigation/engine.go) searches at most four sources at a time, first the entry, then downstream in the same environment. A full trace ID without a time uses the intake time and the widest window. Without an authorized entry, completeness is unknown.

The [event graph](../../../internal/investigation/graph.go) uses only log links that can be traced back. Entries are grouped by environment, shared scope and full trace ID. Without a trace ID, each document stays separate. Links between sites need fields approved on both sides. Since batch 4, `instance`, `artifact`, `symbol` and `operation` can also be mapped to look up selected events as described in the [index handoff](index-contract.md). These values are not used as downstream link keys. For the replay scope see the [batch 3 acceptance](../../tracking/devlog/phase-3.md) (Chinese).
