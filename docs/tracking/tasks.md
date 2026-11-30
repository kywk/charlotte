# Charlotte 分工任務

CH-01 至 CH-06 的公開驗收以固定合成資料完成。部署端私有環境的已結案樣本盲測另行進行。

| 任務 | 主責 | 輸入與相依性 | 產出與完成條件 |
|---|---|---|---|
| CH-01 合成案件 | QA Agent | 規格 C1 至 C6、Dogstack 版本契約 | 固定輸入與預期候選、版本、參照、缺口，可重播同碼與回滾案例。 |
| CH-02 證據搜尋 | Observability Agent | CH-01、站點欄位映射 | 記憶體合成來源與唯讀 ELK 介面實作。查詢範圍、截斷、空結果及逾時可驗證。 |
| CH-03 程式回查 | Integration Agent | CH-01、Dogstack 部署歷程查詢 | 由服務、時間及可用版本提示解析 commit 與符號；並存版本維持歧義。 |
| CH-04 調查與受理 | Workflow Agent | CH-02、CH-03 | 從客服提供的時間與畫面碼完成候選篩選、案件保存與時間線，可在模型離線時接手。 |
| CH-05 原因分析 | AI Agent | CH-04 | 受限補查、證據遮罩、附參照假設與查詢上限。以重複補查、缺證及模型失效驗收。 |
| CH-06 權限與結案重播 | QA Agent 與部署維運 | CH-04、CH-05 | 核對客服與工程師可見範圍，跑 C1 至 C6；私有環境另記錄歷史案件準確度與接手時間。 |

CH-02 與 CH-03 可平行執行。部署端案件與真實索引設定保存在部署端私有空間，公開驗證只引用合成證據。

| 任務 | 實作與驗證位置 |
|---|---|
| CH-01 | [固定事件](../../fixtures/events.json)、[部署與定位資料](../../fixtures/replay.json)和[預期輸出](../guides/incident-workflow.md#離線重播與驗收)涵蓋 C1 至 C6。 |
| CH-02 | [日誌來源](../../charlotte/logs.py)與 [ELK 測試](../../tests/test_elk.py)驗證唯讀請求、範圍、截斷、空結果與逾時。 |
| CH-03 | [Dogstack 解析器](../../charlotte/source.py)與 C4 驗證精確版本、回滾、並存、缺少快照及定位摘要。 |
| CH-04 | [調查流程](../../charlotte/workflow.py)、[CLI](../../charlotte/__main__.py)與[修訂保存](../../charlotte/store.py)經實際 CLI 受理、篩選和重試驗證。 |
| CH-05 | C5 與[流程測試](../../tests/test_workflow.py)驗證模型離線、跨案、重複補查、補查上限及逾時。 |
| CH-06 | [報告投影](../../charlotte/report.py)、C6 和 CLI 測試驗證案件與 repo 授權、客服檢視和模型遮罩。[重播測試](../../tests/test_replay.py)固定查核 C1 至 C6。 |
