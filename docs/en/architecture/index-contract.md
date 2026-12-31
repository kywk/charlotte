English | [繁體中文](../../architecture/index-contract.md)

# Handoff between Bloodhound, Raggle and Charlotte

Each service uses Bloodhound's reference scripts in CI. Raggle provides controlled search, and Charlotte only looks things up by the time of the incident. The new version does not depend on the Bloodhound web service. The synthetic acceptance of batch 4 used Bloodhound `0554d19` and Raggle `d993fcd`. To replay it, see the [verification guide](../guides/verification.md).

```mermaid
flowchart LR
  Source["Service and full commit"] --> Build["Bloodhound build scripts"]
  Build --> Bundle["CodeGraph, same-version snapshot, manifest"]
  Bundle --> Verify["Verification and release selection"]
  Verify --> Store["Raggle production snapshot"]
  CD["CD deployment and retirement"] --> Log["Deployment history"]
  Event["Case event and time"] --> Resolve["Resolve candidate versions"]
  Log --> Resolve
  Resolve -->|confirmed| Store
  Resolve -->|version unclear| Gap["Record the gap"]
  Store --> Check{"Read rights, version and digest agree?"}
  Bundle --> Check
  Check -->|yes| Evidence["Code locations and possible paths"]
  Check -->|no| Gap
```

## Existing entry points and responsibilities

- Bloodhound's `docs/examples/ci/` is the build entry for an analyzed service. Read its README first and check frontend.sh, backend.sh, service_index.py, pipeline.py and record_deployment.py. Do not mistake Bloodhound's own release pipeline for service indexing.
- CI results are separated by service, full commit and run. They keep manifest.json, snapshot.json, codegraph.db and the optional evidence.json. published.json fixes the production build and the manifest digest. One of several builds must never be picked at will. Source files, mappings and indexes stay in private storage.
- CD separately records environment, service, instance, artifact, commit, release, started_at and ended_at. The start is included and the end excluded. A deployment can be recorded before its index is released, and building again does not change when it went live.
- The purpose of a Raggle Python client is `incident-analysis`. It uses the existing deployment resolution, entities, relations, evidence, and literal and vector search. The authorized snapshot's digest is compared with the CI manifest of the same version. An index file must never be used to bypass Raggle's authorization.
- Charlotte resolves services from logs, chooses versions, and keeps citations and gaps. When rights are missing, the index does not match or no location is readable, evidence that is still allowed is kept. Exact lookup, CodeGraph and hybrid search of a version are used only after that version is fixed.

## Read limits of batch 4

Enable `--incidents` or `BH_INCIDENT_INDEX=1` before a service's first release. This path needs all four files of the same version. `published.json` binds the run and the SHA-256 of manifest.json. The manifest binds the file hashes of snapshot.json, codegraph.db and evidence.json. `content_digest` is calculated from the v3 snapshot with sorted keys, compact separators and UTF-8, and must equal Raggle's authorized snapshot. Do not use a file hash in place of the content digest. The deployer must protect the release pointer and index directory, so that only approved build jobs can write there.

The [lookup program](../../../adapters/knowledge.py) fixes the service and version for each event, then gets readable evidence through Raggle's exact lookup, relations and hybrid search. The [manifest check](../../../adapters/ci_bundle.py) checks locations and method calls in read-only SQLite and returns no source code. Extra clues can only support evidence IDs that are already readable. An actual link between services still needs evidence in logs. Unauthorized symbols, purely dynamic targets or search ranking alone are not enough to determine a cause.

## Eight outputs to strengthen in Bloodhound

First check existing abilities with synthetic Nuxt/Vue and Spring Java services. Add regression cases for what can be reused. Fix extraction gaps in Bloodhound, so that Charlotte does not build another parser. The table lists acceptance needs, not what current extractors already support.

| Kind | Evidence to hand over | Negative cases to check |
|---|---|---|
| Error code definition and throw | error_code, symbol, raises, file and line of the same version | One code in several places, codes built at run time |
| Exception conversion | Original exception, handler, resulting error code and origin | A global handler whose branch cannot be determined |
| Frontend error | Screen, API, matching error message and how the trace ID is shortened | A generic message that cannot identify a service |
| API call | Operation on the provider, call on the consumer and both versions | A dynamic target that was not resolved |
| External platform | Outbound operation, reviewed mapping and call location | Only a platform name without evidence of a call |
| Asynchronous message | Send, receive, recognizable channel and message fields | Several consumers and redelivery |
| Trace propagation | Mapping of receive, forward, reissue and correlation fields | Only similar names or times |
| Build manifest | Service, repo, commit, run, extractor version, snapshot digest, file checks and status | Several builds of one version, a preview mixed in, digests that do not match |

Entities and relations that standard v3 can express keep the original contract. What it cannot express is first given as additional evidence of the same version, checked by the manifest, with its source, applicable version, visibility, basis and gaps. It must not widen the original rights. If a shared schema has to change, propose a contract change across projects separately.

## Acceptance order

1. Build two versions of a service and two runs of one of them, and check the manifests and release selections. Import into a disposable database, and record going live, running side by side and rollback separately.
2. Let Charlotte look up production versions by synthetic event times and check each symbol, error code and location. Use different read grants to check the scope.
3. Replay C1, C4, C15 and C34. Swap a manifest, withdraw a read right and remove a relation on purpose. Each must keep the right gap. Across repos, record versions, acceptance commands and results separately.
