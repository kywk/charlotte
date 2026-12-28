English | [繁體中文](../README.md)

# Charlotte Documentation Index

This index organizes Charlotte's operational, developer, and architectural documentation. Root-level entry points: [README.md](../../README.md) ([繁體中文](../../README.zh-TW.md)), [DESIGN.md](../../DESIGN.md), [GLOSSARY.md](../../GLOSSARY.md), [PRODUCT.md](../../PRODUCT.md), and [AGENTS.md](../../AGENTS.md).

## Role-Based Quick Start

| Role | Recommended Reading Order |
| --- | --- |
| **New Developer** | [Local Development Guide](local-development.md) → [i18n Guide](i18n.md) → [Architecture Overview](../architecture/overview.md) → [OpenAPI](../architecture/openapi.yaml) |
| **Operator / Sysadmin** | [Configuration Guide](configuration.md) → [Installation, Upgrade & Recovery](../guides/deployment.md) → [Operations & Retention](../guides/operations.md) → [Troubleshooting Runbook](troubleshooting.md) |
| **Product / Frontend Rebuild** | [Product Spec](../requirements/spec.md) → [DESIGN.md](../../DESIGN.md) → [Workbench Guide](../architecture/workbench.md) → [Acceptance Matrix](../requirements/acceptance.md) |
| **Handoff & QA** | [Handoff Entry](../tracking/handoff/start.md) → [Tasks](../tracking/tasks.md) → [Verification Guide](../guides/verification.md) |

## English Guides (`docs/en/`)

- [Deployment & Configuration Guide](configuration.md) — Complete `CHARLOTTE_*` & `OTEL_*` environment variables, outbound allowlists, reverse proxy checklist, Raggle dual-pinning, and offline preflight.
- [Local Development & Debugging Guide](local-development.md) — Toolchain, isolated `~/workspace/` copy workflow, test commands, local full-stack dev, and adding migrations/endpoints.
- [Troubleshooting Runbook](troubleshooting.md) — Rapid symptom-to-recovery playbooks for schema mismatch, ELK gaps, AI pipelines, Raggle/Bloodhound lookups, paging, attachments, and restore reconciliation.
- [Internationalization (i18n) Guide](i18n.md) — Architecture for `en` and `zh-TW` support, adding new locales, and verification.

## Authoritative Specifications & Tracking (Traditional Chinese)

- **Requirements (`docs/requirements/`)**: [spec.md](../requirements/spec.md), [acceptance.md](../requirements/acceptance.md), [fault-routing.md](../requirements/fault-routing.md).
- **Architecture (`docs/architecture/`)**: [overview.md](../architecture/overview.md), [data-model.md](../architecture/data-model.md), [interfaces.md](../architecture/interfaces.md), [openapi.yaml](../architecture/openapi.yaml), [workbench.md](../architecture/workbench.md), [log-sources.md](../architecture/log-sources.md), [analysis.md](../architecture/analysis.md), [fault-routing.md](../architecture/fault-routing.md), [index-contract.md](../architecture/index-contract.md).
- **ADRs (`docs/adr/`)**: ADR 0001–0012.
- **Research (`docs/research/`)**: [research/README.md](../research/README.md).
- **Tracking (`docs/tracking/`)**: [tasks.md](../tracking/tasks.md), [implementation-plan.md](../tracking/implementation-plan.md), `devlog/`, `handoff/`.
