# Charlotte 報案與調查架構

[資料模型與案件狀態](data-model.md) · [API 與時序圖](interfaces.md) · [OpenAPI](openapi.yaml) · [索引交接](index-contract.md) · [部署與保存](../guides/operations.md)

第 8–13 批的[發版取證、故障定位與通報流程](fault-routing.md)依租戶啟用，預設關閉。

[AI 分析](analysis.md)依授權證據提供初判與建議回覆。[故障定位](fault-routing.md)依事件與傳播關係找出疑似來源，獨立於模型。責任目錄與班表提供窗口，客服確認後才由 Worker 投遞站內通報。見[同案操作](workbench.md#從客服報案到值班認領)。

本頁描述已確認的[新版需求](../requirements/spec.md)。[重建決策](../adr/0002-rebuild-service.md)允許捨棄舊程式與資料。[第 1 批](../tracking/devlog/phase-1.md)已交付 Go API、Worker、租戶身分與 Vue 登入工作台。[第 2 批](../tracking/devlog/phase-2.md)加入 LDAP、案件受理、工作流程、期限與異常關聯。[第 3 批](../tracking/devlog/phase-3.md)由 Worker 查詢獲准的[多座日誌](log-sources.md)，分開記錄入口和下游完整度。[第 4 批](../tracking/devlog/phase-4.md)接入 Bloodhound 成品與 Raggle，工程師按事件查證事發版本。[第 5 批](../tracking/devlog/phase-5.md)接入三種分析管道、受限補查、引用重驗與唯讀 MCP。[第 6 批](../tracking/devlog/phase-6.md)加入附件辨識、案例知識、通知外送、統計與保存期限。[第 7 批](../tracking/devlog/phase-7.md)補齊九畫面的鍵盤與窄螢幕操作、個人偏好、[正式部署](../guides/deployment.md)、觀測與復原。

```mermaid
flowchart TD
  UI["客服與工程師工作台 · Vue 3"] --> API["Go 案件 API · OpenAPI"]
  Other["外部客服系統"] --> API
  External["獲授權的外部 Agent"] --> MCP["MCP 唯讀工具"]
  MCP --> View
  API --> Cases[("PostgreSQL · 案件與背景任務")]
  Cases -->|領取待查任務| Runner["Go Worker"]
  Runner -->|調查身分與案件範圍| Logs["逐來源查詢與完整度檢查"]
  Logs --> A["ELK A"]
  Logs --> B["ELK B … N"]
  A --> Match{"能辨識同一筆操作？"}
  B --> Match
  Match -->|待補線索| Cases
  Match -->|已辨識| Events["事件時間線"]
  Events --> Resolve["事發版本與程式查證"]
  Resolve -->|Python client| DS["Raggle 部署歷程與 RAG"]
  Resolve -->|比對版本與清單| CG["CodeGraph 與同版證據"]
  CI["各服務 CI · Bloodhound 腳本"] --> DS
  CI --> CG
  CD["各服務 CD · 記錄實際部署"] --> DS
  Events --> Evidence["案件證據與缺口"]
  Resolve --> Evidence
  Evidence --> Cases
  KB["獲准的歷史案例"] -->|僅供參考| Filter["授權與遮罩"]
  Evidence --> Filter
  Filter --> AI["選定的模型或 Agent"]
  AI -->|要求補查| Check["範圍、去重與額度檢查"]
  Check --> Runner
  AI -->|原因假設| Verify["重驗修訂、候選、引用與讀權"]
  Verify --> Cases
  API --> View["依讀者權限提供摘要或技術證據"]
  View -->|查閱| Cases
```

## 案件服務與工作台

Go 後端負責[案件與系統異常](../adr/0001-cases-and-incidents.md)、調查、權限及對外 API。Vue 3 [工作台](workbench.md)使用 TypeScript 與 Vite。受理成功即可追蹤案號，使用者不必等候 ELK、知識庫或模型回應。

採 [Go 模組化單體](../adr/0009-postgresql-workers.md)。API 與 Worker 共用領域模型，可合併執行或各自部署。PostgreSQL 保存案件及任務進度，多個 Worker 可同時領取不同工作。送件與恢復都沿用原案、修訂、操作識別與目的地，避免因程序中斷而重複派工。

| 工作 | 服務提供的能力 | 畫面需區分的資訊 |
|---|---|---|
| 報案 | 受理描述與線索，保留事發時間、時區與受理時間 | 畫面追蹤碼、完整 Trace ID、畫面錯誤碼及說明 |
| 追蹤 | 查閱案件，指派、補件、記錄處理、回覆、結案及重開 | 人員處理進度與自動調查進度 |
| 關聯異常 | 讓多筆案件指向同一系統異常 | 共同問題與個別案件的回覆歷程 |
| 查證 | 提供候選、調查修訂、證據、分析與缺口 | 客服可見的內容與工程師可查證的來源 |
| 回覆 | 供人員確認建議回覆並記錄實際說明 | 初步研判、建議回覆與已回覆內容 |

## 對外介面與授權

| 介面 | 呼叫方向 | 能力 |
|---|---|---|
| REST API 與 OpenAPI | Vue 工作台與外部客服系統呼叫 Charlotte | 受理、補件、分派、處理、追蹤與管理。全部公開 HTTP 操作須有契約。 |
| MCP Server | 獲授權 Agent 呼叫 Charlotte | 第一版唯讀查詢案件摘要、候選、時間線、程式證據、歷史案例。沿用案件權限與稽核，無法直接查 ELK 或資料庫。 |
| A2A Client | Charlotte 呼叫外部 Agent 或經 Corgi 派工 | 發送已核准的分析內容並追蹤任務。派工本身不授予 MCP 讀權。 |

企業登入採 OIDC，整合 OAuth 2.0 授權。也可使用[受信任 LDAPS 目錄](../guides/ldap.md)或本機帳號。每個租戶各自管理 ELK、AI、知識來源及案件可見範圍。所有入口依登入身分、租戶、案件及操作核對權限，跨租戶共讀僅限資料擁有者明示的知識與版本。角色分工見[需求規格](../requirements/spec.md)。

## 調查介面

| 邊界 | 輸入 | 回傳 |
|---|---|---|
| [多座 ELK](log-sources.md) | 各來源授權範圍與時間窗，依線索選用完整 ID、前綴或錯誤碼。補查使用選定的完整 ID 或獲准的關聯識別。 | 事件來源、參照、時間、服務、識別碼、可用的版本提示，以及逐來源與整體查詢完整度。 |
| Raggle 轉接器 | 讀者與用途、服務、環境、事件時間、可用的實例與建置識別。 | 候選部署版本、可讀快照及其摘要、符號、錯誤碼關聯、檢索命中與缺口。 |
| 同版 CI 證據 | 已授權快照、服務、commit、快照內容摘要與對應建置清單。 | 可核對的呼叫關係及來源位置。無法配對時保留缺口。 |
| [歷史案例](../adr/0007-reviewed-case-knowledge.md) | 允許分享的範圍、去識別化的症狀與查證線索。 | 經人工確認且獲准分享的案例參照、過往原因與解法，與本案事實分列。 |
| AI 原因分析 | 遮罩後的事件與獲准的程式證據、證據代號、可用的補查種類。 | 附證據代號的假設、待補資料、查證建議或補查請求。 |

先核對人員是否可對該案發起調查，後端以[受限唯讀身分](../adr/0006-investigation-identity.md)逐來源取證，稽核記錄同時保留案號與原操作人。每次補查都重新驗證權限、時間窗及案件範圍。查詢已執行、超出部署端的次數或時間上限、證據已足夠時結束此輪。開啟來源連結時由來源系統再授權。原始日誌與密鑰留在部署端。

## 版本與檢索

1. [Bloodhound 提供的服務建置腳本](../adr/0003-versioned-evidence.md)產生同一 Git 版本的 Raggle v3 快照、CodeGraph 索引與清單。CD 另行登記實際上下線時間、環境、實例與產物。CI 完成時間無法代表部署生效時間。
2. Charlotte 以 `incident-analysis` 用途透過 Raggle 的 `resolve_deployment` 逐事件查版本。若並存版本無法區分或尚未產出快照，保留候選及缺口，不以最新版或預覽版填補。
3. 在授權的固定版本內，以 `get` 查堆疊符號，或用 `locate_error` 沿 `raises` 關聯查拋錯位置。接著用 `graph` 與同版 CodeGraph 核對關係，再以 `search` 混合檢索補充可能相關的操作與程式位置。靜態呼叫關係只代表可能路徑，實際有無執行須對照事件。
4. 讀取同版索引前核對服務、commit、清單及快照摘要。索引缺漏或不符時停用該份補充，保留原來的事件與已驗證的知識庫結果。

**定位範圍**　Bloodhound 開啟 `--incidents` 後可擷取特定 Java 拋錯與轉換。Charlotte 只用可讀的同版 `symbol → raises → error_code` 關聯定位拋錯點。遇到動態程式、缺少索引或讀權不足時保留缺口。

## 背景分析

[分析管道](../adr/0004-analysis-providers.md)由後台指定。後端可直接呼叫 OpenAI 相容端點，直接透過 A2A 派工，或先經 Corgi 探索專案內可用的 Agent 再透過 A2A 派工。連線、A2A 協定、名片與回條驗證由 [Rudy](https://github.com/kywk/rudy) 處理，授權、遮罩、引用核對與任務恢復由 Charlotte 負責。

三種管道一律遵循[取證順序與結構化分析契約](analysis.md)。摘要、事實、原因假設、疑似系統、影響範圍、支持與反對證據、待補資料、查證建議及客服回覆各自成欄。

案件修訂與分析結果分開保存。送件前記錄本次修訂、原使用者、候選、證據版本和分析管道。恢復時依原管道查件，套用前重驗權限、引用與修訂。過期結果不可覆蓋新調查。補查次數與截止時間跨修訂和輪次共用。
