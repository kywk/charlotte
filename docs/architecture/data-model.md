[English](../en/architecture/data-model.md) | 繁體中文

# 案件資料模型與一致性

PostgreSQL 由 Flyway 管理。下列是邏輯模型與資料約束，實際 DDL 隨各批交付。每個租戶內的識別和關聯都帶 tenant_id，外鍵以租戶及識別碼共同核對。全域帳號只提供登入身分，成員資格決定每一個租戶的操作。

```mermaid
erDiagram
  TENANT ||--o{ MEMBERSHIP : grants
  PRINCIPAL ||--o{ MEMBERSHIP : joins
  TENANT ||--o{ CASE_FILE : owns
  CASE_FILE ||--o{ FAULT_PAGE : confirms
  ROUTING_VERSION ||--o{ FAULT_PAGE : authorizes
  FAULT_PAGE ||--o{ FAULT_DISPATCH : escalates
  CASE_FILE ||--|{ CASE_EVENT : records
  CASE_FILE ||--o{ INVESTIGATION : revises
  CASE_FILE ||--o{ ATTACHMENT : holds
  CASE_FILE ||--o{ INCIDENT_CASE : links
  INCIDENT ||--o{ INCIDENT_CASE : groups
  INVESTIGATION ||--o{ SOURCE_QUERY : searches
  LOG_SOURCE ||--o{ SOURCE_QUERY : answers
  INVESTIGATION ||--o{ CANDIDATE : finds
  CANDIDATE ||--o{ EVIDENCE : explains
  INVESTIGATION ||--o{ ANALYSIS : requests
  ANALYSIS ||--o{ CITATION : cites
  EVIDENCE ||--o{ CITATION : supports
  CASE_FILE ||--o{ KNOWLEDGE_REVIEW : proposes
```

## 寫入責任與約束

- [V11](../../db/migration/V11__routing.sql) 依租戶共用修訂，規則與輪班寫入新版本。[V12](../../db/migration/V12__fault_pages.sql) 連結通報、目錄修訂與工作。案件或共用異常每個團隊限一筆未結通報。刪案連帶刪除通報與各級投遞。[V13](../../db/migration/V13__page_reviews.sql) 保留主管裁定、時間和身分，未裁定為空值。

| 模組 | 主要紀錄 | 必要約束及查詢 |
|---|---|---|
| 身分 | 租戶、帳號、外部發行者與 subject、成員、角色、團隊、服務身分 | 外部身分以發行者和 subject 唯一識別。成員狀態、權限版本與工作階段分開。禁止依同名或 Email 自動合併。 |
| 受理 | 私人草稿、案件、案號、線索、聯絡資料、優先級、應用、承辦、狀態、版本 | 案號租戶內唯一。時間保存原始輸入、時區與 UTC。常用索引涵蓋團隊、狀態、期限、更新時間與穩定識別。草稿轉案只可成功一次。 |
| 處理 | 案件事件、實際回覆、期限、日曆版本、暫停區間、歷程 | 事件序號在案內唯一。保留操作人、時間、理由、前後狀態。回覆有實際聯絡時間及管道。 |
| 異常 | 系統異常、修復進度、案件關聯 | 同一對關聯不可重複。共用摘要不附其他案件個資。修復不批次結案。 |
| 調查 | 修訂、線索快照、來源設定版本、候選、選定依據、額度與收據 | 案號加修訂唯一。每案只指向一個目前修訂。備註、指派與 SLA 變動不使取證無故失效。 |
| 日誌與證據 | 逐來源查詢、事件參照、跨系統關聯、版本摘要、程式位置、缺口 | 查詢鍵含租戶、案、修訂、來源版本、時間窗與條件摘要。事件保留來源、索引、文件識別。證據只能引用所屬候選與版本。 |
| 分析 | 分析輪次、管道版本、訊息與外部任務識別、結果、引用、補查請求 | 每輪記錄原操作人及送件證據集合。只允許同修訂內的引用，套用時重驗版本與讀權。 |
| 背景工作 | 操作鍵、任務、租約、重試時間、通知待送與收件狀態 | 操作鍵按租戶、主體、操作範圍唯一。按狀態及可執行時間領取。通知按事件、收件人與管道去重。 |
| 知識與檔案 | 案例提案、核准版本、分享範圍、向量、附件、衍生文字 | 向量與原文綁同一核准版本及期限。檔案只持有不透明儲存鍵，草稿及案件分別驗權。 |
| 設定與稽核 | 站點、來源、管道、限制、保存政策、操作人、結果、稽核參照 | 憑證只保存受控參照。稽核限專用讀權，保存必要中繼資料，排除原始附件、日誌、模型輸入及密鑰。 |

[V5](../../db/migration/V5__investigations.sql) 的 `log_sources` 以租戶及來源識別分隔設定，僅存憑證參照。`investigations` 保留發起成員版本、團隊與系統範圍、來源版本、查詢額度及報告。人工選取時沿用看過的入口結果，新線索只繼承已用額度。`investigation_queries` 依調查、工作、租約世代與序號記錄每個來源的條件摘要和結果狀態。歷史修訂讀取時重新核對範圍。

第 4 批起，`deployment` 和 `location` 在工程師讀取完成的修訂時按當下權限產生，透過 `relatedIds` 指向該版事件。保留原始日誌參照，不把授權可能變動的程式證據寫入報告。

[V6](../../db/migration/V6__analyses.sql) 的 `analyses` 每輪一列，綁定調查修訂、發起成員版本、當時管道設定及訊息識別。`packet` 是遮罩後的送件內容，`manifest` 保存代號對應的證據識別、種類與內容摘要，不含程式位置原文。送出前先把狀態寫成 `unknown`，之後只查件，不再送出同一訊息。結果保存代號，讀取時依當下授權重新核對摘要後才換回證據。`investigation_queries` 新增案件識別，並以唯一索引阻擋同案重複補查。選用的管道存於 `case_policies.settings.provider`，未設定即停用分析。

[V7](../../db/migration/V7__operations.sql) 加入附件、案例知識與通知。`attachments` 屬於一份草稿或一件案件，到期或草稿捨棄後待刪檔，刪除成功才記 `purged_at`。`recognitions` 沿用分析輪次的作法，送出前先寫 `unknown`。`articles` 與來源案件分開保存，離開核准狀態時資料庫禁止留下向量。`embedding_ref` 記錄模型與維度，不同模型的向量不互相比較。`notifications` 依事件鍵與收件人去重，`deliveries` 與 `delivery_attempts` 記錄各管道的每次嘗試。受理與重開事件保存當時的工作日曆，供統計重算前幾輪期限。

[V8](../../db/migration/V8__release.sql) 加入 `preferences`，每位租戶成員一筆，保存主題、清單欄位與儲存的篩選，不含自由文字搜尋。`jobs.traceparent` 保存排入工作時的 W3C 追蹤內容，只有隨機識別值。取捨見 [ADR 0011](../adr/0011-release-preferences-and-telemetry.md)。

[V9](../../db/migration/V9__upkeep.sql) 為 `operation_keys` 加入收據內識別碼的索引。清除到期資料時據此找出提及該筆資料的收據，不必逐筆掃描全文。

[V10](../../db/migration/V10__pending_uploads.sql) 加入 `pending_uploads`。寫入附件檔案前先提交一筆，附件入庫或檔案移除後刪除。中途終止時保留，供清除工作找出孤兒檔。

## 工作流程

```mermaid
stateDiagram-v2
  [*] --> New : 受理
  New --> Queued : 分派
  New --> Working : 客服自行處理
  Queued --> Working : 認領
  Working --> Queued : 轉派
  Working --> Waiting : 請求補件
  Waiting --> Working : 補件
  Working --> PendingReply : 提交處理結果
  PendingReply --> Working : 退回查證
  PendingReply --> Resolved : 確認解決並記錄聯絡
  Resolved --> Closed : 人工結案
  Closed --> Working : 附理由重開
```

預設流程可依租戶設定啟用的轉移、操作角色與理由要求。補件可從受理時開始，等待線索的案件可直接進入待補資料。調查進度不推動結案。客服可自行處理或轉派，工程師提交處理後回客服，結案須已記錄本輪實際聯絡。重新開啟保留原歷程，新一輪不能沿用舊回覆結案。

- **兩個版本**　案件的 version 用於避免並行認領或編輯覆寫。調查的 revision 隨有效線索、候選或來源範圍變更遞增，沿用歷史可讀修訂。重試同查詢不新增案件。
- **原子受理**　在同一交易寫入操作鍵、案件、第一筆事件、期限及必要的待查任務。交易失敗不派工。重送同鍵同內容回原結果，同鍵異內容拒絕。外部呼叫不持有資料庫交易。
- **領取與恢復**　Worker 短交易鎖定可執行工作並略過已鎖列，以租約世代防止過期者寫回。已受理的外部任務沿原身分查件。送出後結果不明時先核對受理狀態，不能安全重送就標記待確認。補查先預留額度，再存收據，並行也不得超支。
- **通知**　處理事件和待送通知同交易保存，投遞時複核收件權限。外部投遞可能重複，以事件識別供收件端去重。暫時錯誤退避重試，超限可人工查看及重試。對外回覆僅由人員確認，通知不等同回覆。
- **期限**　以受理時間、優先級和日曆版本計算兩個期限。首次人工回覆停止首次計時，解決停止處理計時。待補暫停依政策分別扣除有效工作時段，轉派不重置。重開另記處理區間。已逾期紀錄不因換人或調整設定而消失。
- **統計**　依租戶與可讀範圍過濾。以案號計回報，以異常識別計故障。各期限達標率分母為期間內該期限已到或已完成的適用案件，分子為按時完成者。另列未到期、未配置及重開件數。處理時間扣除適用暫停區間，提供回查明細。
