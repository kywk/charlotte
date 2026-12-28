English | [繁體中文](../guides/configuration.md)

# Deployment & Configuration Guide

This guide consolidates all environment variables, JSON allowlists, reverse-proxy security boundaries, and offline preflight checks shared by Charlotte's API and Worker processes. See [Installation, Upgrade & Recovery](../guides/deployment.md) for install/backup procedures and [Operations & Retention](../guides/operations.md) for daily administration.

The reference environment template lives at [deploy/charlotte.env.example](../../deploy/charlotte.env.example). On production hosts, keep the environment file owned by `root` with mode `0600`, wrap JSON values in single quotes, and keep API and Worker configurations aligned (except `CHARLOTTE_INSPECTIONS`, which belongs only on isolated workers).

---

## 1. Core Startup & Database

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `CHARLOTTE_DATABASE_URL` | Yes | None | PostgreSQL connection string (required for systemd; auto-wired in Compose). |
| `CHARLOTTE_DATABASE_PASSWORD_FILE` | No | None | Path to a file containing the database password (avoids exposing it in URLs/process args). |
| `CHARLOTTE_ADDR` | No | `127.0.0.1:8080` | HTTP listen address. Keep on loopback behind a TLS-terminating reverse proxy. |
| `CHARLOTTE_ORIGIN` | Recommended | None | Public workbench URL (e.g., `https://charlotte.example.test`) used for OIDC callbacks, Origin checks, and notification links. Required on both API and Worker. |

CLI modes: `charlotte all` (combined), `charlotte api`, `charlotte worker`, `charlotte version`.

---

## 2. Log Sources, Fault Routing & Isolated Inspection

| Variable | Default | Description |
| --- | --- | --- |
| `CHARLOTTE_LOG_SITES` | `[]` | Deployment-approved read-only ELK endpoints (JSON array). Requires HTTPS (or loopback HTTP), never follows redirects, supports `basic`/`bearer`/`apiKey` auth. |
| `CHARLOTTE_FAULT_TENANTS` | Empty (off) | Comma-separated tenant IDs enabling Fault Routing & Direct Paging. Off by default; toggle on API and Worker together. |
| `CHARLOTTE_FAULT_LABELS` | `{}` | Tenant-scoped approved business display names for services (e.g., `{"demo":{"gamma":"Identity"}}`). Support operators only see approved business names. |
| `CHARLOTTE_INSPECTIONS` | `[]` | Isolated-worker-only config for same-version Java source inspection (sandbox limits: 1 MiB / 4096 B / 3s / 64 MiB / 0.5 CPU). |

---

## 3. Outbound Destination Allowlists (AI, Recognition, Vectors, Notify)

All outbound traffic requires both a deployment-level allowlist entry and tenant-level selection. Any malformed entry invalidates the entire group (fail-closed). Redirects, underscore hostnames, and `100.64.0.0/10` addresses are rejected.

| Variable | Allowed `kind` | Key Requirements |
| --- | --- | --- |
| `CHARLOTTE_ANALYSIS_SITES` | `openai`, `a2a`, `corgi` | Analysis pipelines routed via Rudy. Corgi requires Project ID and credentials; A2A supports optional `cardUrl`. |
| `CHARLOTTE_RECOGNITION_SITES` | `ocr`, `multimodal` | Attachment recognition endpoints. `multimodal` requires `model`; external endpoints must set `"external": true` and obtain user consent. |
| `CHARLOTTE_EMBEDDING_SITES` | `vectors` | Knowledge-base semantic search vector endpoints; requires `model` and `dimensions` matching pgvector. |
| `CHARLOTTE_NOTIFY_SITES` | `webhook`, `email` | Outbound notification destinations. `webhook` requires HMAC-SHA256 `credential`; `email` requires `from` and `smtps://`, `submission://`, or loopback `smtp://`. |

---

## 4. Attachments, Antivirus Scanning & Retention

| Variable | Description |
| --- | --- |
| `CHARLOTTE_ATTACHMENTS` | JSON object configuring storage and scanner. Local example: `{"store":"file","path":"/var/lib/charlotte/files","scanner":"format-only"}`. For ClamAV, use `{"clamd":"clamd:3310"}` on an isolated network (clamd is unencrypted). S3-compatible storage is also supported. |
| `CHARLOTTE_RETENTION` | JSON array specifying per-tenant min/max approved retention days across categories (`draft`, `attachment`, `case`, `contact`, `evidence`, `analysis`, `knowledge`, `audit`, `proposal`). |

---

## 5. Enterprise Authentication (OIDC & LDAP)

| Variable | Description |
| --- | --- |
| `CHARLOTTE_OIDC_PROVIDERS` | Enterprise OIDC/OAuth 2.0 provider list (enforces PKCE, state, nonce; 8-hour HttpOnly session cookie). |
| `CHARLOTTE_LDAP_PROVIDERS` | LDAP provider list (enforces LDAPS or StartTLS; only provisioned users may enter authorized tenants). See [LDAP Guide](../guides/ldap.md). |

---

## 6. Versioned Code Lookup & Raggle Dual-Pinning

| Variable | Description |
| --- | --- |
| `CHARLOTTE_KNOWLEDGE_ADAPTER` | Path to Python adapter (`adapters/knowledge.py`). |
| `CHARLOTTE_KNOWLEDGE_CONFIG` | Read-only JSON binding config (Raggle DB DSN, Bloodhound `bundleRoot`, role bindings). |

> [!IMPORTANT]
> **Raggle Dual-Pinning**: Charlotte intentionally pins two Raggle commits—do not mix them:
> 1. **Release-bundle read-only adapter** (`RAGGLE_COMMIT` in `deploy/versions.sh`) for runtime version & CodeGraph queries.
> 2. **Release evidence tool** (`cb15913` in `deploy/evidence.py`) for deployment-side release evidence ingestion (see [Evidence Guide](../guides/evidence.md)).

---

## 7. OpenTelemetry & Prometheus

| Variable | Default | Description |
| --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Empty (off) | OTLP/HTTP trace collector endpoint (e.g., `http://127.0.0.1:4318`). **Only `http/protobuf` is supported**; other protocols fail startup. Set identically on API and Worker. |
| `OTEL_TRACES_SAMPLER` | SDK default | Trace sampling strategy. |
| `OTEL_SDK_DISABLED` | `false` | Set `true` to disable tracing. |
| `OTEL_RESOURCE_ATTRIBUTES` | Empty | Extra OTel resource attributes (never place secrets or PII here). |

Prometheus metrics are exposed at `GET /metrics` (see [Operations](../guides/operations.md#觀測與故障處理)).

---

## 8. Reverse Proxy & Security Checklist

1. **Block internal probes**: Reverse proxy must block external access to `/livez`, `/readyz`, and `/metrics`.
2. **TLS & slow-body protection**: Terminate HTTPS at the proxy and configure request body timeouts (Go enforces a 5s `ReadHeaderTimeout` and 128 KiB `MaxHeaderBytes`).
3. **Least privilege**: `0600` on env files; separate DB roles for migrations, backups, and runtime.
4. **Offline preflight**: Run static & config preflight before starting or upgrading:
   ```sh
   python3 deploy/preflight.py
   go run ./cmd/charlotte-preflight
   ```
