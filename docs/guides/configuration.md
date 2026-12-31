[English](../en/guides/configuration.md) | 繁體中文

# 部署設定指南

本指南彙整 Charlotte API 與 Worker 共用的全部環境變數、JSON 核准清單格式、反向代理與網路安全邊界，以及離線預檢流程。安裝與備份步驟見[安裝、升級與復原](deployment.md)，日常維運與輪班操作見[營運與保存](operations.md)。

設定檔範本位於 [deploy/charlotte.env.example](../../deploy/charlotte.env.example)。正式主機上的設定檔須由 `root` 擁有、權限設為 `0600`，所有 JSON 變數以單引號包覆，且 API 與全部 Worker 須保持一致（除僅限隔離 Worker 的 `CHARLOTTE_INSPECTIONS`）。

---

## 1. 核心啟動與資料庫

| 環境變數 | 必填 | 預設值 | 說明 |
| --- | --- | --- | --- |
| `CHARLOTTE_DATABASE_URL` | 是 | 無 | PostgreSQL 連線字串（systemd 必填；Compose 由範本自動帶入）。 |
| `CHARLOTTE_DATABASE_PASSWORD_FILE` | 否 | 無 | 由檔案讀取資料庫密碼（避免密碼出現在 URL 或行程列表）。 |
| `CHARLOTTE_ADDR` | 否 | `127.0.0.1:8080` | HTTP 監聽位址。正式環境務必維持 loopback，由反向代理終結 TLS。 |
| `CHARLOTTE_ORIGIN` | 建議 | 無 | 使用者開啟的工作台完整公開網址（如 `https://charlotte.example.test`），用於 OIDC 回呼、Origin 檢查與通知連結。API 與 Worker 皆須設定。 |

CLI 模式透過參數指定：`charlotte all`（合併）、`charlotte api`、`charlotte worker`、`charlotte version`。

---

## 2. 日誌來源、故障定位與隔離補查

| 環境變數 | 預設 | 說明 |
| --- | --- | --- |
| `CHARLOTTE_LOG_SITES` | `[]` | 部署核准的唯讀 ELK 來源清單（JSON 陣列）。每筆包含租戶、來源 ID、端點（須 HTTPS 或本機 HTTP，不跟隨轉址）、認證方式（`basic`/`bearer`/`apiKey`）與憑證。 |
| `CHARLOTTE_FAULT_TENANTS` | 空（關閉） | 啟用「故障定位與直接通報」的租戶代碼清單（逗號分隔）。預設關閉，API 與 Worker 須同步啟用／停用。 |
| `CHARLOTTE_FAULT_LABELS` | `{}` | 租戶別的服務業務名稱對照（JSON 物件，例 `{"demo":{"gamma":"驗證"}}`）。客服僅見核准的業務名稱。 |
| `CHARLOTTE_INSPECTIONS` | `[]` | 僅設於具同版查證能力的隔離 Worker，定義核准的 Java 原始碼補查設定（沙箱上限 1 MiB / 4096 B / 3s / 64 MiB / 0.5 CPU）。 |

---

## 3. 出站目的地核准清單（AI、辨識、向量、通知）

所有出站目的地均採「部署層白名單 + 租戶層選用」雙層授權；任一筆格式錯誤會讓整個群組失效（fail-closed），避免靜默放行。所有出站端點禁止重導向、底線主機名稱與 `100.64.0.0/10` 特殊網段。

| 環境變數 | 允許種類 | 必要欄位與說明 |
| --- | --- | --- |
| `CHARLOTTE_ANALYSIS_SITES` | `mode`：`llm`, `a2a`, `corgi` | 經 Rudy 串接的分析管道白名單。`llm` 填 `model`，`corgi` 填正式 Project ID、`alias` 與憑證，`a2a` 可選填 `cardUrl`。見[分析管道](operations.md#啟用分析管道)。 |
| `CHARLOTTE_RECOGNITION_SITES` | `kind`：`ocr`, `multimodal` | 附件辨識端點；`multimodal` 須填 `model`；若為外部服務須設 `"external": true` 並於前端取得操作者同意。 |
| `CHARLOTTE_EMBEDDING_SITES` | `kind`：`embedding` | 知識庫語意搜尋向量端點；須填 `model` 與 `dimensions`（須與 pgvector 欄位維度一致）。 |
| `CHARLOTTE_NOTIFY_SITES` | `kind`：`webhook`, `email` | 通知外送端點；`webhook` 必填 `credential`（HMAC-SHA256 簽章金鑰）；`email` 必填 `from` 且端點限 `smtps://`、`submission://` 或本機 `smtp://`。 |

---

## 4. 附件儲存、防毒掃描與保存期限

| 環境變數 | 說明 |
| --- | --- |
| `CHARLOTTE_ATTACHMENTS` | JSON 物件，設定儲存後端與掃描器。本機範例：`{"store":"file","path":"/var/lib/charlotte/files","scanner":"format-only"}`；使用 ClamAV 時將 `scanner` 改為 `{"clamd":"clamd:3310"}`（`clamd` 連線未加密，須置於隔離網路）；支援 S3 相容儲存。 |
| `CHARLOTTE_RETENTION` | JSON 陣列，定義各租戶與保存類別（`draft`、`attachment`、`case`、`contact`、`evidence`、`analysis`、`knowledge`、`audit`、`proposal`）核准的最小／最大保存天數。 |

---

## 5. 企業身分認證（OIDC 與 LDAP）

| 環境變數 | 說明 |
| --- | --- |
| `CHARLOTTE_OIDC_ISSUER` | 企業 OIDC 發行者網址，每個 API 程序一個。啟用時須同時設定 `CHARLOTTE_ORIGIN` 與下列兩項（強制 PKCE、state、nonce；Session Cookie 效期 8 小時）。 |
| `CHARLOTTE_OIDC_CLIENT_ID`、`CHARLOTTE_OIDC_CLIENT_SECRET` | 向提供者登記的用戶端。回呼網址為工作台來源加 `/auth/callback`。 |
| `CHARLOTTE_LDAP_URL` | 目錄位址，只接受 `ldaps://`。 |
| `CHARLOTTE_LDAP_BASE_DN`、`CHARLOTTE_LDAP_TENANTS` | 基底 DN，以及可使用 LDAP 的租戶代碼（逗號分隔）。只有已佈建的帳號可進入獲准租戶。 |
| `CHARLOTTE_LDAP_CA_FILE` | 選填，私有 CA 的 PEM 檔。詳見 [LDAP 登入](ldap.md)。 |

---

## 6. 事發版本查證與 Raggle 雙釘版說明

| 環境變數 | 說明 |
| --- | --- |
| `CHARLOTTE_KNOWLEDGE_ADAPTER` | Python 轉接器腳本路徑（預設 `adapters/knowledge.py`）。 |
| `CHARLOTTE_KNOWLEDGE_CONFIG` | 轉接器唯讀授權設定檔（JSON，含 Raggle DB DSN、Bloodhound `bundleRoot` 與角色綁定）。 |

> [!IMPORTANT]
> **Raggle 雙釘版說明**：Charlotte 有兩處釘住不同 Raggle 提交，勿混用：
> 1. **發布包唯讀轉接器**（`deploy/versions.sh` 的 `RAGGLE_COMMIT`）：供 Charlotte 執行期查詢事發版本與 CodeGraph。
> 2. **發版取證工具**（`deploy/evidence.py` 的 `cb15913`）：供部署端建立與驗證發版快照（見[服務發版取證](evidence.md)）。

---

## 7. OpenTelemetry 追蹤與 Prometheus 指標

| 環境變數 | 預設 | 說明 |
| --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | 空（停用） | OTLP/HTTP 追蹤收集端點（例 `http://127.0.0.1:4318`）。**僅支援 `http/protobuf`**，其他協定會拒絕啟動。API 與 Worker 須設定相同端點。 |
| `OTEL_TRACES_SAMPLER` | SDK 預設 | 取樣策略。 |
| `OTEL_SDK_DISABLED` | `false` | 設為 `true` 可停用追蹤匯出。 |
| `OTEL_RESOURCE_ATTRIBUTES` | 空 | 附加資源屬性，請勿填入任何機密或個資。 |

Prometheus 指標由 `GET /metrics` 提供（完整指標表見[觀測與故障處理](operations.md#觀測與故障處理)）。

---

## 8. 反向代理與安全檢查清單

部署前逐項核對：
1. **封鎖維運端點**：反向代理必須阻擋外部存取 `/livez`、`/readyz` 與 `/metrics`，僅供內網監控與探針呼叫。
2. **終結 TLS 與慢速上傳保護**：啟用 HTTPS（含 HSTS）；Go HTTP 伺服器僅限制標頭讀取時間（5 秒）與標頭上限（128 KiB），慢速本文上傳由反向代理設定 body timeout 中斷。
3. **檔案權限與帳號分離**：環境檔 `0600`；正式資料庫分離遷移帳號、備份帳號與執行期應用帳號。
4. **執行離線預檢**：啟動或升級前，先執行靜態與設定預檢：
   ```sh
   python3 deploy/preflight.py
   go run ./cmd/charlotte-preflight
   ```
   詳見[離線預檢與本機 CI](deployment.md#離線預檢與本機-ci)與 [CH-43 私有管道預檢](verification.md#ch-43-私有管道預檢)。
