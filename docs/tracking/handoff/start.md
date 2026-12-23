# Charlotte 開工交接

**下一項是 CH-19，交付第 1 批。** 32 項產品與架構決策已定案。第 0 批只有規格、架構、契約與驗證紀錄。現存 Python CLI 和 SQLite 是舊原型，Go、Vue、Flyway、正式 API 及多座 ELK 尚待實作。無須重訪設計問題或遷移舊資料。

## 開工順序

1. 先讀[主規範](../../../AGENTS.md)、[詞彙表](../../../GLOSSARY.md)與[規格](../../requirements/spec.md)。檢查實際工作區、分支、變更及是否有 CodeGraph 索引，保留其他人的工作。
2. 看[批次計畫](../implementation-plan.md)及[任務表](../tasks.md)，領取最早可開始的 Charlotte 任務。若本頁和任務表進度不同，先核對程式、驗收紀錄與最近提交，不重做已驗收項目。
3. 第 1 批先讀[架構](../../architecture/overview.md)、[資料模型與狀態流程](../../architecture/data-model.md)、[REST 與 Agent 邊界](../../architecture/interfaces.md)、[OpenAPI](../../architecture/openapi.yaml)、[畫面](../../architecture/workbench.md)和[部署](../../guides/operations.md)。設計取捨見 [ADR](../../adr/)。
4. 按[驗收指南](../../guides/verification.md)建立隔離環境，先建立高層驗收與拒讀反例，實作後重播。第 1 批完整驗收為 [C29](../../requirements/acceptance.md)，另須核對空庫遷移、程序啟停、任務領取與實際登入畫面。

## 第 1 批完成標準

- **CH-19**　先固定 Go、Node、PostgreSQL 與 Flyway 版本並記錄可重播指令。建立 Go 模組化單體、API／Worker／合併入口、設定驗證、觀測與健康檢查。以 Flyway 管理租戶、身分、角色、操作鍵、稽核與背景工作。先驗證空庫、schema 不符、雙 Worker 與租約失效。
- **CH-20**　兩個合成租戶使用企業登入替身和本機登入，實作工作階段、成員與角色、登出撤權、可見團隊與系統。權限在後端核對，管理者沒有預設案件讀權。
- **CH-21**　Vue 3、TypeScript、Vite、Pinia、Vue Router、Element Plus，接上同一份 API 契約。完成登入、導覽及拒讀畫面，先用替身再接 CH-20。內部實作前先檢查適用的 Vue 規範。
- **CH-22**　實際啟動前後端與資料庫，驗證 C29、合併／分離啟動與背景工作恢復。交付第 1 批，回報未完成項目。不要把畫面替身算作完整案件流程。

目前只領第 1 批。完成時寫入開發驗證紀錄與下一批入口，更新任務狀態，列出測試及環境清理狀態。依當次授權提交，每次 commit 前都要載入 smart-commit。第 2 批首項為 CH-23。

## 後續取證工作

- [多座 ELK](../../architecture/log-sources.md)分開計算入口與下游完整度。不可用單一端點、只有 event_id 的去重鍵，或把部分查詢的一筆命中當作唯一候選。
- [索引交接](../../architecture/index-contract.md)由 CH-16 在 Bloodhound 獨立處理。現有工作區曾有大量尚未提交的新版檔案，開工時重新核對。勿在 Charlotte 重做擷取器，也勿將 Bloodhound 的變更混進本案提交。
- 本機 Bloodhound 入口為 `~/workspace/bloodhound`。本次盤點時 Dogstack 套件位於 `~/workspace/raggle`，原型文件中的舊路徑可能不存在。跨專案前各自核對 AGENTS、索引、工作區與版本。
- [AI 分析](../../architecture/analysis.md)先有證據才送件。Corgi 採探索與 A2A，舊原型的送件流程不是新版契約。外部服務缺失不阻擋第 1 批。
- 所有測試環境、快取、暫存、容器與建置產物必須在執行主機真實的 workspace 目錄下。公開只用合成資料。維持 Dropbox／Maestral 原狀。
