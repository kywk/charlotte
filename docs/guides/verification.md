# 批次驗收指南

以[合成矩陣](../requirements/acceptance.md)的公開結果為驗收依據。測試環境與全部產物放在執行主機的 `~/workspace/tests/charlotte/<批次與任務>/` 或隔離工作樹，先核對實體路徑。不要把目前專案的 workspace 捷徑誤認成測試副本。設定 TMPDIR、HOME、工具與瀏覽器快取、資料庫目錄、容器 bind mount、建置及報告輸出。

## 由高層入口驗證

| 入口 | 觀察內容 | 既有參考 |
|---|---|---|
| 公開 HTTP API | 由兩個租戶、不同角色送出相同及衝突請求。驗證狀態、回應欄位、歷程、可見性和副作用。 | [原型重播](../../tests/test_replay.py)、[流程測試](../../tests/test_workflow.py) |
| 受控來源 | 使用不同欄位、時區及識別範圍的多個 HTTP 替身，記錄收到的查詢。注入逾時、截斷、重複及撤權。 | [ELK 測試](../../tests/test_elk.py) |
| PostgreSQL、CI 與背景工作 | Flyway 建立空庫，匯入合成快照、回滾與並存部署。兩個 Worker 競爭、原程序中斷後由新程序恢復。 | [Dogstack 整合](../../tests/test_dogstack_integration.py)、[背景重播](../../tests/test_background.py) |
| 瀏覽器 | 同案以兩角色登入，驗證主題、鍵盤、手機、圖表連動與離頁恢復。網路回應不可含該角色無權閱讀的欄位。 | [畫面範例](../architecture/workbench.md) |
| 外部協定 | 以合成 Agent、模型及通知收件端核對送件欄位、目的地、重送、拒讀與零外送。 | [介面邊界](../architecture/interfaces.md) |

使用受控時鐘重播擴窗、SLA、期限、撤權與清理。只有測試需要的少量外部系統用替身，公開案例不能依賴私有網路、付費模型或站點憑證。原型測試只代表舊版基準，新版必須從實際公開入口驗證。

## 文件檢查

在隔離副本執行 Git 差異空白檢查，解析 Markdown 相對連結、表格與 Mermaid。使用 OpenAPI 3.1 驗證器檢查 [openapi.yaml](../architecture/openapi.yaml)，把[受理範例](../architecture/interfaces.md)、[查詢完整度](../architecture/log-sources.md)和[分析結果](../architecture/analysis.md)分別對照 CreateCase、CaseDetail、Coverage、AgentResponse。檢查錯誤前綴、空支持證據等反例不能通過。逐案比對任務、批次及驗收編號。

## 回報格式

記錄批次、任務、版本、角色與輸入、命令、預期與實際結果、通過／失敗／略過數、替身範圍及未驗證風險。只保留公開合成資料的摘要。更新[任務表](../tracking/tasks.md)及[交接](../tracking/handoff/start.md)，清理本次專用容器、網路與暫存，必要時依個人規則留下保留或可刪標記。
