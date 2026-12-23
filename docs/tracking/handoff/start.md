# Charlotte 開工交接

**下一項是第 6 批，CH-31 與 CH-32 可平行領取。** [第 5 批](../devlog/phase-5.md)已接入三種分析管道、受限補查、引用重驗、唯讀 MCP 與管道設定。附件、案例知識、通知外送與統計尚待交付。

PM Agent 先看[第 6 批交接與派工順序](pm-batch-6.md)，再按下列入口分派各項實作。

## 開工順序

1. 讀[主規範](../../../AGENTS.md)、[領域詞彙](../../../GLOSSARY.md)、[需求](../../requirements/spec.md)、[任務表](../tasks.md)、[批次計畫](../implementation-plan.md)與[合成矩陣](../../requirements/acceptance.md)。核對實體路徑、工作樹、版本及變更歸屬，依依賴領取任務。每次提交前載入 smart-commit。保留 Dropbox／Maestral 狀態。
2. **CH-31**　附件與案例知識。從[審核知識](../../adr/0007-reviewed-case-knowledge.md)、[保存期限](../../adr/0010-case-storage-and-retention.md)及 [OpenAPI](../../architecture/openapi.yaml) 的 attachments、knowledge 開始。驗收 C20、C32、C35。
3. **CH-32**　通知、統計、SLA 與站點設定。從[既有待送紀錄](../../../db/migration/V4__incidents.sql)及 OpenAPI 的 notifications、metrics 開始。驗收 C33、C37。

## 可接續的程式

- [背景工作](../../../internal/jobs/jobs.go)提供領取、租約、續租與停機。[分析輪次](../../../internal/jobs/analysis.go)先寫入 `unknown` 再送出，通知外送可沿用相同順序，避免中斷後重送。新增遷移從 V7 起，並同步更新[就緒檢查](../../../internal/platform/health.go)。
- [送件遮罩](../../../internal/analysis/mask.go)處理識別值、聯絡資訊與服務名稱。案例去識別化可參考，但仍須人工審核。
- [分析目的地核准](../../../internal/analysis/site.go)由部署端設定，每次外送前重驗。OCR、Webhook 與 Email 端點須採同等限制。
- [唯讀 MCP](../../../internal/mcp/tools.go) 的 `search_cases_knowledge` 目前固定回空清單。CH-31 交付後改接核准案例，沿用租戶與讀者授權。
- [依角色投影](../../../internal/cases/analyses.go)在每次讀取時重驗引用。[管道設定頁](../../../web/src/ProviderView.vue)可作為站點設定頁的範例。

依[重播指南](../../guides/verification.md)在實體 `~/workspace/` 下使用隔離工作樹與專用資料庫。只用合成資料。完成後更新任務、版本、驗收紀錄及下一批入口。
