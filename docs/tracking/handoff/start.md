# Charlotte 開工交接

**下一項是第 4A 批 CH-16，在 Bloodhound 工作區執行。** [第 3 批](../devlog/phase-3.md)已交付多座日誌查詢、缺漏重試、候選確認與工程事件圖。Charlotte 的 CH-28 依賴 CH-16 和已完成的 CH-27。舊 Python CLI 與 SQLite 只供合成回歸對照。

## 開工順序

1. 讀[主規範](../../../AGENTS.md)、[詞彙表](../../../GLOSSARY.md)、[規格](../../requirements/spec.md)、[任務表](../tasks.md)與[批次計畫](../implementation-plan.md)。開始每個專案前核對實體路徑、該專案 AGENTS、CodeGraph 索引、分支、版本及未提交變更。
2. 讀[索引交接契約](../../architecture/index-contract.md)與 [C34](../../requirements/acceptance.md)。本機 Bloodhound 入口為 `~/workspace/bloodhound`，該工作區先前有未提交的新版檔案，需重新核對歸屬。Dogstack 套件先前位於 `~/workspace/raggle`，以現況為準。各專案分開提交與驗收。
3. **CH-16**　從 Bloodhound 的 `docs/examples/ci/` 核對服務建置、版本清單及部署歷程。以合成前端和後端服務對照八類產物，優先查錯誤碼與拋出關聯。建置兩個版本，讓同版有兩次 run，記錄核准版本、清單與快照摘要。驗證錯配與動態缺口，交付 C34 產製端重播及實際 commit。擷取器維護在 Bloodhound。
4. **CH-28、CH-29**　取得 CH-16 產物後，按[架構](../../architecture/overview.md)、[資料模型](../../architecture/data-model.md)、[介面](../../architecture/interfaces.md)、[OpenAPI](../../architecture/openapi.yaml)及[工作台](../../architecture/workbench.md)接續。從事件時間解析部署、複核讀權與內容摘要，再查同版程式位置。重播 C1、C4、C15、C34，包括回滾、撤權和摘要錯配。第 5 批才接[分析服務](../../architecture/analysis.md)。

## Charlotte 接續位置

- [V5 遷移](../../../db/migration/V5__investigations.sql)保存來源、調查修訂及查詢紀錄。新增版本時同步修改[就緒檢查](../../../internal/platform/health.go)。案件 version 與調查 revision 分開，重試原修訂只補缺漏。
- [背景工作](../../../internal/jobs/investigation.go)在查詢與寫回前核對授權和租約。[查詢引擎](../../../internal/investigation/engine.go)區分入口與下游完整度。[事件圖](../../../internal/investigation/graph.go)可從事件追溯所有出處。部署版本未確認時保留缺口，勿以最新版替代。
- [API 投影](../../../internal/cases/runs.go)及[工程事件頁](../../../web/src/EvidenceView.vue)是新增版本證據的入口。保留客服與工程的欄位隔離，不允許靜態關聯冒充已發生的呼叫。修改 Vue 前載入適用規範。
- [部署指南](../../guides/operations.md)包含 V5、來源設定與 [LDAP](../../guides/ldap.md)。依[驗收指南](../../guides/verification.md)在真實 `~/workspace/` 下建立隔離工作樹、快取及資料庫。只用合成資料，維持 Dropbox／Maestral 原狀。每次提交前載入 smart-commit。

完成後更新各專案的版本、驗證紀錄、任務狀態及下一個可領項目。
