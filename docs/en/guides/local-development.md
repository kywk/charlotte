English | [繁體中文](../../guides/local-development.md)

# Local Development & Debugging Guide

This guide covers setting up your local toolchain, running tests in an isolated copy, full-stack local development, and checklists for schema/API/UI changes.

---

## 1. Toolchain & Isolated Workspace

Install Go and Node.js versions pinned in [.tool-versions](../../../.tool-versions) (via `mise` or `asdf`).

> [!IMPORTANT]
> Run all builds, `node_modules`, test caches, and artifacts inside a physical isolated copy or worktree under `~/workspace/` (e.g., `~/workspace/tests/charlotte/<task>`) so the source repository stays completely clean.

```sh
WORK="$HOME/workspace/tests/charlotte/dev"
CACHE="$HOME/workspace/tests/charlotte/dev-cache"
mkdir -p "$WORK" "$CACHE/go-build" "$CACHE/tmp"
rsync -a --delete --exclude='.git' --exclude='local' --exclude='.local' \
  --exclude='web/node_modules' --exclude='web/dist' \
  /path/to/charlotte/ "$WORK/"
```

---

## 2. Core Build & Test Commands

Run from the isolated copy root:

```sh
export GOCACHE="$CACHE/go-build"
export TMPDIR="$CACHE/tmp"

# Go unit tests, race detector & vet
go test ./...
go test -race ./...
go vet ./...

# Verify integration tests compile (no DB required)
go test -tags=integration -c -o /dev/null ./tests/service

# Python adapter syntax check
python3 -m py_compile adapters/knowledge.py adapters/ci_bundle.py

# Frontend dependencies, type-check & production build
npm ci --prefix web
npm run build --prefix web

# Frontend unit specs (~0.3s) + 7-viewport a11y/contrast/layout E2E (~3.5s)
PLAYWRIGHT_CHROMIUM_CHANNEL=chrome npm run e2e --prefix web -- \
  clock.spec.ts caseCounts.spec.ts policy.spec.ts metricsUnit.spec.ts endpoint.spec.ts i18n.spec.ts alignment.spec.ts
```

For full PostgreSQL and cross-service synthetic replay, see the [Verification Guide](verification.md).

---

## 3. Full-Stack Local Dev

1. Start an ephemeral PostgreSQL instance, apply Flyway migrations (`V1`–`V13`), and set `CHARLOTTE_DATABASE_URL` + `CHARLOTTE_ORIGIN=http://127.0.0.1:5173`.
2. Start backend in combined mode:
   ```sh
   go run ./cmd/charlotte all
   ```
3. Start Vite dev server (proxies `/api` to `CHARLOTTE_PROXY`, default `http://127.0.0.1:8080`):
   ```sh
   CHARLOTTE_PROXY=http://127.0.0.1:8080 npm run dev --prefix web
   ```

---

## 4. Checklists for Common Changes

### Add a database migration (V14+)
1. Add `V14__<description>.sql` in `db/migration/`. Every business table needs `tenant_id` and composite foreign keys.
2. Update the lists of Flyway versions and required tables in [internal/platform/health.go](../../../internal/platform/health.go).
3. Run `python3 deploy/preflight.py` to confirm that the numbers are continuous and match the readiness check.
4. Update the [data model](../architecture/data-model.md) in both languages and the [handoff notes](../../tracking/handoff/start.md) (Chinese).

### Add or change an API endpoint
1. Update the contract and error codes in [openapi.yaml](../../architecture/openapi.yaml).
2. Write the handler in `internal/cases/` or the matching package. Writes need the `If-Match` optimistic lock, `Idempotency-Key` and the `permitted()` resource check.
3. Update the typed calls in `web/src/api.ts` and the views that use them, and add Go and frontend tests.

### Change frontend styles, interaction or text
1. Use the shared CSS tokens in [DESIGN.md](../../../DESIGN.md), with contrast of at least 4.5:1 in both themes, and no hard-coded colours.
2. Put text only in the language packs, in files of the same name under `web/locales/zh-TW/` and `web/locales/en/`. Backend sentences also need a code, see the [i18n Guide](i18n.md).
3. Run `npm run build --prefix web` to pass the language pack check and `vue-tsc --noEmit`, then use `i18n.spec.ts` and `alignment.spec.ts` to check languages, 7 viewports, contrast in both themes and keyboard focus.

### Change documentation
1. READMEs are in English with `README.zh-TW.md` beside them. Documents in `docs/` for users, deployers, integrators and contributors have an English version at the same path under `docs/en/`. Update both together.
2. Run `node scripts/docs/check.mjs` to check relative links, anchors and language pairs.
