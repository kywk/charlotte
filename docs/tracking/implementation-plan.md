# Charlotte 實作計畫

排在 Bloodhound 與 儀表板消費端 之後。啟動前取得 Dogstack「服務、環境與時間 → 候選部署版本 → 程式參照」契約及合成快照。共用契約缺少欄位時，把證據與需求送回 Dogstack 維護者。

| 階段 | 交付 | 結束條件 |
|---|---|---|
| 一、建立人工對照 | 以合成日誌、版本快照與客服輸入建出 C1 至 C6 的預期候選及缺口 | 同一份資料可離線重播，人工可沿參照回查。 |
| 二、打通唯讀調查 | 實作受理、來源介面、ELK 對接、版本解析與時間線 | 關閉模型後仍可驗收 C1 至 C4；區別查無命中與查詢失敗。 |
| 三、加入 Agent 與客服檢視 | 實作受限補查、遮罩、原因報告與接手機制 | C5、C6 通過，客服與工程師各自的檢視都能完成其任務。 |
| 四、部署端驗證 | 在允許的環境，用已結案且可供評估的樣本盲測 | 比對正確 trace 是否在候選內、事發版本命中、原因證據是否支持結案結果、人工接手時間。記錄樣本數、漏失與未能定位的原因，再決定擴大範圍。 |

上一階段的重播資料是下一階段的回歸基準。工作分派見[任務表](tasks.md)，各情境的預期行為見[驗收規格](../requirements/spec.md)。

## 正式 Gateway 試點

1. CH-07 盤點案件角色、原使用者與 repo 讀權，設定 Charlotte 的租戶、Project 及各環境 Workspace，用兩個合成租戶驗證授權。
2. CH-08 將一次案件修訂的單輪模型分析對應到一個 Corgi 任務；保存後即可離開。需要補查時由 Charlotte 重驗範圍、去重、執行，再以新的輪次送件。既有案件時間與次數上限跨輪累計。
3. CH-09 重播權限變更、並行修訂與重啟。先啟用單一試點 Workspace；停用 AI 後仍能查詢案件與既有時間線。沿用 Python 與 Dogstack 程式庫，分開記錄來源查詢、版本解析、排隊及執行時間。

本機以合成案例驗證背景流程。完整 C1–C9 整合由 PM 執行。正式環境配置與核准已列入待驗收項目。[任務交接](tasks.md#背景調查驗證與交接)

## 2026-12-01 本機整合驗收

Python 3.13 搭配本輪 DogStack 執行全套 28 項測試，涵蓋 C1–C9。產品 HTTP client 對真實本機 Corgi 通過送件、重送、查詢與跨 Project 拒讀。站點負責排程、Worker 結果發布與私有案件盲測。

## 配合 Dogstack 重建（P3）

Dogstack 改為 PostgreSQL 上的統一實體＋關聯模型與五層存取控管，舊快照契約與 `SnapshotIndex` 程式庫不保留、不遷移（`~/workspace/dogstack/docs/adr/0001-rebuild-on-postgresql-entity-relation-model.md`、`~/workspace/dogstack/docs/adr/0002-five-layer-access-control-with-audience.md`，詞彙見 `~/workspace/dogstack/GLOSSARY.md`）。Charlotte 隨之改用新 client，不留破損狀態。

**依賴**：Dogstack P1（新 schema、Row-Level Security、MCP 與 CLI、Python client library、合成 fixtures）完成並發布 client 介面後開工。

| 步驟 | 內容 | 結束條件 |
|---|---|---|
| 1 | 版本解析改走新 client 的**部署紀錄**查詢（環境、服務、事發時間、instance／artifact 提示 → **快照**）。回滾、並存、待快照等狀態沿用現有判讀。 | C4 重播結果與改寫前一致。 |
| 2 | 錯誤碼與堆疊符號 → 程式符號 → 原始碼位置，改查 Dogstack 的「符號拋出錯誤碼」**關聯**與**證據**，移除自有 Locator 清單及 `fixtures/replay.json` 的定位段落依賴。 | C1–C6 的定位摘要全部來自 Dogstack 查詢；Locator 程式路徑刪除。 |
| 3 | 存取身分改由 Corgi 工具授權 metadata（user、project、workspace、task、expires_at）建立 Dogstack 讀者身分，宣告固定**用途**；過期即拒。 | C9 跨租戶拒讀、撤權即時生效；無權限與不存在回應一致。 |
| 4 | 合成整合測試：以 Dogstack 提供的合成資料集與本機 PostgreSQL 重播 C1–C9。 | 既有測試全綠，新增整合測試通過。 |

分工見[任務表](tasks.md#配合-dogstack-重建p3)。
