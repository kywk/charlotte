# Charlotte 開工交接

**下一項是第 5 批 CH-18，接續 CH-30。** [第 4 批](../devlog/phase-4.md)已將事發部署與同版程式位置接入工程事件頁。客服仍使用初步評估。外部分析、受限補查與模型設定尚待交付。

PM Agent 先看[第 5 批交接與派工順序](pm-batch-5.md)，再按下列入口分派各項實作。

## 開工順序

1. 讀[主規範](../../../AGENTS.md)、[領域詞彙](../../../GLOSSARY.md)、[需求](../../requirements/spec.md)、[任務表](../tasks.md)、[批次計畫](../implementation-plan.md)與[合成矩陣](../../requirements/acceptance.md)。核對實體路徑、工作樹、版本及變更歸屬，依依賴領取任務。每次提交前載入 smart-commit。保留 Dropbox／Maestral 狀態。
2. **CH-18**　從[三種分析管道](../../adr/0004-analysis-providers.md)、[取證與分析契約](../../architecture/analysis.md)、[介面](../../architecture/interfaces.md)及 [OpenAPI](../../architecture/openapi.yaml) 讀取 AgentResponse、Followup 與 Analysis。先固定每輪可用證據清單，再實作補查上限、授權重驗、任務恢復、反證及草稿。驗收 C5–C8、C13、C14、C26、C27、C39。
3. **CH-30**　整合唯讀 MCP、A2A、模型設定與雙角色檢視。重播 C9、C19、C28，包含停用與跨租戶隔離。送出回覆須有人員確認。前端先讀[工作台](../../architecture/workbench.md)與 Vue 規範。

## 可接續的程式

- [Worker](../../../internal/jobs/investigation.go)處理日誌查詢、租約及授權，[V5](../../../db/migration/V5__investigations.sql)保存修訂與事件。若新增遷移，記得同步更新[就緒檢查](../../../internal/platform/health.go)。案件 version 與調查 revision 各自管理。
- [修訂投影](../../../internal/cases/runs.go)和[請求處理](../../../internal/cases/server.go)只在工程讀取完成且已選定的修訂時呼叫[版本查證](../../../internal/investigation/knowledge.go)。目前沒有持久化程式位置。分析送件與收件都須依實際身分、案件、修訂及用途重驗，避免採用先前頁面的舊證據。
- [轉接器](../../../adapters/knowledge.py)使用 Dogstack `d993fcd` 的 `incident-analysis` 讀權，核對 Bloodhound `0554d19` [建置契約](../../architecture/index-contract.md)。靜態與語意命中只供查證。部署設定見[操作指南](../../guides/operations.md)。
- [工程事件頁](../../../web/src/EvidenceView.vue)可按事件切換版本與位置，並依 `support`、`against` 連結日後的假設。客服不可見技術證據。保留既有 LDAP 與多座日誌驗收。

依[第 4 批重播指南](../../guides/verification.md)在實體 `~/workspace/` 下使用隔離工作樹與專用資料庫。只用合成資料。完成後更新任務、版本、驗收紀錄及下一批入口。
