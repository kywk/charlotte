English | [繁體中文](../../guides/troubleshooting.md)

# Troubleshooting & Operations Runbook

Rapid diagnosis and recovery procedures for common Charlotte runtime issues. See [Configuration Guide](configuration.md) for environment settings and [Operations](operations.md#observability-and-troubleshooting) for the complete Prometheus metric reference.

---

## Quick Symptom Matrix

| Symptom | First Check | Immediate Action |
| --- | --- | --- |
| `/readyz` returns `503` or API returns `schema_mismatch` | `flyway_schema_history`, `charlotte_schema_failures_total` | Verify Flyway reached V13 with all rows `success = true`; stop all older binaries before migrating. |
| Incomplete entry logs or zero hits | `charlotte_source_search_duration_seconds{result!=complete}`, Log Sources connection test | Check ELK credentials, field mappings, and time windows; retry missing sources (never auto-select on partial entry). |
| AI analysis fails immediately | `analyses.reason`, `charlotte_analysis_rounds_total` | `not_authorized`: check allowlist & endpoint. `not_accepted`: verify remote response, A2A card, or credentials. |
| Analysis stuck in `unknown` | External task ID, worker leases, `charlotte_job_leases_expired_total` | Query known external task or confirm non-acceptance before re-running manually; never auto-failover across providers. |
| Version lookup finds no code | `charlotte_version_lookup_duration_seconds`, Raggle deployments, Bloodhound `manifest.json` | Check for ambiguous concurrent versions or SHA-256 mismatch on `snapshot.json`/`codegraph.db`. |
| On-call page flips to `manual` | `GET /cases/{id}/routing`, `fault_pages` state | Verify shift coverage, responder permissions, routing directory changes, or final escalation timeout (+5 min). |
| Attachments stuck in `scanning` | Worker logs, `CHARLOTTE_ATTACHMENTS`, `clamd` network | Verify isolated `clamd` reachability and virus DB; restart Worker to auto-retry. |
| Notification delivery failed | Deliveries view, `charlotte_notification_attempts_total` | Check endpoint, HMAC signature verification, or SMTP TLS; trigger single-item retry (deduplicated by event ID). |

---

## Common situations, step by step

### 1. Database not ready (`schema_mismatch`)
1. Check that the program and the database migration have the same version:
   ```sh
   charlotte version
   ```
2. Check that `flyway_schema_history` has versions `1` to `13` with `success = true`, and that all 41 required tables exist.
3. If an interrupted upgrade left a failed row, stop every API and Worker and follow [Rollback](deployment.md#rollback) to decide between repairing the migration and restoring the backup.

### 2. Analysis provider problems (Rudy / A2A / Corgi)
1. Run the offline provider preflight in an isolated environment:
   ```sh
   go run ./cmd/charlotte-preflight
   ```
2. Check that no endpoint has an underscore in its host name or is in the special range `100.64.0.0/10`, and that the host or container can resolve it, even when it uses an HTTPS proxy.
3. With Corgi Gateway, check that it offers the `available` status, a valid signed card and execution receipts. Without a receipt, Charlotte refuses every result.

### 3. Version lookup fails (Raggle / Bloodhound)
1. Check that `CHARLOTTE_KNOWLEDGE_ADAPTER` points to an executable `adapters/knowledge.py`, and that the permissions and JSON of `CHARLOTTE_KNOWLEDGE_CONFIG` are right.
2. If the production manifest, snapshot or CodeGraph of the same version cannot be verified, check that the SHA-256 digests of `manifest.json`, `snapshot.json`, `evidence.json` and `codegraph.db` agree with what `bundleRoot/<service>/<commit>/published.json` points to, and that there are no symbolic links or path traversal.
3. Check that the two pinned Raggle commits are not mixed (see [Raggle dual-pinning](configuration.md#6-versioned-code-lookup--raggle-dual-pinning)).

### 4. Expiry cleanup did not finish (`charlotte_purge_failures_total`)
1. Check the permissions of the local attachment directory or the connection to the S3-compatible service.
2. A whole case is removed only after all its attachment files are deleted. Once storage is back, Workers retry automatically. Do not delete database rows by hand.

### 5. Reconciling after a restore
1. When a backup from V12 or later is restored, every `fault_page` that was unclaimed and still scheduled becomes `manual`. Check the list of rights withdrawn after the backup (`backup.sh --grants`) and the alerts already delivered. Withdraw old alerts where needed and have support confirm again.
2. For the full restore and rollback see [Installation, upgrade and recovery](deployment.md#restore).
