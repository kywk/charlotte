# Charlotte 開工交接

**下一項是第 3 批 CH-17。** [第 2 批驗收](../devlog/phase-2.md)已通過 C11、C12、C17、C18、C30、C31 及 C29 回歸。案件受理、兩種進度、客服交接、SLA、異常關聯、修復通知待送及 [LDAP 登入](../../guides/ldap.md)可使用。調查目前回傳固定合成結果。舊 Python CLI 與 SQLite 僅供合成案例比對，無需遷移。

## 開工順序

1. 先讀[主規範](../../../AGENTS.md)、[詞彙表](../../../GLOSSARY.md)與[規格](../../requirements/spec.md)。檢查實際工作區、分支、變更及是否有 CodeGraph 索引，保留其他人的工作。
2. 看[批次計畫](../implementation-plan.md)及[任務表](../tasks.md)，領取最早可開始的 Charlotte 任務。若本頁和任務表進度不同，先核對程式、驗收紀錄與最近提交，不重做已驗收項目。
3. 第 3 批先讀[架構](../../architecture/overview.md)、[資料模型與狀態流程](../../architecture/data-model.md)、[REST 與 Agent 邊界](../../architecture/interfaces.md)、[OpenAPI](../../architecture/openapi.yaml)、[畫面](../../architecture/workbench.md)和[部署](../../guides/operations.md)。設計取捨見 [ADR](../../adr/)。
4. 按[驗收指南](../../guides/verification.md)建立隔離工作樹，先用可記錄請求的多座 HTTP 替身重播 [C40、C10](../../requirements/acceptance.md)，再加入擴窗、部分失敗及權限反例。完成後回歸已交付的第 1、2 批。

## 第 3 批接續位置

- **CH-17**　讀[多座 ELK](../../architecture/log-sources.md)及 [OpenAPI](../../architecture/openapi.yaml) 的 log-sources。以合成來源驗證不同欄位與時區、目的地限制、連線測試、前綴碰撞與精確比對。未授權的第三座須收到零請求。涵蓋 C2、C3、C10、C16、C40。
- **資料與背景工作**　從 [V3 案件](../../../db/migration/V3__cases.sql)及 [V4 異常](../../../db/migration/V4__incidents.sql) 往後新增 Flyway 版本，同步更新[就緒檢查](../../../internal/platform/health.go)。[調查入口](../../../internal/cases/investigations.go)建立修訂及工作，[Worker](../../../internal/jobs/jobs.go)目前只為 synthetic_investigation 完成指定修訂。改接經授權的唯讀來源，外部查詢不持有資料庫交易。保留租約世代檢查及案件 version 與調查 revision 的分離。
- **CH-26**　按來源保存命中及缺口，處理鏡像、候選選取、跨 Trace ID 關聯與局部重試。C21–C25 要求可重播來源逾時及重試前後的不同結果。現有 API 沒有真實候選，指定候選目前會回 422。
- **CH-27**　從 [Vue 案件頁](../../../web/src/CaseView.vue) 及[工作台驗收](../../../web/e2e/cases.spec.ts)延伸來源管理、候選選取、時間線與可追查的事件圖。修改前載入適用的 Vue 規範。保留既有拒讀、撤權和回覆確認測試。

完成後更新驗證紀錄、任務表與下一批入口。每次提交前載入 smart-commit。

## 後續取證工作

- [多座 ELK](../../architecture/log-sources.md)分開計算入口與下游完整度。不可用單一端點、只有 event_id 的去重鍵，或把部分查詢的一筆命中當作唯一候選。
- [索引交接](../../architecture/index-contract.md)由 CH-16 在 Bloodhound 獨立處理。現有工作區曾有大量尚未提交的新版檔案，開工時重新核對。勿在 Charlotte 重做擷取器，也勿將 Bloodhound 的變更混進本案提交。
- 本機 Bloodhound 入口為 `~/workspace/bloodhound`。本次盤點時 Dogstack 套件位於 `~/workspace/raggle`，原型文件中的舊路徑可能不存在。跨專案前各自核對 AGENTS、索引、工作區與版本。
- [AI 分析](../../architecture/analysis.md)先有證據才送件。Corgi 採探索與 A2A，舊原型的送件流程不是新版契約。第 2 批不依賴外部分析服務。
- 所有測試環境、快取、暫存、容器與建置產物必須在執行主機真實的 workspace 目錄下。公開只用合成資料。維持 Dropbox／Maestral 原狀。
