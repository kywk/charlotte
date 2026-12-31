English | [繁體中文](../../guides/evidence.md)

# Release evidence for services

The controlled side uses its own read-only tool environment. Copy deploy/evidence.py, the [settings schema](../../../deploy/evidence.schema.json) and adapters/ beside it. Charlotte itself need not run there. Pin the tools to the versions in the script's PINS. In a Raggle checkout at cb15913, run uv sync --locked and npm ci --prefix extractors/nuxt and use its virtual environment. Point BLOODHOUND_CHECKOUT to 81598e5. You also need a JDK, Git and POSIX flock. Run with a clean PATH, HOME and TMPDIR. Tools and policies must not come from the checkout being analyzed. Commands defined by the source are not allowed. Provide only the identity that each action needs.

Protected CI issues the private settings below for an approved repo, HEAD, service, run and tenant. configDigest is the SHA-256 of the original bytes of the committed config.json. It is separate from the settings digest in the snapshot, which includes symbol tools. Replace the example paths and digests. Each tenant has its own Raggle database and reader, and its private files are under storage/tenant, which only the controlled side can write. Never let an external event name the policy path, an endpoint or the release approval.

```json
{
  "tenant":"demo","service":"alpha","run":"one","environment":"test",
  "profile":"backend","repo":"https://example.invalid/alpha",
  "root":"/private/source/alpha","storage":"/private/bundles",
  "commit":"1111111111111111111111111111111111111111",
  "configDigest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "audiences":["staff"],"consumer":"charlotte-replay","project":"demo","workspace":"desk",
  "embedding":{"model":"demo","dimensions":4,"base_url":"https://embedding.example.invalid/v1"}
}
```

```sh
job() { python3 -I deploy/evidence.py "$1" "$POLICY"; }
echo '{}' | job build
echo '{}' | job verify
echo '{}' | job preview
# Add approvedManifest to the policy only after the protected release process approves
echo '{}' | job release
echo '{}' | job embed
echo '{"start":"2026-01-01T00:00:00Z","artifact":"image-one","instance":"slot1"}' | job record
echo '{"at":"2026-01-01T00:10:00Z","operation":"alpha:POST /demo/widgets/search","code":"E-17"}' | job check
echo '{"start":"2026-01-01T00:00:00Z","end":"2026-01-01T01:00:00Z","artifact":"image-one","instance":"slot1"}' | job end
```

- **Building.** The frontend profile maps Nuxt pages, features and wrappers. The backend profile uses Spring, openapi.json and src/main/java. Keep coverage_gaps and the gaps in evidence.json. A dynamic call is not proof of execution. Keep the four files together with run.sha256 beside the directory. Take the digest only from a trusted build. Offline verification needs no DSN.
- **Releasing.** preview, release and embed use CHARLOTTE_CI_DSN. Previews are only for approved readers. A Raggle call that names a commit can read a preview, while production readers must go through check, which resolves the deployment. The protected branch compares the release proof with the build digest before it writes manifestDigest to approvedManifest. Each version keeps the first approved run, and a conflict needs a manual audit. If the pointer or .embedding is missing after a release, send release again with the same policy, and let a controlled schedule pick up pending items and run embed. Failures can be retried, and literal search still works.
- **Recording deployments.** record and end use CHARLOTTE_CD_DSN. Raggle V12 binds service.cd_role, a separate login that inherits only dogstack_cd. You can deploy first and release later, with release as an optional field. On retirement, send the same fields again with end. A rollback opens a new interval. For a frontend, instance holds the build ID and artifact the asset version. check uses CHARLOTTE_READER_DSN and the time of the incident to find the only deployment, optionally narrowed by instance, artifact, symbol and code. A frontend operation is a feature ID such as web:feature/claims%2Findex. Never pass a real request URL.
- **Results.** The single JSON line and exit code follow the [contract](../architecture/fault-routing.md). After a successful query, still check resolution, exact and gaps. reconcile means that you must reconcile. To disable the feature, stop new work and keep the production pointers and deployment history. For a synthetic replay, use the [acceptance environment](verification.md) with cb15913 and a separate database, and run python3 -B -m fixtures.raggle.release.

## Controlled integration with Husky

Import the [plugin template](../../../deploy/husky/plugin.yaml) and bind charlotte-python-3137 to Python 3.13.7-alpine3.22 at sha256:9ba6d8cbebf0fb6546ae71f2a1c14f6ffd2fdab83af7fa5669734ef30ad48844. It runs on its own after a successful deployment, with the failure policy set to continue. Each approved job has a fixed job value that must not be overridden. The plugin only hands over a job.json of at most 512 bytes. It has no connections, credentials or source code.

A collector trusted by the platform looks up the execution record and produces a read-only source.json. If the record cannot be looked up, stay with protected CI/CD and do not open this entry. The controlled host runs the command below. Only the release account can write to the file and receipt directories, and policies and build results must not change while it runs.

```sh
python3 -I deploy/husky/broker.py /private/source.json /private/grants.json /private/receipts < job.json
```

grants.json is keyed by job. Each entry has enabled, source, action, the absolute path of policy, the policy file's sha256, and payload. source must equal the looked-up result in full, including workspace, board, line, stage, run, step, version, image digest, status (succeeded) and event. The approver compares that version with the commit, build digest and deployment proof in the policy. The ticket cannot vouch for itself.

| event | action | Approval on the controlled side |
|---|---|---|
| test | verify | Offline verification only |
| deployment.succeeded | release | proof is release, CI only |
| deployment.succeeded | record or end | Each approved on its own, proof is the action's name, CD only |

The same source and action share one receipt. Sending it again unchanged after success returns replayed. After a failure, check the production pointer, deployment interval and receipt first, then send the same approved data again. If it stopped before the receipt was written, downstream idempotency still applies. To disable it, cancel the trigger and set enabled to false, and keep receipts and deployment history.
