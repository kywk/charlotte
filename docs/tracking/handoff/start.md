# Charlotte 開工交接

**下一項是第 2 批 CH-23。** [第 1 批驗收](../devlog/phase-1.md)已從空庫通過 C29。Go 入口、PostgreSQL 身分與工作佇列、Vue 登入及權限導覽可使用。案件、調查、系統異常與通知尚待實作。沿用既定決策，舊 Python CLI 與 SQLite 僅供合成案例比對，無需遷移。

## 開工順序

1. 先讀[主規範](../../../AGENTS.md)、[詞彙表](../../../GLOSSARY.md)與[規格](../../requirements/spec.md)。檢查實際工作區、分支、變更及是否有 CodeGraph 索引，保留其他人的工作。
2. 看[批次計畫](../implementation-plan.md)及[任務表](../tasks.md)，領取最早可開始的 Charlotte 任務。若本頁和任務表進度不同，先核對程式、驗收紀錄與最近提交，不重做已驗收項目。
3. 第 2 批先讀[架構](../../architecture/overview.md)、[資料模型與狀態流程](../../architecture/data-model.md)、[REST 與 Agent 邊界](../../architecture/interfaces.md)、[OpenAPI](../../architecture/openapi.yaml)、[畫面](../../architecture/workbench.md)和[部署](../../guides/operations.md)。設計取捨見 [ADR](../../adr/)。
4. 按[驗收指南](../../guides/verification.md)建立隔離工作樹，從 HTTP 先寫 [C11、C30](../../requirements/acceptance.md) 的成功及拒絕案例。完成後與既有 C29 一起重播。

## 第 2 批接續位置

- **CH-23**　接續 [Go 入口](../../../cmd/charlotte/main.go)與[身分模組](../../../internal/identity/)。以有效登入身分取得租戶，不接受本文指定租戶。角色資格還需套用團隊及案件範圍。先讓只有描述的報案取得案號，補件沿用原案，驗證重送不重建、同鍵異內容拒絕、兩人認領只有一人成功。依任務表補齊草稿、解析、狀態轉移、轉派、人工回覆、結案及重開。
- **資料與背景工作**　新增 [Flyway](../../../db/migration/) V3，更新[就緒檢查](../../../internal/platform/health.go)的相容版本與必要表。操作鍵、案號、事件、期限及必要工作要在同一交易寫入。現有 [Worker](../../../internal/jobs/jobs.go) 只清理過期工作階段。第 2 批調查先用固定合成回應，案件 version 和調查 revision 分開。
- **CH-24**　接續系統異常、關聯案件、通知待送、SLA 雙期限、工作日曆及歷程。驗證 C12、C17、C18、C31。
- **CH-25**　從 [Vue 工作台](../../../web/src/WorkbenchView.vue)與[型別化 API](../../../web/src/api.ts)接上快速受理、清單、詳情、異常與客服交接。修改前載入適用的 Vue 規範。以實際服務驗收第 2 批，保留跨租戶及撤權反例。

完成時更新驗證紀錄、任務表與下一批入口。依當次授權提交，每次 commit 前均載入 smart-commit。第 3 批首項為 CH-17。

## 後續取證工作

- [多座 ELK](../../architecture/log-sources.md)分開計算入口與下游完整度。不可用單一端點、只有 event_id 的去重鍵，或把部分查詢的一筆命中當作唯一候選。
- [索引交接](../../architecture/index-contract.md)由 CH-16 在 Bloodhound 獨立處理。現有工作區曾有大量尚未提交的新版檔案，開工時重新核對。勿在 Charlotte 重做擷取器，也勿將 Bloodhound 的變更混進本案提交。
- 本機 Bloodhound 入口為 `~/workspace/bloodhound`。本次盤點時 Dogstack 套件位於 `~/workspace/raggle`，原型文件中的舊路徑可能不存在。跨專案前各自核對 AGENTS、索引、工作區與版本。
- [AI 分析](../../architecture/analysis.md)先有證據才送件。Corgi 採探索與 A2A，舊原型的送件流程不是新版契約。第 2 批不依賴外部分析服務。
- 所有測試環境、快取、暫存、容器與建置產物必須在執行主機真實的 workspace 目錄下。公開只用合成資料。維持 Dropbox／Maestral 原狀。
