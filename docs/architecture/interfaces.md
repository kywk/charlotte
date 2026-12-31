[English](../en/architecture/interfaces.md) | 繁體中文

# API 與整合指南

[OpenAPI 3.1](openapi.yaml) 定義 REST 方法、請求、回應與共用錯誤。所有路徑以 `/api/v1` 為基底。畫面和服務端使用同一份契約，不另維護前端專屬的案件狀態。

## 已實作的操作

| 入口 | 行為 |
|---|---|
| `POST /auth/login`、`POST /auth/logout` | 本機登入須提供 tenant、username、password。登入和所有使用 Cookie 的寫入帶 `X-Charlotte-CSRF: 1`，未帶回 403。登出使使用中的工作階段或 Bearer 失效。 |
| `POST /auth/ldap` | 與本機登入共用 Login 與 Session，須帶 CSRF 表頭。[LDAP 佈建](../guides/ldap.md)以目錄 URL 和帳號對應既有主體。 |
| `GET /auth/oidc/start`、`GET /auth/oidc/callback` | 以 tenant 選取已設定的租戶。瀏覽器完成企業登入後回到 Vue 的 `/auth/callback`，由前端以 code 和 state 呼叫 API，隨後清除網址參數。一次性流程綁定原瀏覽器，有效五分鐘。 |
| `GET /me` | 傳回 userId、tenantId、roles、teamIds 與 permissions。Cookie 工作階段有效八小時。整合端使用部署端預先授予的不透明 Bearer，權限取當下角色與權杖範圍的交集。 |
| `GET /teams`、`GET /systems` | 客服、工程師及其主管具 `cases:read` 資格，取得所屬團隊與團隊可見的系統。案件另核對團隊與系統。 |
| `GET /members`、`GET /members/{id}`、`POST /members`、`PATCH /members/{id}` | 須有 `members:manage`。管理員可將本租戶目錄中的身分加入成員、調整角色與團隊或停用。寫入帶操作鍵，更新另帶 If-Match。成功更新即撤銷該成員舊憑證。 |
| `POST /intake/parse`、`/drafts` | 解析訊息供確認。草稿可新增、查詢、整份替換、捨棄。只有原作者可存取。 |
| `/cases`、`/cases/summary`、`/cases/{id}` | 建案、清單及詳情。可依案號、摘要、外部編號、角色範圍內的團隊與承辦人、系統、優先級、狀態、進度與受理期間查詢。due 可用 first、resolution、overdue 篩選首次、處理或任一逾期。view 可用 mine、unclaimed、urgent、soon、overdue、reply 列出待辦，可與其他條件並用。summary 以相同條件回傳全部與各待辦的筆數，忽略 view。 |
| `/cases/{id}/actions`、`/cases/{id}/replies`、`/cases/batch-assign` | 依 allowedActions 操作。回覆另記實際時間、管道與人工確認。主管批次分派以每筆 version 個別回報結果。 |
| `/cases/{id}/investigations`、`/cases/{id}/investigations/{runId}` | 補件、確認候選及讀取歷次修訂。追問回答使用 `clues.callerAnswer`，保留原錯誤訊息。完整追蹤碼可直接查詢，前綴或錯誤碼需附事發時間。指定 candidateId 必須帶目前的 previousRunId 和 reason，不能同時補線索。 |
| `POST /cases/{id}/investigations/{runId}/retry` | 工程人員傳入 reason 及選填的 sourceIds，省略時補查全部缺漏來源。回 202，沿用原調查修訂與查詢額度。 |
| `GET /cases/{id}/similar` | count 為近 15 分鐘同系統同錯誤碼的其他可見未解案件數。impacts 另列本案或相似案件關聯的未修復異常及可見範圍。 |
| `GET /cases/{id}/fault-graph` | 依角色取得故障候選及信心，工程師可核對授權節點與傳播關係。 |
| `POST /cases/{id}/repair-checks` | 新追蹤碼與重測時間啟動同案新版本，回 202。讀取最新版調查的 repair.status。 |
| `POST /cases/{id}/analysis-feedback` | 依原始調查識別碼與分析輪次記錄系統、原因與人工判斷，回 200。兩個操作均須案件版本、操作鍵、案件讀寫與證據權限。 |
| `GET /cases/{id}/routing` | 預覽當班團隊、角色、有效期與升級時程。manual 為真時改由人工協調。 |
| `GET /routing/directory`、`PUT /routing/directory`、`PUT /routing/rotations` | 管理責任規則及輪班，兩者共用目錄修訂。 |
| `GET /cases/{id}/pages`、`POST /cases/{id}/pages` | 查閱通報或由客服帶預覽 token、理由與案件版本確認站內通知。已有未修復關聯時必填 `incidentId`，同異常同團隊待處理或已認領時不重送。 |
| `POST /cases/{id}/pages/{pageId}/claim`、`cancel`、`review` | 同一通報下的認領、撤銷及正確性裁定，使用通報版本。見[操作規則](../guides/operations.md#值班通報)。 |
| `/log-sources`、`/log-sources/{id}`、`POST /log-sources/{id}/test` | 管理員以 `sources:manage` 新增、查閱、PATCH 及停用[授權來源](../guides/operations.md)。連線測試只帶操作鍵和必要的授權表頭，回傳 ok、message 與 elapsedMs。 |
| `/incidents`、`/incidents/{id}`、`/cases/{id}/incident-suggestions` | 查閱團隊異常及關聯提示。status 可用 active 列出所有未修復的異常。工程角色可登記、更新、透過異常下的 cases 子資源確認或解除關聯。轉為 fixed 時通知關聯案件的承辦人。 |
| `GET /settings`、`PATCH /settings` | 管理員或客服主管可讀寫 calendar、transitions 及查詢限制 windowsMinutes、maxCalls、maxRounds、totalSeconds。分析管道 provider 僅具 `members:manage` 者可讀寫，null 表示停用，未獲部署核准時回 422。轉移規則可收緊特定來源與目標狀態的角色及理由要求。remindMinutes 為期限前的提醒時間。通知目的地、辨識、向量模型與保存天數同樣僅具 `members:manage` 者可讀寫，須在 `approved` 列出的核准範圍內。 |
| `POST /attachments`、`GET /attachments/{id}`、`/attachments/{id}/content` | 以 multipart 上傳到自己的草稿或可寫的案件，draftId 與 caseId 擇一。下載前重驗授權、掃描狀態與內容摘要。 |
| `POST /attachments/{id}/recognitions`、`GET /jobs/{id}` | 送出辨識並查詢結果。外部服務須帶 `allowExternal: true`。回傳的線索不會自動寫入案件。 |
| `/knowledge`、`/knowledge/{id}`、`/knowledge/{id}/reviews` | 由已解決或結案的案件提案，經具 `knowledge:review` 的其他人核准、駁回或撤回。帶 q 且未指定 status 時只搜尋已核准案例。 |
| `/notifications`、`/notifications/summary`、`/notifications/{id}/read` | 讀取自己的站內通知並標為已讀。summary 只回傳最近 200 則的未讀數與最新一則的識別碼，供定期更新。失去案件讀權後不再顯示。 |
| `/deliveries`、`/deliveries/{id}/retry` | 具 `members:manage` 者查看各管道的投遞與每次嘗試，重試失敗的外送。 |
| `/metrics`、`/metrics/cases` | 具 `metrics:read` 者依受理時間讀取統計與明細。兩者使用同一份計算，只列出有案件的區間。 |
| `GET /audit` | 具 `audit:read` 者依時間與資源查閱操作紀錄。 |

案件需 `cases:read`，寫入另需 `cases:write`。團隊範圍來自登入身分。受理會選擇可處理該系統的第一個所屬團隊（按識別碼排序），未指定系統時選第一個所屬團隊。ownerId 使用主體識別碼。個別案件的操作與補件使用目前 ETag 作為 If-Match。重送同一次寫入時保留原始內容、路徑、版本及操作鍵，變更內容或版本後請換新鍵。

調查詳情依角色提供候選與分階段完整度。工程端另須 `evidence:read` 才能看各來源狀態、時間窗、事件出處與關聯依據，重試還需寫入權。查詢中再補件回 409，額度耗盡回 429。來源版本或案件範圍改變時隱藏舊證據與研判，確認和重試回 409。以 previousRunId 加 reason 另起修訂可按現行範圍重查。

清單預設每頁 50 筆，上限 200。游標綁定資源、租戶、成員與權限，使用程序內的金鑰。API 重啟或換實例後若收到 `invalid_cursor`，從第一頁重新查詢。

### 附件與知識的限制

- 受理時的 attachmentIds 須連同 draftId 送出。未列入的草稿附件會清除。`DELETE /attachments/{id}` 可單獨刪除，限上傳者本人或主管，已結案回 409 `case_closed`。刪除後立即無法讀取，檔案由每小時的清除工作移除。
- 同一種辨識方式核准多個服務時須指定 providerId，否則回 422 `provider_required`。可選的服務列於 `GET /attachments/{id}/recognitions` 的 `providers`。
- `GET /attachments/{id}/recognitions` 列出最近 20 次辨識，由新到舊，另列出已核准的服務。`GET /jobs/{id}` 查詢單次結果。
- 案例撤回後重送原本的提案或核准請求會回 404。
- 重開前的事件若沒有日曆快照，統計以案件目前的日曆計算。

### 工程證據

讀取 `GET /cases/{id}/investigations/{runId}` 時，具 `evidence:read` 的成員可在完成且已選定的修訂中取得版本查證結果。每筆 `evidence` 的 `relatedIds` 指回事件，`at` 是事件時間。`deployment` 列出 commit、實例、產物、發行標記與區間。`ambiguous_version` 和 `snapshot_not_ready` 僅列部署候選。`location` 包含快照參照、內容摘要、檔名、行號和符號。無法查證時查看 `gaps`。客服檢視省略技術證據和查證缺口。

## 一次受理

以下請求使用受信任登入身分，帶本次受理生成的 `Idempotency-Key`。遇到內容不足仍可用描述建案。只提供完整 Trace ID 時由站點設定限制最大搜尋範圍。前綴、錯誤碼缺時間時先要求補件。完整與前綴同時輸入時須相符。

```json
{
  "systemId": "demo-portal",
  "description": "送出申請時顯示錯誤",
  "priority": "P2",
  "clues": {
    "tracePrefix": "ab12cd",
    "errorCode": "E-17",
    "occurredAt": "2026-12-23T14:03:00+08:00",
    "timeZone": "Asia/Taipei"
  }
}
```

`POST /cases` 回傳 201 和 ETag。下方只含受理當下可見的內容。進度查詢使用本案的 runId。

```json
{
  "record": {
    "id": "case-42", "number": "CS-1042", "version": 1,
    "summary": "送出申請時顯示錯誤", "priority": "P2",
    "status": "new", "progress": "searching", "runId": "run-1",
    "receivedAt": "2026-12-23T06:05:00Z", "updatedAt": "2026-12-23T06:05:00Z"
  },
  "events": [{"at": "2026-12-23T06:05:00Z", "action": "received"}],
  "nextStep": "正在查詢獲准的日誌來源。", "nextStepCode": "next_searching",
  "allowedActions": ["assign", "start"]
}
```

```mermaid
sequenceDiagram
  actor C as 客服
  participant W as 工作台
  participant A as Go API
  participant D as PostgreSQL
  participant B as Worker
  participant E as 獲准的 ELK
  C->>W: 確認線索
  W->>A: 受理與操作鍵
  A->>D: 同交易保存案件、歷程與任務
  D-->>A: 提交成功
  A-->>W: 201 案號、版本、調查識別
  B->>D: 領取租約
  B->>E: 平行搜尋可能入口
  E-->>B: 逐來源結果與完整度
  B->>D: 保存候選與缺口
  W->>A: 查閱本案進度
  A-->>W: 依當下權限回傳候選
  alt 有歧義
    C->>W: 補件或確認候選
    W->>A: 提交原修訂、線索和版本
    A->>D: 新調查修訂
  else 已確認
    B->>B: 追下游、查證事發版本與分析
  end
```

## 共同規則

- **身分**　企業 OIDC、LDAP 或啟用的本機登入建立工作階段，瀏覽器使用安全 Cookie 和跨站請求防護。整合端用 OAuth 2.0 Bearer。租戶由已驗證身分及有效成員關係決定，不能以請求本文變更。登入回呼驗證 state、nonce 與 PKCE。停權、撤權與登出後重驗。
- **重送**　契約標明的寫入使用同一意圖唯一的操作鍵。先驗權，核對原始鍵和內容，再判斷新操作的版本。相同請求依目前授權重現原案號或任務識別。異內容重用鍵回 409。相同請求仍執行中可回 409 並以同鍵再查。
- **版本**　要求 If-Match 的方法傳入讀取時的 ETag，例如 `"3"`。補件、確認及重試使用案件 ETag，異常與設定使用該資源的 ETag。批次分派逐案帶 version，逐筆回報結果。失敗項目不得破壞成功項目。
- **任務**　202 表示已受理，以回傳識別查詢。補件會建立新修訂。指定候選必須提供 previousRunId 並驗證歸屬。只重試仍缺漏、已授權的來源。進度可以先於模型結果顯示，結果過期時保留既有可見紀錄。
- **清單**　使用不透明游標與穩定排序，游標綁定租戶與篩選。查詢先做租戶及資源授權，再做計數、排名與分頁。搜尋條件、日誌及監測須遮罩追蹤碼與個資。統計以明細可重算為準。
- **錯誤**　Problem 回應包含 status、code、title 與 requestId。400 格式，401 未登入，403 禁止動作，404 不存在或無權察看，409 重送或狀態衝突，412 版本過期，422 無效線索或候選，429 查詢限制，503 暫不可用。已受理的跨來源部分失敗以調查內容呈現。
- **系統句**　服務端自行產生的句子除中文原文外，另附 `xxxCode` 與選填的 `xxxParams`。清單使用同順序的 `xxxCodes`，沒有代碼的項目為空字串。使用者輸入、AI 產出、日誌與舊資料沒有代碼。程式依代碼判斷，不比對中文。
- **檔案**　上傳須指向目前可寫的草稿或案件其中之一。先驗證實際格式、大小與掃描狀態，禁止未通過檢查的存取。認證或授權失效時拒絕下載、辨識及外送。下載採附件回應。
- **管理**　使用者只能選擇後端核准的服務與憑證參照。所有目的地均受站點限制，連線測試與管理權不可取得案件內容。設定更新驗證狀態轉移、期限、允許的來源、提供者必填欄位及上限。

## 個人偏好

`GET` 與 `PUT /api/v1/me/preferences` 讀寫目前成員在目前租戶的主題、清單欄位與儲存的篩選。網址不含成員識別，任何有效成員（含沒有案件權限的管理員）只能存取自己的一份。`theme` 仍為必填，工作台的主題改存瀏覽器，寫入時帶回原值。

- **版本**　未儲存過回版本 0 的預設值。`PUT` 整份取代，帶 `If-Match` 與 `Idempotency-Key`。
- **欄位**　`number`（案號）與 `summary`（摘要）不可隱藏。
- **篩選**　最多 20 組，名稱 1 至 50 字。只收系統、團隊、承辦人、優先級、兩種進度、逾期條件與受理起訖。起訖存絕對時間，套用舊篩選時不會隨日期移動。自由文字搜尋 `q` 可能含案號或追蹤碼，回 422。
- **收據**　操作收據只記「偏好已儲存」，不含篩選名稱與內容，重送時回目前的偏好。超過一天的舊收據在下次儲存時刪除。

## Agent 介面

| 方向 | 提供能力 | 邊界與結果 |
|---|---|---|
| 入站 MCP | `case_summary`、`case_candidates`、`case_timeline`、`source_evidence`、`search_cases_knowledge` | 驗證主體、租戶、目的與有效期限。案件工具帶 caseId，調查工具再帶 runId，取證帶 evidenceId。歷史查詢只取核准分享範圍。工具輸出遵循 REST 相同的資料投影。 |
| 出站直連 LLM | OpenAI 相容 Chat Completions | 由後端傳送遮罩後的證據包，回覆依 AgentResponse 驗證。 |
| 出站 A2A | 外部 Agent 或 Corgi 探索後派工 | 後端保存 messageId、目的地，取得任務後保存 task.id 並追蹤終態，從成果讀取結構化回覆。經 Corgi 的成果須通過執行回條驗證。無法判定是否受理時保留待確認。 |

### 唯讀 MCP

`POST /mcp` 採 [MCP 2026-07-28](https://modelcontextprotocol.io/specification/2026-07-28) 的 Streamable HTTP，每次請求獨立並回傳單一 JSON，不建立工作階段或 SSE。每個請求帶 `MCP-Protocol-Version`、`Mcp-Method` 及必要的 `_meta`，呼叫工具另帶 `Mcp-Name`，表頭須與本文相符。仍使用 `initialize` 的 2025-11-25 與 2025-06-18 用戶端也可連線。

| 工具 | 參數 | 另需範圍 | 內容 |
|---|---|---|---|
| `case_summary` | caseId | `cases:read` | 案件現況、處理歷程、關聯異常及下一步。不含聯絡資訊。 |
| `case_candidates` | caseId、runId | `cases:read` | 候選、已選定的操作與完整度。不觸發版本查證。 |
| `case_timeline` | caseId、runId | `cases:read`、`evidence:read` | 依時間排列的證據、來源狀態及缺口。不含 AI 研判，停用 AI 時仍可讀取。 |
| `source_evidence` | caseId、runId、evidenceId | `cases:read`、`evidence:read` | 時間線中的一筆事件、關聯、部署或程式位置。 |
| `search_cases_knowledge` | query，至多 200 字 | `cases:read` | 核准且可讀的歷史案例，至多 10 筆。結果只供查證方向，查無時回傳空清單及說明。 |

- **授權**　只接受 Bearer，忽略 Cookie。權杖須具代表用途的 `mcp:read`，成員須有案件角色。各工具在程序內執行對應的 REST GET，每次重驗到期、成員、團隊與來源範圍。`tools/list` 只列目前可用的工具。
- **拒絕**　憑證無效回 401，缺少範圍回 403，兩者都在讀取案件前判定。跨租戶、範圍外及不存在的識別碼一律回相同的 `not_found` 工具錯誤。參數不符或有多餘欄位時回 `invalid_arguments`。
- **稽核**　每次已驗證身分的工具呼叫寫入 audit_events，action 為 `mcp:` 加工具名，另記結果及成功讀取的資源識別。不記參數原文與回應內容。無法寫入稽核時回 503，不提供資料。

MCP 無寫入、任意日誌查詢及憑證讀取工具。直接或經 Corgi 委派均不隱含 MCP 權限。AI 送件、補查與驗證見[分析契約](analysis.md)。
