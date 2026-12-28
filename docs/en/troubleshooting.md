English | [繁體中文](../guides/troubleshooting.md)

# Troubleshooting & Operations Runbook

Rapid diagnosis and recovery procedures for common Charlotte runtime issues. See [Configuration Guide](configuration.md) for environment settings and [Operations](../guides/operations.md#觀測與故障處理) for the complete Prometheus metric reference.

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

## Detailed Playbooks

1. **Database `schema_mismatch`**: Check `charlotte version`, inspect `flyway_schema_history` (versions `1`–`13` must all succeed and all 41 required tables must exist). If a migration failed mid-upgrade, stop all API/Worker instances and follow [Rollback](../guides/deployment.md#回切).
2. **AI Pipelines (Rudy / A2A / Corgi)**: Run `go run ./cmd/charlotte-preflight`. Ensure no endpoint uses underscore hostnames or `100.64.0.0/10`, DNS resolves locally even with an HTTPS proxy, and Corgi Gateway returns `available` status, signed cards, and execution receipts.
3. **Versioned Code Lookup (Raggle / Bloodhound)**: Confirm `CHARLOTTE_KNOWLEDGE_ADAPTER` points to `adapters/knowledge.py`, verify `published.json` → `manifest.json`/`snapshot.json`/`evidence.json`/`codegraph.db` SHA-256 digests with no symlinks, and confirm you did not mix the two pinned Raggle commits (see [Raggle Dual-Pinning](configuration.md#6-versioned-code-lookup--raggle-dual-pinning)).
4. **Retention Purge Failures (`charlotte_purge_failures_total`)**: Verify local disk permissions or S3 connectivity. Case purging waits until all attachment objects delete cleanly; once storage recovers, workers retry automatically.
5. **Post-Restore Reconciliation**: Restoring V12+ backups transitions unclaimed scheduled `fault_page` rows to `manual`. Cross-check post-backup revocations (`backup.sh --grants`) and delivered pages before resuming normal operations.
