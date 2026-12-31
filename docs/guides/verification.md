[English](../en/guides/verification.md) | 繁體中文

# 批次驗收指南

以[合成矩陣](../requirements/acceptance.md)的公開結果為驗收依據。測試環境與全部產物放在執行主機的 `~/workspace/tests/charlotte/<批次與任務>/` 或隔離工作樹，先核對實體路徑。不要把目前專案的 workspace 捷徑誤認成測試副本。設定 TMPDIR、HOME、工具與瀏覽器快取、資料庫目錄、容器 bind mount、建置及報告輸出。

## 清單與統計回歸

先執行 [README 快速開始](../../README.zh-TW.md#快速開始)與[本機檢查](local-development.md#2-常用測試與建置指令)。前端時間與分類測試在 Playwright 的 Node 環境執行，版面案例攔截 API 並讀取正式建置。設定 `SCREENSHOTS` 為隔離副本下 `.local/screens` 的絕對路徑即可核對各尺寸。

另用空庫遷移至 V13，設定下方整合驗收所需的 `CHARLOTTE_DATABASE_URL`、`CHARLOTTE_BIN`、`CHARLOTTE_BROWSER=1` 與 Chrome。建置內嵌執行檔後，在副本根目錄依序執行。

```sh
go test -run '^$' -bench '^BenchmarkWorked$' -benchmem -cpu=1 -count=3 -benchtime=300ms ./internal/sla
go test -count=1 -tags integration -parallel 1 -v ./tests/service -run '^Test(C37|MetricDates|AuditTrail|MetricsWorkbench|ContinuityWorkbench|AccessibilityWorkbench|OperationsWorkbench)$'
```

工時基準只測預設全天候日曆，記錄各跨度中位數與配置次數。C37 從明細核對彙整，清單另驗跨頁認領、數量故障重試與慢查詢。這些局部結果不代表完整矩陣或試點 P90。

## 第 16 批多人報案與共同異常

依下方隔離副本與空庫方式準備 V13、內嵌前端和 Chrome，設定 CHARLOTTE_DATABASE_URL、CHARLOTTE_BIN、CHARLOTTE_BROWSER=1。使用合成資料重播 C64–C66，通報測試另涵蓋 C54–C56。

```sh
go test -count=1 -tags integration -parallel 1 -v ./tests/service -run '^Test(CaseFormsWorkbench|SimilarReports|FaultPagesC54C56|SharedIncidentWorkbench)$'
```

只錄製三案交接時，安裝與前端鎖定版 Playwright 相容的 FFmpeg，將 CHARLOTTE_FILM 指向隔離工作樹內的 .local/film 絕對路徑，單跑 TestSharedIncidentWorkbench。錄影模式會延長模擬模型等待時間並在畫面下方加上角色說明。產物 Charlotte.webm 不入版控。

## 第 15 批研判與修復驗證

依[評測說明](../../tests/evaluation/README.zh-TW.md)重播合成答案並確認反例會被拒絕。C62–C63 沿用下方隔離副本、V13 空庫、內嵌前端執行檔、CHARLOTTE_DATABASE_URL、CHARLOTTE_BIN 與 CHARLOTTE_BROWSER=1。使用 Chrome 時設定 PLAYWRIGHT_CHROMIUM_CHANNEL=chrome。

```sh
go test -count=1 -v ./tests/evaluation
go test -race -count=1 ./internal/cases -run TestRetestRequiresFreshPositiveEvidence
go test -tags integration -count=1 -parallel 1 -v ./tests/service -run '^Test(CaseFormsWorkbench|RepairCheck|RepairWorkbench)$'
```

確認錯誤追蹤碼、重複操作、跨團隊、過期版本與分析輪次均受控。回訪前以工程師身分核對原始初判、重測及原因，再以客服身分確認未取得技術回饋。真實模型盲測與主管裁定另外記錄。

## 第 1–7 批完整重播

沿用下節的空庫、工具與隔離條件。使用 Bloodhound `81598e5`、[versions.sh](../../deploy/versions.sh) 指定的 Raggle commit 的隔離工作樹，設定 `BLOODHOUND_CHECKOUT` 和 `RAGGLE_CHECKOUT` 為實體絕對路徑。準備 Python 3.12 以上、Raggle CLI 與套件、CodeGraph、JDK 21，並依 Raggle 鎖檔安裝 Nuxt 擷取器。用獨立的 PostgreSQL 16 測試叢集提供 pgvector 及 pg_trgm，將可建立測試資料庫及角色的連線設定放入 `RAGGLE_TEST_DSN`。禁止連向共用環境。

所有工作樹、HOME、TMPDIR 和快取都放在實體 `~/workspace/`，容器資料只綁定該處的測試目錄。在全新的 Charlotte 隔離工作樹執行下列一項即可完整重播第 1–7 批。

```sh
python3 -B -m fixtures.raggle.versions bash deploy/check.sh
```

[合成發布](../../fixtures/raggle/versions.py)建立隨機資料庫與最小權限讀者，從 Bloodhound 建置與正式發布兩個服務，另選一次同版預覽。管理連線不傳給產品。啟動 [API 整合測試](../../tests/service/versions_test.go)和[瀏覽器案例](../../web/e2e/versions.spec.ts)，再核對版本並存、實例、關聯缺失、錯配與撤權。程式離開時會清除臨時發行目錄、資料庫與測試登入角色。查詢端可單獨執行同一 Python 模組而不帶後方命令。完成後依下節清理 Charlotte 與另建的專用 Raggle 容器、資料目錄及工作樹。

`TestVersionEvidence` 也由這項重播執行。預設整合測試不含它，因此[每次部署前都要補跑](deployment.md#部署前補跑版本查證)。

要驗證 Compose 映像內的轉接器時，設定 `CHARLOTTE_TEST_IMAGE=charlotte:<版本>-versions`，同一套案例會改在唯讀、無特權的容器內查證。

C38 的還原案例會在本機 Docker 的測試資料庫內執行 `pg_dump` 與 `pg_restore`。瀏覽器案例一律連到內嵌前端的執行檔，單獨執行時須先 `npm run build`，再以 `-tags embedweb` 建置。安裝方式另依[部署指南](deployment.md#驗收發布包)驗收。

第 5、6 批的模型、Agent、辨識、向量、郵件與 Webhook 使用協定替身，不需外部帳號。Raggle 套件以可編輯模式安裝（`uv pip install -e "$RAGGLE_CHECKOUT"`），否則找不到擷取器。

| 檢查 | 觀察結果 |
|---|---|
| [C5–C8、C13、C14、C26、C27、C39](../../tests/service/analysis_flow_test.go) | 實際 API、Worker 與資料庫，每案使用獨立 schema。同一件案件經三種管道取得相同結果，端點失敗不轉送。強制終止 Worker 後只查件，不重送。跨案、重複、超額與遲到的補查零外送。 |
| [分析輪次](../../internal/jobs/analysis_integration_test.go) | 續租、逾時、停機、換管道、未核准目的地與補查中斷。 |
| [分析投影](../../tests/service/analysis_test.go) | 程式位置撤權後，客服與工程師都看不到相關結論。僅成員管理者可見管道設定。 |
| [C9、C19、C28](../../tests/service/mcp_test.go) | 跨租戶拒讀、僅管理權或僅分析委派時拒絕取證、撤權、停用 AI 後仍可讀取時間線。 |
| [C32](../../tests/service/attachments_test.go) | 草稿附件只有作者可讀。未核准或未同意的外部端點零請求，逾時或 Worker 中斷後不重送。 |
| [C20](../../tests/service/knowledge_test.go) | 只搜尋已核准且可讀的案例，撤回後 REST、向量與 MCP 都不再命中。提案遮罩本案識別值。 |
| [C33](../../tests/service/notifications_test.go) | 三種管道各自投遞與重試，同一事件只通知一次。送出前重驗核准、成員、團隊與承辦。 |
| [C37](../../tests/service/metrics_test.go) | 統計由明細重算一致，重試不增加案件數，前幾輪逾期不因重開消失。 |
| [C35](../../tests/service/retention_test.go) | 逐類到期清除，掃描所有文字欄位確認無殘留。未核准時不刪除，檔案刪除失敗時保留待重試。 |
| [附件與知識庫](../../web/e2e/files.spec.ts)、[營運頁](../../web/e2e/operations.spec.ts)、[統計](../../web/e2e/metrics.spec.ts) | Chrome 逐欄帶入線索、審核與撤回、重試投遞、設定衝突保留輸入、由統計查到明細。 |
| C36　[無障礙](../../web/e2e/accessibility.spec.ts)、[偏好](../../web/e2e/preferences.spec.ts)、[錯誤恢復](../../web/e2e/recovery.spec.ts)、[角色](../../web/e2e/roles.spec.ts) | 九畫面在 1280 與 390 寬、兩種主題下的對比、焦點、名稱與觸控目標。以鍵盤受理與篩選，重新登入後套用個人設定。斷線、逾時、撤權與衝突時保留輸入。六種角色的頁面與伺服器授權一致。 |
| [操作連續性](../../web/e2e/continuity.spec.ts)、[案件表單](../../web/e2e/caseforms.spec.ts) | Chrome 換頁後還原未送出內容、認領只更新該列、第一頁以外的待辦仍計入並列出、讀取失敗或版本衝突後保留各表單輸入。 |
| [待辦分類](../../tests/service/views_test.go) | 各分類的清單與筆數一致，涵蓋暫停計時、逾期、已解決、其他團隊與篩選條件。 |
| C38　[觀測](../../tests/service/telemetry_test.go)、[還原](../../tests/service/recovery_test.go)、[內嵌](../../tests/service/release_test.go) | 掃描實際 `/metrics` 與 OTLP 內容，確認只有固定標籤。以真實備份還原，撤回與到期重新套用，外部替身收到的請求數不變。版本不符時 API 拒絕服務。 |
| [管道設定與雙角色](../../web/e2e/provider.spec.ts)、[分析結果](../../web/e2e/analysis.spec.ts) | Chrome 停用與改設管道、版本衝突、帶入草稿後人工確認回覆、由假設跳到反對證據。 |

## 第 1–3 批從空庫重播

先將 [.tool-versions](../../.tool-versions) 指定的 Go 1.27.4、Node 22.24.0 和 npm 放上 PATH。還需要 Bash、Python 3、shasum、OpenSSL、本機 Docker Unix socket、Chrome，以及下載公開相依和容器映像的能力。測試使用合成登入服務及多個可記錄請求的 Elasticsearch HTTP 替身。重播腳本會清除繼承的站點設定，不需正式目錄或日誌叢集。

在已提交待驗版本的專案根目錄執行。每輪使用新的隔離工作樹，既有資料庫不會被覆寫。

```sh
mkdir -p "$HOME/workspace/worktrees/charlotte"
run=$(mktemp -d "$HOME/workspace/worktrees/charlotte/batch3-XXXXXX")
git worktree add --detach "$run" HEAD
(cd "$run" && bash deploy/check.sh)
```

[驗收腳本](../../deploy/check.sh) 先檢查實體路徑、工具版本及既有資料庫狀態，再以 [db.sh](../../deploy/db.sh) 啟動 PostgreSQL，執行 Flyway migrate 和 validate。接著執行 npm ci、Vue 型別檢查與建置、Go 建置，以及 `go test -count=1 -tags=integration -v ./...`。測試開啟實際服務，`CHARLOTTE_BROWSER=1` 會對 C29、案件工作台及三角色調查流程執行 Playwright。單獨執行 `go test ./...` 會跑預設測試與合成評測，不含標記 `integration` 的服務驗收。

| 檢查 | 觀察結果 |
|---|---|
| [工作佇列](../../internal/jobs/jobs_integration_test.go) | 兩位 Worker 競爭只有一方成功，鎖定列被略過，過期世代無法完成或重排。 |
| [程序](../../tests/service/process_test.go) | 錯誤版本仍存活但未就緒。中斷持有租約的分離 Worker，把租約時間推至過期，合併程序接手並記錄一次完成。 |
| [C29](../../tests/service/c29_test.go) | east 企業帳號與 west 本機帳號同名。跨租戶讀取回 404，未授權回 403，登出或停用後舊憑證回 401。 |
| [瀏覽器](../../web/e2e/access.spec.ts) | 企業登入、登出、本機登入、選擇系統與團隊、拒讀及另一個瀏覽器停用成員。 |
| [LDAPS](../../tests/service/ldap_test.go) | 本機 TLS 目錄驗證 DN 跳脫、信任庫、錯誤密碼、未授權租戶、停權與登出。 |
| [C11、C30、C31](../../tests/service/cases_test.go) | 描述建案，補件後查新修訂。並行認領只有一人成功，重開後須重新聯絡。另驗草稿、分頁及逐案版本衝突。 |
| [C17](../../tests/service/sla_test.go) 與 [C31 日曆](../../internal/sla/calendar_test.go) | 先建立逾期的待補件，再啟動 Worker。驗證首次計時停止、處理仍逾期、跨假日及暫停開關。 |
| [C12、C18](../../tests/service/incidents_test.go) | 兩案各自回覆及結案。300 件回報只確認 280 件，逐筆比對通知收件人。 |
| [案件工作台](../../web/e2e/cases.spec.ts) | Chrome 接續私人草稿、受理、認領，改以工程主管登入後登記異常、關聯及返回原案。 |
| [C10、C16、C40](../../tests/service/sources_test.go) | 比對兩座來源的欄位、時區、連線測試、前綴與完整追蹤碼。修正訊息時間後確認只擴至第二個時間窗，另一租戶的來源收到零請求。 |
| [C2、C3、C21–C25](../../tests/service/chain_test.go) | 加入畫面參照、檢查額度、撤銷來源、區分零命中與逾時。核對鏡像出處、編號衝突、截斷、人工選取、缺漏重試、跨識別碼事件及下游缺口。 |
| [調查工作台](../../web/e2e/investigation.spec.ts) | 客服與工程分別確認候選並重讀原案。核對客服不可見的技術資料、工程事件圖與時間線連動，以及管理員連線測試。 |

腳本退出時移除該工作樹的容器與網路。若被強制中斷，先在同一工作樹執行 `bash deploy/db.sh down`。核對 Docker 已解除掛載，確認工作樹沒有需保留的變更後，從原專案執行下列命令。Go 下載的模組目錄預設唯讀，移除前只調整本輪快取目錄。另清除啟動訊息所列的本輪專用 PostgreSQL 目錄。不得清除共用的測試根目錄。

```sh
find "$run/.local" -path '*/go/pkg/mod/*' -type d ! -perm -u+w -exec chmod u+w {} +
git worktree remove "$run"
```

## 由高層入口驗證

| 入口 | 觀察內容 | 既有參考 |
|---|---|---|
| 公開 HTTP API | 由兩個租戶、不同角色送出相同及衝突請求。驗證狀態、回應欄位、歷程、可見性和副作用。 | [案件](../../tests/service/cases_test.go)、[異常](../../tests/service/incidents_test.go) |
| 受控來源 | 使用不同欄位、時區及識別範圍的多個 HTTP 替身，記錄收到的查詢。注入逾時、截斷、重複及撤權。 | [日誌來源](../../tests/service/sources_test.go)、[調查](../../tests/service/chain_test.go) |
| PostgreSQL、CI 與背景工作 | Flyway 建立空庫，匯入合成快照、回滾與並存部署。兩個 Worker 競爭、原程序中斷後由新程序恢復。 | [版本查證](../../tests/service/versions_test.go)、[還原與中斷](../../tests/service/recovery_test.go) |
| 瀏覽器 | 同案以兩角色登入，驗證主題、鍵盤、手機、圖表連動與離頁恢復。網路回應不可含該角色無權閱讀的欄位。 | [畫面範例](../architecture/workbench.md) |
| 外部協定 | 以合成 Agent、模型及通知收件端核對送件欄位、目的地、重送、拒讀與零外送。 | [介面邊界](../architecture/interfaces.md) |

使用受控時鐘重播擴窗、SLA、期限、撤權與清理。只有測試需要的少量外部系統用替身，公開案例不能依賴私有網路、付費模型或站點憑證。一律從實際公開入口驗證。

## 文件檢查

執行 `node scripts/docs/check.mjs` 核對相對連結、錨點與中英對照。在隔離副本執行 Git 差異空白檢查，解析 Markdown 表格與 Mermaid。使用 OpenAPI 3.1 驗證器檢查 [openapi.yaml](../architecture/openapi.yaml)，把[受理範例](../architecture/interfaces.md)、[查詢完整度](../architecture/log-sources.md)和[分析結果](../architecture/analysis.md)分別對照 CreateCase、CaseDetail、Coverage、AgentResponse。檢查錯誤前綴、空支持證據等反例不能通過。逐案比對任務、批次及驗收編號。

## 回報格式

記錄批次、任務、版本、角色與輸入、命令、預期與實際結果、通過／失敗／略過數、替身範圍及未驗證風險。只保留公開合成資料的摘要。更新[任務表](../tracking/tasks.md)及[交接](../tracking/handoff/start.md)，清理本次專用容器、網路與暫存，必要時依個人規則留下保留或可刪標記。

## 第 8–13 批

沿用上方環境，Raggle 改用 cb15913，預先備妥[隔離補查映像](../architecture/analysis.md#隔離補查與圖的引用)，設定 CHARLOTTE_TEST_INSPECT=1。先執行完整重播，包含故障圖、來源撤權、輪班、通報及停用恢復。另備獨立 Charlotte 空庫遷移至 V13，設定 CHARLOTTE_DATABASE_URL 與 CHARLOTTE_BIN 為該庫及本版執行檔。使用同一組隔離工具和獨立 Raggle 叢集執行以下案例。

```sh
python3 -B -m unittest fixtures.raggle.husky
python3 -B -m fixtures.raggle.release go test -count=1 -tags integration,faultrelease ./tests/service -run '^TestFaultReleaseC60$' -v
```

核對 web、alpha、beta、gamma 各自發布成功。前端回滾後，關閉 AI 與開啟合成模型各報一案，核對四個版本、gamma 拋錯、唯一通報與認領，保存定位、投遞及認領耗時。Husky 使用收集器替身。真實平台、正式模型及值班試點另行驗收。

## CH-43 私有管道預檢

在隔離工作樹執行 `go build -o .local/charlotte-preflight ./cmd/charlotte-preflight`（先建立 .local）。只把工具帶入部署端，由部署端注入與 Worker 相同的 CHARLOTTE_ANALYSIS_SITES、CHARLOTTE_RECOGNITION_SITES、代理設定及 CHARLOTTE_PREFLIGHT_TENANT。執行 `.local/charlotte-preflight`，不在命令列傳憑證。

預檢只在本機建立分析用戶端並檢查多模態來源，不連線、不讀資料庫、不送案件。逐租戶執行，llm、a2a、corgi 和 multimodal 都為 ok 時退出碼為 0。missing 表示未配置，invalid 表示設定無法使用，duplicate 表示同一分析目的地無法唯一選擇授權。只有部分管道的站點仍可使用已啟用功能，但無法據此完成四項驗收。

通過後仍須核對 DNS、正式 Project ID、名片、簽章、回條和實際租戶選擇。在部署端用合成案件各送一次，逐輪記錄受理、查件與引用結果。送件後中斷回應時，直連 A2A 若沒有任務識別碼應維持 unknown，Corgi 依原訊息識別碼查回。核對遠端受理次數，禁止重送。以合成圖檔確認多模態辨識與使用者確認流程，結果留在部署端。
