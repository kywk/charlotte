![Charlotte traces a support case through gateway, application, and identity logs and shows when the on-call engineer claims the page.](docs/assets/brand/hero.png)

# Charlotte

Charlotte turns a support call into a case, finds the failed operation in your logs, and helps you reach the engineer on duty.

English | [繁體中文](README.zh-TW.md)

## Why Charlotte

A caller says "I pressed send and it failed." Support often has no trace ID, does not know which service was involved, and passes the case from team to team. Engineers then ask the same questions again, and nobody can tell whether someone has taken over.

Charlotte is for support teams and engineers who work on the same incidents, in organizations whose logs are in one or more Elasticsearch (ELK) sites.

## How it works

```mermaid
flowchart LR
  A["Support creates a case"] --> B["Search authorized logs"]
  B --> C["Support confirms the operation"]
  C --> D["Timeline, likely fault and gaps"]
  D --> E["Support confirms the on-call alert"]
  E --> F["Engineer claims it"]
  F --> G["Support replies and closes"]
```

- **Start with what you have.** A description is enough for a case number. Add a time, trace ID or error code later, and the same case continues.
- **Evidence before opinions.** Each finding points to a log event, or to code in the version that was running. Missing or failed sources are shown as gaps.
- **AI is optional.** A model or agent can suggest hypotheses and a reply. It never chooses who is alerted, sends an alert or replies to the caller. Cases, logs and the timeline work without it.
- **The right person.** The contact comes from a responsibility directory and shifts. When the evidence is unclear or nobody is eligible, a person coordinates.
- **One case, two views.** Support sees plain explanations. Engineers see events, the call graph and code locations, within their rights.

The backend is a Go service with Workers on PostgreSQL, and the workbench uses Vue 3. The interface is in English and Traditional Chinese. See the [architecture overview](docs/en/architecture/overview.md) and a [case from start to finish](docs/en/architecture/workbench.md#from-a-report-to-a-claimed-alert).

## Quick start

Try the workbench with synthetic data. You need only Node.js, in the version in [.tool-versions](.tool-versions).

```sh
git clone https://github.com/kywk/charlotte.git
cd charlotte
npm ci --prefix web
npm run dev --prefix web -- --config vite.demo.config.ts
```

Open <http://localhost:5173/demo.html>, choose an identity and sign in. The case list appears with CS-1042, "the application failed to send". The demo runs in the browser and connects to no service.

With Go installed too, `go test ./...` runs the default backend tests, and every package should report `ok`. To run the real service, use the [local development guide](docs/en/guides/local-development.md) or the [installation guide](docs/en/guides/deployment.md).

## Documentation

| For | Start with |
|---|---|
| Support and engineers | [Workbench guide](docs/en/architecture/workbench.md), [glossary](docs/en/GLOSSARY.md) |
| Deployers | [Installation, upgrade and recovery](docs/en/guides/deployment.md), [configuration](docs/en/guides/configuration.md), [operations](docs/en/guides/operations.md), [troubleshooting](docs/en/guides/troubleshooting.md) |
| Integrators | [API and integration](docs/en/architecture/interfaces.md), [OpenAPI](docs/architecture/openapi.yaml) |
| Contributors | [Local development](docs/en/guides/local-development.md), [specification](docs/en/requirements/spec.md), [languages](docs/en/guides/i18n.md) |

The [documentation index](docs/README.md) lists everything.

## Status, contributing and license

**Status.** The planned features have been built and tested with synthetic data. Tests with real services and a private pilot are still open, so Charlotte is not yet ready for production. Fault location and on-call alerts are off by default. See the [open work](docs/en/guides/deployment.md#open-work).

**Before you deploy.** `TestVersionEvidence` needs a Raggle and a Bloodhound environment, and the default tests do not run it. [Run it before every deployment](docs/en/guides/deployment.md#run-the-version-lookup-test-before-deploying).

**Contributing.** Report problems and ideas in [GitHub issues](https://github.com/kywk/charlotte/issues). Before changing code, read the [local development guide](docs/en/guides/local-development.md) and [AGENTS.md](AGENTS.md) (Chinese). Use only synthetic data in code, tests and issues.

**License.** Copyright 2026 yu-zhi.chen. Licensed under the [Apache License 2.0](LICENSE). Keep [NOTICE](NOTICE) when you redistribute it.
