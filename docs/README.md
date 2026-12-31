English | [繁體中文](README.zh-TW.md)

# Charlotte documentation index

This page lists the documentation by reader and directory. English versions are under `docs/en/` at the same path as the Chinese ones. The root also has the [README](../README.md), [glossary](en/GLOSSARY.md), and, in Chinese, [DESIGN.md](../DESIGN.md), [PRODUCT.md](../PRODUCT.md) and [AGENTS.md](../AGENTS.md).

## Where to start

| Reader | Suggested order |
| --- | --- |
| **New developers** | [Local development](en/guides/local-development.md) → [architecture overview](en/architecture/overview.md) → [data model](en/architecture/data-model.md) → [OpenAPI](architecture/openapi.yaml) |
| **Operators and deployers** | [Configuration](en/guides/configuration.md) → [installation, upgrade and recovery](en/guides/deployment.md) → [operations and shifts](en/guides/operations.md) → [troubleshooting](en/guides/troubleshooting.md) |
| **Integrators** | [API and integration](en/architecture/interfaces.md) → [OpenAPI](architecture/openapi.yaml) → [analysis contract](en/architecture/analysis.md) |
| **Product and frontend rebuild** | [Specification](en/requirements/spec.md) → [DESIGN.md](../DESIGN.md) → [workbench](en/architecture/workbench.md) → [acceptance matrix](requirements/acceptance.md) (Chinese) |
| **Continuing the work** | [Handoff](tracking/handoff/start.md) and [tasks](tracking/tasks.md) (Chinese) → [verification](en/guides/verification.md) |

## By directory

- **Requirements**: [specification](en/requirements/spec.md). In Chinese only: [acceptance matrix](requirements/acceptance.md) and [fault location and alert pilot](requirements/fault-routing.md).
- **Architecture and contracts**: [overview](en/architecture/overview.md), [data model](en/architecture/data-model.md), [API and integration](en/architecture/interfaces.md), [OpenAPI](architecture/openapi.yaml), [workbench](en/architecture/workbench.md), [several log sources](en/architecture/log-sources.md), [analysis contract](en/architecture/analysis.md), [location and alert rules](en/architecture/fault-routing.md), [index contract](en/architecture/index-contract.md).
- **Guides**:
  - [Configuration](en/guides/configuration.md): environment variables, allowlists, reverse proxy, the two Raggle pins and offline preflight
  - [Installation, upgrade and recovery](en/guides/deployment.md): bundles, systemd, Docker Compose, backup and rollback
  - [Operations](en/guides/operations.md): logs, analysis providers, MCP, attachments, notifications, retention, metrics and shifts
  - [Local development](en/guides/local-development.md): tools, isolated copies, tests, and adding migrations or APIs
  - [Languages](en/guides/i18n.md): language packs, backend sentences and adding a language
  - [Troubleshooting](en/guides/troubleshooting.md): database, ELK, AI providers, version lookup, alerts and attachments
  - [Verification](en/guides/verification.md): synthetic replays and the private provider preflight
  - [LDAP sign-in](en/guides/ldap.md) and [release evidence](en/guides/evidence.md)
- **Evaluation and research**: [synthetic evaluation](../tests/evaluation/README.md) and [research](research/README.md).
- **Decisions and tracking** (Chinese): [ADR 0001–0012](adr/), [tasks](tracking/tasks.md), [batch plan](tracking/implementation-plan.md), `devlog/` and `handoff/`.
