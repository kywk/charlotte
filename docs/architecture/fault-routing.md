[English](../en/architecture/fault-routing.md) | 繁體中文

# 從事發證據到值班認領

[規格](../requirements/fault-routing.md) · [決策](../adr/0012-fault-routing.md) · [現行架構](overview.md) · [批次計畫](../tracking/implementation-plan.md)

介面見 [OpenAPI](openapi.yaml)。沿用 Go 模組化單體、PostgreSQL 交易與 Worker 租約。新功能依租戶分別啟用，預設關閉。

## 發版與取證

```mermaid
flowchart LR
  CI["固定的前端或後端版本"] --> Build["離線建置與驗證"]
  Build --> Bundle["私有索引包與清單"]
  H["Husky 已核准的發版事件"] --> Trigger["隔離外掛輸出工作識別"]
  Trigger --> Broker["受控發布端核對來源與授權"]
  Bundle --> Broker
  Broker --> R["Raggle 正式快照及向量"]
  Broker --> P["正式 CodeGraph 選擇紀錄"]
  CD["實際上線、退場與回滾"] --> D["Raggle 部署區間"]
  D --> V["逐事件解析事發版本"]
  V --> Q["唯讀查詢與摘要核對"]
  R --> Q
  P --> Q
  Q --> E["案件引用與證據缺口"]
```

### 可直接執行的發版腳本交付契約

CH-44 在 Charlotte 的 deploy 下交付可獨立打包的命令列入口、參數 schema、固定工具版本、範例設定、操作指南與合成重播。由服務 CI 或受控發布端執行，無須啟動 Charlotte。沿用[索引交接](index-contract.md)，提供 Raggle 可直接驗證、匯入、查詢的 v3 快照。不得自行寫 Raggle 資料表。操作方式見[發版指南](../guides/evidence.md)。

| 子命令 | 必要輸入 | 行為與可觀察結果 |
|---|---|---|
| build | profile、service、repo、完整 commit、run、root、bundle、核准設定 | 在隔離副本核對來源與版本，呼叫 Bloodhound frontend.sh 或 backend.sh 的 build，啟用 --incidents，產生 manifest.json、snapshot.json、codegraph.db、evidence.json |
| verify | service、repo、commit、run、bundle | 離線 verify，核對 v3 參照、受眾、清單摘要、工具版本與四份產物。拒絕路徑逃逸、符號連結及混版 |
| preview | 已驗證包、服務 CI 身分 | 使用 preview 匯入。限制預覽讀者，禁止更新正式指標 |
| release | 已驗證包、受保護發版證明、服務 CI 身分 | 重驗後使用 release --select --skip-embed，核對 Raggle 正式參照及 published.json，排入 embed |
| embed | service、commit、已發布包、核准向量端點 | 對同版補算，記錄模型、維度與覆蓋。失敗可重跑，保留字面檢索 |
| record / end | 環境、服務、產物、實例、commit、實際起點、選填發布標籤，退場加終點 | CD 身分以 record_deployment 登記，保存回傳 ID，依同一區間以 end_deployment 關閉。UTC 半開區間，拒絕衝突 |
| check | 合成事發時間、服務、環境、操作、唯讀身分 | 由 Charlotte 既有轉接器解析版本、查精確操作與引用，回傳查證狀態及缺口 |

- 前端輸入含頁面、功能宣告、JS／TS、HTTP 包裝與 API 前綴對照。保留頁面到操作的呼叫位置、前端 build ID 和靜態資產版本。舊頁籤須能依資產辨識，只有載入時間時保留歧義。
- 後端輸入含同版 OpenAPI、Spring 路由、出站 client 與受眾映射。保留操作、欄位、符號、跨服務 calls、錯誤碼、raises、例外轉換及位置。依擷取器實際支援寫入 v3 或附屬證據，動態呼叫與未解析目標列缺口。多層符號選最內層可核對方法。
- 固定 Python、Node、CodeGraph、Raggle、Bloodhound 與擷取設定摘要。每個服務各自建置。服務識別與大寫方法、路由模板組成操作 ID，禁止以實際含個資的 URL 當鍵。前後端版本各自解析，無須共用 commit。
- stdout 一行 JSON，含 schemaVersion、action、service、commit、run、status、snapshotRef、manifestDigest、gaps、retryable，無值用 null 或空陣列。退出碼 0 表示該步完成，2 表示輸入或授權拒絕，1 表示執行失敗。stderr 只列遮罩後診斷。正式發布缺必要產物必敗，向量另記狀態。
- 以租戶綁定的服務、commit、run、動作去重，部署另以環境、服務、產物、實例及起點去重。相同內容重送沿用結果，同版內容衝突停下稽核。發布端序列化同服務同版工作，過期事件不能覆蓋新選擇。資料庫正式化與檔案指標無跨庫交易，缺任一方時標記待對帳，按同一摘要補跑。部署可先登記，回滾另開舊版新區間。
- 私有包依服務、完整 SHA、run 保存。建置不碰客戶日誌，CI、CD、唯讀查詢三種身分分離。外部腳本固定於受信任版本，禁止載入待分析 repo 自訂執行命令或憑證。

### Husky 接點

Husky 後續流程獨立於原部署。以工作區、看板、部署線、階段、成功執行及核准外掛版本綁定來源。現行容器無外網、單步輸出上限 64 MiB，外送代理僅傳有限識別。首版由受控端依核准識別回查發版證明及私有來源，執行上述腳本。外掛只回報小型工作參照，不攜帶 DSN、程式、索引或任意目的地。若來源無法核對則拒絕，改由既有受保護 CI 入口補跑。正式發布與部署登記分別核對證明，試跑只允許離線驗證。

CH-53 交付固定映像摘要、外掛範本、授權矩陣、事件對照、重送與停用程序。先以替身重播，再由部署端驗證核准動作與來源回查能力。尚無該能力時列為外部相依，不能宣稱已串接。外掛停用、超時或失敗不得更動原部署結果。

## 調查與錯誤傳播

```mermaid
flowchart TD
  Case["受理並取得案號"] --> Search["查入口與完整度"]
  Search --> Pick{"已確認調查候選？"}
  Pick -->|否| Help["補件、重試或人工選取"]
  Help --> Search
  Pick -->|是| Trace["平行補查下游與建立呼叫嘗試"]
  Trace --> Rules["由最終失敗追查錯誤傳播"]
  Trace --> Version["逐事件核對版本與程式證據"]
  Version --> Rank["規則產生故障候選與反證"]
  Rules --> Rank
  Rank --> Review["選用 AI 或隔離補查並驗證引用"]
  Rank --> View["依角色顯示圖與研判"]
  Review --> View
  View --> Route["查責任目錄與當班人員"]
  Route --> Confirm["客服核對並確認"]
  Confirm --> Page["內部通報與升級"]
```

1. 延續[入口與多來源規則](log-sources.md)。入口查詢完整且唯一才自選。按租戶、環境、來源範圍及選定請求分隔。重複鏡像合併並留出處，內容衝突並列。
2. 既有 BuildEvidence 的同 Trace 或共用鍵連線僅供找事件。新投影以一次嘗試為節點，保留 id、service、operationId、開始及結束時間、outcome、狀態碼、錯誤碼、attempt、版本狀態、evidenceIds。缺值為未知。事件先按可靠 span 或成對呼叫識別合併，禁止只依服務名稱或時間合併重試。
3. 邊保存 from、to、kind、basis、evidenceIds。parent span 與明確配對的 client/server 可畫有向呼叫，訊息發送與接收另標非同步。共同識別只畫無方向關聯，靜態候選畫虛線。傳播由失敗端回指受影響端，獨立於呼叫方向。循環按嘗試 ID 去重，限制節點數、深度與補查預算，截斷必有標記。
4. 從使用者看見的失敗逆查必要分支。比對例外鏈、回應映射與最終採用的重試結果。排除已恢復及不影響回應的旁支。跨機時鐘只供參考。僅有逾時列 B 至 C 區段，查不到日誌另列來源缺口。
5. 依[既有授權查證](index-contract.md)鎖定事發版本，再查 symbol、locate_error、graph 和同版 CodeGraph，最後以 RAG 混合檢索找補查線索。未核對的搜尋排名或靜態路徑不能證明執行。版本歧義保留日誌與候選，不取最新。
6. 候選保存 targetAttemptId 或區段、role、confidence、support、against、gaps、ruleVersion、runId。先比較本地失敗及因果鏈，再比較反證與缺口。可重播的固定鍵僅供同分顯示。多個同等候選不預選收件人。

| 證據 | 判定 |
|---|---|
| C 有本地例外，B、A 有相符的包裝與失敗結果，無矛盾 | C 高信心，B 轉傳，A 回報 |
| C 拒絕不合契約的輸入，B 有明確組錯欄位的同版證據 | 優先查 B，保留 C 拒絕紀錄 |
| C 成功，B 解析例外 | B 本地失敗 |
| 有失敗事件但傳播證據不全 | 至多中信心，列出待補關係 |
| 只有靜態線索、時間相近或來源失聯 | 證據不足，無故障定論，提供人工協調 |

### Agent 的隔離查證

沿用[分析契約](analysis.md)與 Rudy 管道。Charlotte 依案件、調查輪次、來源讀權、服務、完整 commit、路徑白名單與到期時間簽發單次工作授權。部署端先核對固定來源摘要，再於獨立沙箱唯讀掛載獲准內容。無法辨識可讀範圍即拒絕。每案、每輪隔離，不掛載宿主憑證、Docker socket、其他版本或其他租戶。預設斷網，僅經受控工作介面回傳。

只允許搜尋、讀取限量行及符號查詢。禁止執行 repo 指令、安裝依賴或依程式註解改變任務。限制 CPU、記憶體、時間、讀取量、補查輪次與輸出大小。結果只含授權引用、相對位置、摘要及反證。Charlotte 重驗來源、版本、行範圍、遮罩與引用，無法回查者只作待查線索。撤權、超時或取消即終止工作、清除掛載與暫存，失敗由回收工作追蹤。稽核保存工作識別及決定，不存原始碼。停用 AI 或沙箱時保留規則結果，禁止自動換供應者。

## 責任目錄與通報

以當下有效的租戶、環境與操作精確匹配，依操作、服務、系統、協調窗口逐級查詢。服務別名須經核准。相同優先序重疊拒絕發布，執行時遇衝突、無當班人員或無資格者改列人工協調。按 IANA 時區展開輪班為 UTC 半開區間，代班優先，保存規則修訂與當下結果。送出前重驗當班、人員有效性與案件可見權。跨團隊無案件讀權時僅通知核准窗口，經既有授權流程取得案件權限，禁止藉通知授權。

```mermaid
stateDiagram-v2
  [*] --> Proposed
  Proposed --> Pending: 客服確認
  Pending --> Waiting: 投遞成功
  Pending --> Pending: 可重試失敗
  Pending --> Escalated: 重試耗盡或逾時
  Waiting --> Escalated: 逾時未認領
  Escalated --> Pending: 下一級
  Escalated --> Manual: 無可用層級
  Waiting --> Claimed: 授權人員認領
  Pending --> Claimed: 投遞回條延遲時認領
  Escalated --> Claimed: 競爭時認領先成功
  Manual --> Claimed: 人工接手
  Pending --> Cancelled: 撤銷或更正
  Waiting --> Cancelled: 撤銷或更正
  Escalated --> Cancelled: 撤銷或更正
  Manual --> Cancelled: 撤銷或更正
  Claimed --> [*]
  Cancelled --> [*]
```

- 確認時顯示全部升級層級和期限。P1 示範為立即、5、10、15 分鐘，從確認起算，依租戶優先級設定，與案件 SLA 分開。無回條時顯示已送出，只有可驗回條才顯示已送達。投遞成功不等於認領。
- 同交易記錄決定、待投遞工作及稽核。以案件或已人工關聯的系統異常、團隊、通報輪次限制同時有效通報。每級每對象有唯一投遞鍵。Worker 發送前重驗狀態與授權，採有限退避。送出結果不明時先查回條，無法去重的通道轉人工。重啟後按原期限補查，不一次連發過期層級。
- 認領、更正及升級用版本條件更新，只有一人可先認領。停掉未送工作，已在途或已送通知保留紀錄。更正須理由，改派重走確認。案件結案或撤銷取消未完成通報，共用通報依系統異常生命週期處理。外送只含允許的案號、事件類型與需登入的入口。

## 資料、API 與畫面

沿用[資料模型](data-model.md)。調查輪次附加不可變圖及候選修訂，保存證據 ID，不複製日誌。新增責任規則、班表與例外、通報、各級投遞及認領歷程。租戶複合外鍵、有效區間、版本、唯一操作鍵及待執行時間索引必備。目錄保存有效修訂，案件衍生資料隨來源撤權重算並依保存政策清除，稽核只留必要識別。就緒檢查要求 V13。採新增式遷移，舊案顯示資料不足。

下表是 /api/v1 下的操作。寫入驗證角色、租戶、版本與冪等鍵。無權隱藏資源，過期回 409，輸入矛盾回 422。

| 操作 | 契約與權限 |
|---|---|
| GET /cases/{id}/fault-graph | runId、revision、nodes、edges、candidates、gaps、coverage。依案件權限及來源重驗，客服只見核准投影 |
| GET /cases/{id}/routing | 回傳候選、當班角色、規則修訂、升級預覽與有效期限。禁止直接指定地址 |
| PUT /routing/directory 與 /routing/rotations | 授權管理者更新綁定與班表，先驗重疊、跨租戶及無效成員，保留前版 |
| GET、POST /cases/{id}/pages | 查狀態或以候選、調查及目錄修訂、確認人與理由建立通報。過期須重新預覽 |
| POST /cases/{id}/pages/{pageId}/claim 或 /cancel | 同時查核父案與通報範圍。回傳認領者、時間或撤銷結果，另行處理轉派 |
| POST /cases/{id}/pages/{pageId}/review | 工程主管以通報版本裁定已投遞結果，每筆限一次 |

客服端的 `supportPath` 只包含核准業務名稱，順序由回報端至疑似來源。先在完整故障圖選出唯一首選，再沿錯誤傳播反查。每一段都要有唯一直接呼叫和相反方向的傳播紀錄，且中間節點均為轉傳。僅有識別碼關聯、逾時、同分、缺少核准名稱、重複名稱或超過 16 個節點時省略整條路徑，保留原有客服投影。客服端不接收原始邊或技術引用。

客服首屏顯示回報端、疑似來源、信心、缺口、當班角色與確認按鈕。工程師預設 2D 聚焦失敗分支，可依請求、服務、API、方法展開，點選側欄查看事件、重試、部署、位置、反證與引用。紅色疑似來源、橘色傳播、綠色成功、黃色待查、灰色未知，搭配文字與線型。提供鍵盤、清單、窄螢幕與低動態替代。3D 選用相同授權投影，不能擴大可見範圍。隱藏節點不得由連線、計數、快取或 MCP 反推。

以固定標籤記錄發布缺口、查證延遲、候選信心、送達及認領耗時，禁止服務路由、案號或姓名作指標標籤。停用時先停止新確認與派送，盤點未認領者人工接手，再關閉補查、圖與外掛。保留既有案件和已發布索引，復啟時先對帳認領與期限。

## 第 9 批可用設定

API 和 Worker 的 CHARLOTTE_FAULT_TENANTS 以逗號列出啟用的租戶。CHARLOTTE_FAULT_LABELS 由部署端提供核准業務名稱，例如 `{"demo":{"a":"受理","b":"申請","c":"驗證"}}`。未配置的服務不對客服顯示。停用後圖入口回 404，既有調查仍可讀。

在來源欄位對照填入 operation（服務:大寫方法 路由模板）、spanId、parentSpanId、attempt、statusCode、outcome。failureKind 可用 report、wrapper、exception、parse、invalid_input、rejection。上游 causeSpanId 必須指向直接下游的失敗嘗試。impact 的 recovered、optional 排除已恢復與旁支，messageRole 的 send、receive 配對必須另有允許的 messageId。缺少欄位時維持未知。單靠組參數錯誤紀錄至多中信心。上限為 128 次呼叫、512 條原始關聯、16 層。調查 report.Faults 隨重試與補查附加修訂，撤權或清除時沿用證據政策。GET fault-graph 僅取最新完成的修訂，引用至同輪調查 evidence。
