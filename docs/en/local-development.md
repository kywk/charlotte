English | [繁體中文](../guides/local-development.md)

# Local Development & Debugging Guide

This guide covers setting up your local toolchain, running tests in an isolated copy, full-stack local development, and checklists for schema/API/UI changes.

---

## 1. Toolchain & Isolated Workspace

Install Go and Node.js versions pinned in [.tool-versions](../../.tool-versions) (via `mise` or `asdf`).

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

For full PostgreSQL and cross-service synthetic replay, see the [Verification Guide](../guides/verification.md).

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

## 4. Change Checklists

- **New Flyway Migration (`V14+`)**: Add `db/migration/V14__<desc>.sql` (include `tenant_id` + composite foreign keys), update expected versions/tables in [internal/platform/health.go](../../internal/platform/health.go), run `python3 deploy/preflight.py`, and update [data-model.md](../architecture/data-model.md).
- **New/Updated API Endpoint**: Update [openapi.yaml](../architecture/openapi.yaml), enforce `If-Match`, `Idempotency-Key`, and `permitted()` in Go handlers, update `web/src/api.ts`, and add Go + frontend tests.
- **UI / i18n Changes**: Follow [DESIGN.md](../../DESIGN.md) tokens (light & dark contrast ≥ 4.5:1), add keys to the matching files in `web/src/i18n/zh-TW/` and `web/src/i18n/en/`, and verify with `npm run build --prefix web` + `i18n.spec.ts` + `alignment.spec.ts`.
