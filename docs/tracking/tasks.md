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
| CH-01 | [固定事件](../../fixtures/events.json)、[Dogstack 合成資料集](../../fixtures/dogstack)和[預期輸出](../guides/incident-workflow.md#離線重播與驗收)涵蓋 C1 至 C6。 |
| CH-02 | [日誌來源](../../charlotte/logs.py)與 [ELK 測試](../../tests/test_elk.py)驗證唯讀請求、範圍、截斷、空結果與逾時。 |
| CH-03 | [Dogstack 解析器](../../charlotte/source.py)與 C4 驗證精確版本、回滾、並存、缺少快照及定位摘要。 |
| CH-04 | [調查流程](../../charlotte/workflow.py)、[CLI](../../charlotte/__main__.py)與[修訂保存](../../charlotte/store.py)經實際 CLI 受理、篩選和重試驗證。 |
| CH-05 | C5 與[流程測試](../../tests/test_workflow.py)驗證模型離線、跨案、重複補查、補查上限及逾時。 |
| CH-06 | [報告投影](../../charlotte/report.py)、C6 和 CLI 測試驗證案件與 repo 授權、客服檢視和模型遮罩。[重播測試](../../tests/test_replay.py)固定查核 C1 至 C6。 |

## Gateway 後續分工

| 任務 | 主責 | 依賴 | 產出與驗收 |
|---|---|---|---|
| CH-07 站點接線 | 部署整合、權限維護者 | Corgi 登記、資料擁有者 | 交付租戶、Project、Workspace 和 Agent 配置範例，列可共讀資料與案件私有資料，以兩個合成租戶重播 C9。 |
| CH-08 修訂與背景調查 | Workflow Agent、AI Agent | CH-04、CH-05、CH-07 | 新舊案件皆可讀。持久化原使用者、修訂與輪次，結果套用前核對修訂及證據；重播 C7、C8。 |
| CH-09 驗收與試點 | QA Agent、部署維運 | CH-08 | 重播 C1–C9 與停用演練，記錄重試次數、各段耗時、假設引用及客服與工程師可見差異。私有盲測由部署端保管。 |

### 背景調查驗證與交接

| 任務 | 本機交付 | 待整合或站點驗收 |
|---|---|---|
| CH-07 | [雙租戶站點設定](../../fixtures/gateway-site.json)記錄 Project、Workspace、Agent、角色與共讀快照版本。C9 核對案件、日誌、任務及結果隔離。 | 由站點核准 Corgi 登記與分配、密鑰範圍、登入身分映射、唯讀日誌索引與資料擁有者授權。 |
| CH-08 | [背景執行](../../charlotte/background.py)與 [Corgi v1 客戶端](../../charlotte/gateway.py)提供耐重啟送件、修訂與結果驗證，以及補查預留與去重。C7、C8 核對原任務延續、並行修訂、撤權及既有資料庫讀取。 | 由站點接上排程器與已驗證的 Worker 結果交付，確認截止時間執行與同版 skill。 |
| CH-09 | [本機測試](../../tests/test_background.py)記錄送件重試、來源與版本耗時、排隊與執行觀測、假設和客服檢視差異，並演練停用。 | PM 執行 C1–C9 完整整合。部署維運核准一個試點 Workspace，並在私有空間驗收停用、正式時效和盲測。 |

本機局部測試通過 9 項，包含 7 項背景流程與舊資料庫測試，以及 2 項既有補查回歸測試。C7 的合成時鐘記錄一次送件重試、排隊 2,000 毫秒、執行 3,000 毫秒，並驗證來源查詢與版本解析各自計時。

操作、重播命令與資料邊界見試點指南。[試點指南](../guides/background-investigation.md)

## 配合 Dogstack 重建（P3）

依據 `~/workspace/dogstack/docs/adr/0001-rebuild-on-postgresql-entity-relation-model.md` 與 `~/workspace/dogstack/docs/adr/0002-five-layer-access-control-with-audience.md`。全部任務依賴 Dogstack P1 完成；只用合成資料。

| 任務 | 主責 | 依賴 | 產出與驗收 |
|---|---|---|---|
| CH-10 合成資料集遷入 | QA Agent | Dogstack P1 | 將 C1–C9 需要的部署紀錄、快照、符號、錯誤碼與證據改寫為 Dogstack 新格式的合成資料集，並登記 Charlotte 的**消費系統**、**資料集**讀者與**用途**。驗收：以 Dogstack CLI 匯入後，可用 CLI 查回 C4 的回滾與並存部署紀錄、C1 的錯誤碼定位。 |
| CH-11 版本解析改寫 | Integration Agent | CH-10 | `DogstackResolver` 改用 Dogstack Python client 查部署紀錄與快照中繼資料，刪除對舊 `SnapshotIndex`／`resolve_deployment` 的引用。驗收：C4 重播輸出與改寫前逐欄相同；精確版本、回滾、並存、缺少快照四種狀態各有測試。 |
| CH-12 定位改由 Dogstack 提供 | Integration Agent | CH-10 | 錯誤碼與堆疊符號定位改查 Dogstack 關聯與證據；移除 Locator 型別、設定與 fixtures 定位段落。驗收：`rg Locator charlotte/ tests/` 無結果；C1–C6 定位摘要與改寫前一致；Dogstack 回「部分涵蓋」時報告列出缺口。 |
| CH-13 讀者身分與授權 | Workflow Agent | CH-11 | 由 Corgi 工具授權 metadata 建立讀者身分與固定用途，過期授權拒絕。驗收：C9 兩個合成租戶交叉讀取被拒；撤銷資料集讀者後下一次查詢即拒；無權限與查無資料回應不可區分。 |
| CH-14 整合驗收 | QA Agent | CH-11～CH-13 | 新增以本機 PostgreSQL＋合成資料集執行的整合測試，重播 C1–C9。驗收：既有測試全綠＋新整合測試通過，devlog 記錄命令與結果。 |

CH-11 與 CH-12 可平行執行。

本機 PostgreSQL 重播結果及 C4 欄位差異見 [P3 驗收紀錄](devlog/2026-12-11-dogstack-p3.md)。
