[English](../en/guides/troubleshooting.md) | 繁體中文

# 故障排除與維運 Runbook

本手冊針對 Charlotte 常見的啟動、查詢、分析、版本查證、值班通報、附件與備份還原異常，提供快速定位與處置步驟。環境變數定義見[部署設定指南](configuration.md)，Prometheus 指標見[觀測與故障處理](operations.md#觀測與故障處理)。

---

## 快速症狀對照表

| 症狀 | 第一時間檢查 | 立即處置 |
| --- | --- | --- |
| `/readyz` 回 `503` 或 API 回 `schema_mismatch` | `flyway_schema_history` 與 `charlotte_schema_failures_total` | 確認 Flyway 已完整套用至 V13 且無失敗列；升級前須先停掉所有舊版程序。 |
| 入口日誌不完整或查無事件 | `charlotte_source_search_duration_seconds{result!=complete}`、來源管理測試連線 | 檢查 ELK 憑證、欄位映射與時間窗；重試缺漏來源，勿在入口不完整時自動選候選。 |
| AI 分析立即失敗 | `analyses` 表的 `reason` 欄位與 `charlotte_analysis_rounds_total` | `not_authorized` 核對核准清單與端點；`not_accepted` 核對對方回應、A2A 名片或憑證。 |
| 分析卡在 `unknown` 狀態 | 外部任務 ID、Worker 租約與 `charlotte_job_leases_expired_total` | 查詢外部已知任務或確認未受理後由人工重新調查，禁止跨管道自動重送。 |
| 事發版本找不到程式位置 | `charlotte_version_lookup_duration_seconds`、Raggle 部署紀錄與 Bloodhound `manifest.json` | 確認實例／建置產物是否多版並存，或同版 `snapshot.json`/`codegraph.db` 摘要是否相符。 |
| 值班通報轉為 `manual` | `GET /cases/{id}/routing` 與 `fault_pages` 狀態 | 核對輪班是否過期、值班成員是否撤權、目錄是否改派，或已達最後一級再等 5 分鐘。 |
| 附件長期停在 `scanning` | Worker 日誌、`CHARLOTTE_ATTACHMENTS` 與 `clamd` 連線 | 檢查 `clamd` 隔離網路與病毒碼狀態，修正後重啟 Worker，工作將自動重試。 |
| 通知投遞失敗 | 工作台「投遞紀錄」與 `charlotte_notification_attempts_total` | 檢查收件端點、HMAC 簽章驗證或 SMTP TLS，修正後於介面單筆重試（依事件 ID 去重）。 |

---

## 常見情境排查步驟

### 1. 資料庫就緒失敗（`schema_mismatch`）
1. 檢查程序版本與資料庫遷移版本是否一致：
   ```sh
   charlotte version
   ```
2. 查詢資料庫 `flyway_schema_history` 是否包含 `1` 至 `13` 且 `success = true`，並確認 41 張必要資料表皆存在。
3. 若因升級中斷導致失敗列，停止全部 API／Worker，依[安裝、升級與復原](deployment.md#回切)評估修復遷移或還原備份。

### 2. AI 分析管道異常（Rudy / A2A / Corgi）
1. 於隔離環境執行離線管道預檢：
   ```sh
   go run ./cmd/charlotte-preflight
   ```
2. 確認所有端點不含底線主機名、不在 `100.64.0.0/10` 特殊網段，且本機／容器可解析端點主機（使用 HTTPS 代理時亦同）。
3. 若使用 Corgi Gateway，確認服務提供 `available` 狀態、有效簽章名片與執行回條；缺少回條時 Charlotte 會拒絕採用任何成果。

### 3. 事發版本查證（Raggle / Bloodhound）失敗
1. 確認 `CHARLOTTE_KNOWLEDGE_ADAPTER` 指向可執行的 `adapters/knowledge.py`，且 `CHARLOTTE_KNOWLEDGE_CONFIG` 權限與 JSON 格式正確。
2. 若回報「無法核對同版正式清單、快照或 CodeGraph」，檢查 `bundleRoot/<service>/<commit>/published.json` 指向的 `manifest.json`、`snapshot.json`、`evidence.json` 與 `codegraph.db` SHA-256 摘要是否一致，且無符號連結或路徑穿越。
3. 確認沒有混用兩處 Raggle 釘版（見[部署設定指南](configuration.md#6-事發版本查證與-raggle-雙釘版說明)）。

### 4. 到期清除未完成（`charlotte_purge_failures_total`）
1. 確認本機附件目錄權限或 S3 相容儲存服務連線正常。
2. 整案清除會等該案所有附件實體刪除成功後才移除案件紀錄；儲存恢復後 Worker 會自動重試，無須手動刪除資料庫列。

### 5. 備份還原後對帳
1. 還原 V12 以上備份時，系統會將未認領且排程中的 `fault_page` 轉為 `manual`；維運人員須核對備份後的撤權清單（`backup.sh --grants`）與已投遞通報，必要時撤銷舊通報並由客服重新確認。
2. 完整還原與回切程序見[安裝、升級與復原](deployment.md#還原)。
