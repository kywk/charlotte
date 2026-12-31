[English](../en/guides/local-development.md) | 繁體中文

# 本機開發與除錯指南

本指南說明如何建立乾淨的本機開發環境、在隔離副本執行前後端測試，以及新增資料庫遷移或 API 端點的標準步驟。

---

## 1. 工具鏈與隔離工作區

依 [.tool-versions](../../.tool-versions) 安裝對應版本的 Go 與 Node.js（建議使用 `mise` 或 `asdf`）。

> [!IMPORTANT]
> 所有測試、建置、`node_modules`、暫存與快取一律放在實體 `~/workspace/` 下的隔離副本或 worktree（例如 `~/workspace/tests/charlotte/<任務>`），避免建置與測試產物寫入專案來源目錄。

建立並同步隔離副本範例：

```sh
WORK="$HOME/workspace/tests/charlotte/dev"
CACHE="$HOME/workspace/tests/charlotte/dev-cache"
mkdir -p "$WORK" "$CACHE/go-build" "$CACHE/tmp"
rsync -a --delete --exclude='.git' --exclude='local' --exclude='.local' \
  --exclude='web/node_modules' --exclude='web/dist' \
  /path/to/charlotte/ "$WORK/"
```

---

## 2. 常用測試與建置指令

於隔離副本根目錄執行：

```sh
export GOCACHE="$CACHE/go-build"
export TMPDIR="$CACHE/tmp"

# 後端單元測試、競態偵測與靜態分析
go test ./...
go test -race ./...
go vet ./...

# 確認整合測試可編譯（免資料庫）
go test -tags=integration -c -o /dev/null ./tests/service

# Python 轉接器語法檢查
python3 -m py_compile adapters/knowledge.py adapters/ci_bundle.py

# 前端相依安裝、型別檢查與正式建置
npm ci --prefix web
npm run build --prefix web

# 前端純邏輯單元測試（~0.3s）+ 7 視口無障礙／明暗對比 E2E（~3.5s）
PLAYWRIGHT_CHROMIUM_CHANNEL=chrome npm run e2e --prefix web -- \
  clock.spec.ts caseCounts.spec.ts policy.spec.ts metricsUnit.spec.ts endpoint.spec.ts i18n.spec.ts alignment.spec.ts
```

需要完整 PostgreSQL 與跨服務整合重播時，依[批次驗收指南](verification.md)執行。

---

## 3. 前後端本機聯調

1. 啟動一次性 PostgreSQL 並執行 Flyway 遷移（V1–V13），設定 `CHARLOTTE_DATABASE_URL` 與 `CHARLOTTE_ORIGIN=http://127.0.0.1:5173`。
2. 啟動後端（合併模式）：
   ```sh
   go run ./cmd/charlotte all
   ```
3. 啟動前端 Vite 開發伺服器（自動將 `/api` 代理至 `CHARLOTTE_PROXY`，預設 `http://127.0.0.1:8080`）：
   ```sh
   CHARLOTTE_PROXY=http://127.0.0.1:8080 npm run dev --prefix web
   ```

---

## 4. 常見開發變更檢查清單

### 新增資料庫遷移（V14+）
1. 在 `db/migration/` 新增 `V14__<描述>.sql`（所有業務表須帶 `tenant_id` 與複合外鍵）。
2. 同步更新 [internal/platform/health.go](../../internal/platform/health.go) 內的 Flyway 版本清單與必要資料表清單。
3. 執行 `python3 deploy/preflight.py` 確認遷移編號連續且與就緒檢查一致。
4. 更新 [docs/architecture/data-model.md](../architecture/data-model.md) 與 [docs/tracking/handoff/start.md](../tracking/handoff/start.md)。

### 新增或修改 API 端點
1. 更新 [docs/architecture/openapi.yaml](../architecture/openapi.yaml) 契約與錯誤碼。
2. 於 `internal/cases/` 或對應 package 實作 handler，寫入操作須使用 `If-Match` 樂觀鎖、`Idempotency-Key` 與 `permitted()` 資源授權檢查。
3. 於 `web/src/api.ts` 與對應 View 同步型別化呼叫，並補齊 Go 單元測試與前端測試。

### 修改前端樣式、互動或文案
1. 依 [DESIGN.md](../../DESIGN.md) 使用共用 CSS Token（明暗雙主題對比 ≥ 4.5:1），避免硬編碼色碼。
2. 文案只放在語言包，同時加入 `web/locales/zh-TW/` 與 `web/locales/en/` 的同名檔案。後端句子另需代碼，見[多語系指南](i18n.md)。
3. 執行 `npm run build --prefix web` 確認語言包檢查與 `vue-tsc --noEmit` 通過，再以 `i18n.spec.ts` 與 `alignment.spec.ts` 驗證語言、7 種視口、明暗對比與鍵盤焦點走訪。

### 修改文件
1. README 以英文為主，旁附 `README.zh-TW.md`。`docs/` 的使用、部署、整合與開發文件在 `docs/en/` 的相同路徑有英文版，兩邊一起更新。
2. 執行 `node scripts/docs/check.mjs`，核對相對連結、錨點與中英對照。
