![Charlotte traces a support case through gateway, application, and identity logs and shows when the on-call engineer claims the page.](docs/assets/brand/hero.png)

English | [繁體中文](README.zh-TW.md)

# Charlotte — From Customer Report to On-Call Claim

When support receives a call saying "submission failed," an operator can open a case with just a description and immediately get a case number. Once a timestamp or trace ID is added, Charlotte queries authorized logs across multiple clusters. If multiple operations match, support verifies which one belongs to the caller before investigating further.

In the [synthetic walkthrough](docs/architecture/workbench.md#從客服報案到值班認領), the gateway reports an error, the application service forwards it, and the identity service throws an exception. Support completes three jobs in the same case:

1. **Investigate causes** — Inspect the call chain, suspected fault point, and evidence gaps. AI can suggest hypotheses; when AI is disabled, operators still verify directly from event evidence.
2. **Find the right owner** — Review the on-call contact selected from the routing directory and shift schedule, then confirm to send an in-app page. Timeout-only evidence, tied candidates, or missing eligible responders fall back to manual coordination.
3. **Confirm handoff** — Track delivery, read receipts, claim status, and escalation. Claiming a page does not change case ownership. When engineering links multiple cases to one incident, they share paging while support still follows up and closes each case individually.

## Usage & Documentation

- **Documentation Index**: [English Index](docs/en/README.md) · [繁體中文總索引](docs/README.md) · [Domain Glossary](GLOSSARY.md) · [Workbench Guide](docs/architecture/workbench.md)
- **Administrators & Deployment**: Start with the [Configuration Guide](docs/en/configuration.md) ([繁體中文](docs/guides/configuration.md)), [Installation, Upgrade & Recovery](docs/guides/deployment.md), [Operations & Retention](docs/guides/operations.md), and the [Troubleshooting Runbook](docs/en/troubleshooting.md) ([繁體中文](docs/guides/troubleshooting.md)). Fault routing and direct paging are disabled by default.
- **Developers & Integrators**: Start with the [Local Development Guide](docs/en/local-development.md) ([繁體中文](docs/guides/local-development.md)), [Internationalization (i18n) Guide](docs/en/i18n.md) ([繁體中文](docs/guides/i18n.md)), [Product Spec](docs/requirements/spec.md), [Architecture Overview](docs/architecture/overview.md), and [OpenAPI Contract](docs/architecture/openapi.yaml). Current delivery status lives in [Handoff](docs/tracking/handoff/start.md) and [Tasks](docs/tracking/tasks.md).

[Synthetic Replay](docs/guides/verification.md) validates end-to-end workflows, and [Synthetic Evaluation](tests/evaluation/README.md) scores diagnosis and routing separately. Time-to-first-correct-page and accuracy must be measured in the deployment environment per [Pilot Metrics](docs/requirements/fault-routing.md). Formal rollout still requires [real-service verification and private pilot](docs/tracking/handoff/start.md).

## Quick Local Verification

Prepare Go and Node.js per [.tool-versions](.tool-versions), and run inside an isolated copy under physical `~/workspace/`. Configure temporary/cache paths per the [Verification Guide](docs/guides/verification.md); browser specs use local Chrome.

```sh
go test ./...
go vet ./...
npm ci --prefix web
npm run build --prefix web
PLAYWRIGHT_CHROMIUM_CHANNEL=chrome npm run e2e --prefix web -- clock.spec.ts caseCounts.spec.ts policy.spec.ts metricsUnit.spec.ts endpoint.spec.ts i18n.spec.ts alignment.spec.ts
```

This command suite covers default Go tests, frontend TypeScript type-checking, production build, frontend unit specs (clock, counts, policy, metrics, endpoint, i18n), and 7-viewport synthetic workbench checks. For PostgreSQL, role authorization, and embedded frontend replay, continue with [Integration Replay](docs/guides/verification.md). When rebuilding the UI, cross-check [DESIGN.md](DESIGN.md) and the [Workbench Flow](docs/architecture/workbench.md).

## License

Copyright 2026 yu-zhi.chen. Licensed under the [Apache License 2.0](LICENSE); retain [NOTICE](NOTICE) when redistributing.
