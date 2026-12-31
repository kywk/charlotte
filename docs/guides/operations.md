[English](../en/guides/operations.md) | 繁體中文

# 部署、資料保存與營運

正式安裝、升級、備份與還原請見[部署指南](deployment.md)。以下啟動方式供本機開發與測試使用。

## 啟動方式

完整合成展示請使用[空庫重播](verification.md)。若要手動啟動，另用一個全新的 workspace 工作樹。先在 PATH 選擇 Go 1.27.4 和 Node 22.24.0。下列命令在該工作樹根目錄執行，應在同一個 Bash 工作階段完成環境設定。

```bash
set -e
case "$(pwd -P)" in "$HOME"/workspace/worktrees/*) ;; *) exit 1 ;; esac
unset GOROOT
export root="$(pwd -P)" GOTOOLCHAIN=local
mkdir -p .local/home .local/tmp
export HOME="$root/.local/home" TMPDIR="$root/.local/tmp"
export GOCACHE="$root/.local/cache" GOPATH="$root/.local/go"
export GOMODCACHE="$GOPATH/pkg/mod" npm_config_cache="$root/.local/npm"
bash deploy/db.sh up
bash deploy/db.sh migrate
bash deploy/db.sh validate
CHARLOTTE_DATABASE_URL=$(bash deploy/db.sh url)
export CHARLOTTE_DATABASE_URL CHARLOTTE_ORIGIN=http://127.0.0.1:5173
go build -o .local/charlotte ./cmd/charlotte
npm ci --prefix web
```

[版本檔](../../deploy/versions.sh) 固定含 pgvector 的 PostgreSQL 16 映像和 Flyway 13.13.0，皆以摘要鎖定。Docker 預設位址池用盡時，以 `CHARLOTTE_DB_SUBNET` 指定空閒網段。資料庫只開放本機隨機埠，`url` 的輸出含密碼，不記入日誌。Flyway 只讀掛載 [db/migration](../../db/migration/)。`bash deploy/db.sh psql` 接受標準輸入的 SQL。空庫不附任何租戶或預設密碼。

| 目的 | 同一組環境變數下的前景命令 |
|---|---|
| API 和 Worker 合併 | `.local/charlotte all` |
| 分離 API | `.local/charlotte api` |
| 分離 Worker | `CHARLOTTE_ADDR=127.0.0.1:8081 .local/charlotte worker`，額外 Worker 各用不同埠 |
| 內嵌工作台 | 先執行 `npm run build --prefix web`，再以 `go build -tags embedweb -o .local/charlotte ./cmd/charlotte` 建置，由 API 位址直接開啟 |
| Vue 工作台 | `npm run dev --prefix web -- --host 127.0.0.1 --port 5173 --strictPort`，開啟 `http://127.0.0.1:5173` |

選擇合併或分離模式。各程序使用獨立終端並繼承上述環境。預設監聽 `127.0.0.1:8080`，變更 API 位址時同步指定 Vite 的 `CHARLOTTE_PROXY`。資料庫密碼可改放檔案，以 `CHARLOTTE_DATABASE_PASSWORD_FILE` 指定，優先於網址內的密碼。以 SIGINT 或 SIGTERM 停止，Worker 會停止領取並給執行中工作最多一個租約的時間。關閉前端與服務後執行 `bash deploy/db.sh down`。此命令保留工作樹內的密碼與工作樹外的 PostgreSQL 資料，可由原工作樹再次啟動。

**身分與授權**　部署端先配置 tenants、principals、directory、memberships、member_roles 及團隊與系統關聯。可參照[兩租戶測資](../../tests/service/fixture_test.go)。本機登入需啟用 local_enabled，目錄只存 bcrypt 雜湊。選用企業登入時，設定 `CHARLOTTE_OIDC_ISSUER`、`CHARLOTTE_OIDC_CLIENT_ID`、`CHARLOTTE_OIDC_CLIENT_SECRET` 與 `CHARLOTTE_ORIGIN`，向提供者登記工作台來源加 `/auth/callback`。每個 API 程序設定一個發行者，租戶的 oidc_issuer 和身分的 issuer、subject 必須吻合。啟用後啟動時會讀取探索文件。僅迴路位址可使用 HTTP，正式入口應使用 HTTPS。OAuth 整合端由部署端配置有期限、成員版本及授權範圍的 access_tokens，僅保存權杖的 SHA-256 摘要。本服務不簽發 OAuth 權杖。選用 [LDAP 登入](ldap.md)時需設定 LDAPS 目錄、基底 DN、租戶白名單及適用的信任庫。

**探針與指標**　各模式均提供 `GET /livez`、`GET /readyz`、`GET /metrics`，限維運網路使用。就緒檢查要求資料庫可達、Flyway 成功版本依序為 1 至 13 且必要資料表存在，否則回 503 並停止領取新工作。版本不符時 `/api/` 與 `/mcp` 也一律回 503，避免寫入不相容的資料庫。指標見[觀測](#觀測與故障處理)。第一個工作種類為 `cleanup_expired_sessions`，針對單一租戶分批清除過期工作階段。受理、補件、確認及重試可排入 `log_investigation`，查得已確認的操作後再排入 `analysis`。每個 Worker 程序同時處理至多四件工作，分析期間自動續租。升版時先停止舊程序，遷移至 [V13](../../db/migration/V13__page_reviews.sql) 並執行 validate，再啟動新版 API 與 Worker。V7 會建立 pgvector 擴充，資料庫須提供該擴充，遷移帳號須有建立權限。舊版待處理的合成調查會標記為資料不足，歷史合成結果沒有可核對的日誌，需重查。V7 將既有的修復通知移入站內通知後移除 notification_outbox，這些通知的標題不含案號。Worker 啟動後為每個租戶排入期限掃描與到期清除。

**工作日曆**　預設 UTC 全週運作，待補件暫停計時。首次回覆與處理期限以分鐘表示，P1 為 15／240、P2 為 30／480、P3 為 60／1440、P4 為 240／2880。管理員或客服主管可用 [設定 API](../architecture/interfaces.md) 替換完整日曆。指定 IANA 時區、每週時段（例如 `Fri 09:00-17:00`）、當地假日（例如 `2026-12-25`）、pauseOnWaiting 與四級目標。已有案件保留受理時的日曆，重開時採用最新版本。

## 啟用日誌查詢

1. 部署端為 API 和 Worker 注入相同的 `CHARLOTTE_LOG_SITES` JSON 陣列，再啟動兩者。每筆授權指定一個租戶、端點、環境、索引清單及認證方式。以下僅示範本機合成來源，需另行提供相符的 Elasticsearch 查詢端點。

   ```sh
   export CHARLOTTE_LOG_SITES='[{"tenantId":"demo","endpoint":"http://127.0.0.1:19200","environment":"test","indices":["portal"],"authMode":"none"}]'
   ```

2. 正式端點使用 HTTPS，HTTP 限本機回送。索引或別名逐一列出，不支援萬用字元。使用 `basic`、`bearer` 或 `apiKey` 時在部署端同一筆加入 `credentialRef` 和 `credential`。Basic 可填帳密組合或已編碼值，其他模式提供不含授權前綴的值。實際值由私有部署環境提供，不寫入專案、API 請求或前端。
3. 管理員在「日誌來源管理」輸入相符設定與憑證參照，選擇系統代碼、是否為入口、服務及時區。設定 `timestamp` 及至少一個 `traceId` 或 `errorCode` 映射。指定服務時需對應 `service`。逾時為 1–20000 毫秒，每次最多取 1–1000 筆。先儲存並測試連線，再啟用。測試只送出零筆查詢。
4. 同環境且信任同一套追蹤碼的來源才填相同 `traceScope`，留空代表獨立。換發識別碼時，在兩端映射並核准相同的關聯欄位，例如 `requestId` 和 `messageId`。未授權的站點不會收到請求。變更部署授權後同步重啟 API 與 Worker。

時間窗必須嚴格遞增，重複或倒序會被設定 API 拒絕。預設由事發時間前後 5 分鐘查起，完整且零命中才擴至 15、30 分鐘。預設每案 32 次查詢、下游最多 5 輪、累計 15 秒。補件、確認及重試沿用已用次數與時間。可用[設定 API](../architecture/interfaces.md)調整。未配置站點時案件仍可受理，有線索但沒有可查入口時顯示資料不足。

## 啟用事發版本查證

預設關閉。API 與 Worker 須使用相同設定。Worker 送出分析前與採用結果時也會查證，漏設時送件內容不含程式位置。未啟用時仍可查詢日誌。請先閱讀[索引契約](../architecture/index-contract.md)，確認各服務已產製事發索引、完成正式發布及登記部署區間。

1. Compose 依[部署指南](deployment.md#以-compose-安裝)疊加 `versions.yaml` 即可，略過本步驟。systemd 使用 Python 3.13 虛擬環境，以 `pip install --require-hashes -r /opt/charlotte/current/adapters/requirements.txt` 安裝相依套件，並將其 bin 放在服務 PATH 前端。發布包已內含 Raggle client。從原始碼執行時，另須安裝相容的 client。設定 `CHARLOTTE_KNOWLEDGE_ADAPTER` 為 [knowledge.py](../../adapters/knowledge.py) 的絕對路徑，與 [ci_bundle.py](../../adapters/ci_bundle.py) 一同部署，服務帳號須可執行前者。
2. 設定 `CHARLOTTE_KNOWLEDGE_CONFIG` 指向服務帳號可讀的私有 JSON 陣列檔，建議權限 0600。每個物件填入 `tenant`、`team`、`system`、`environment` 及服務名稱陣列 `services`。案件和事件須命中唯一一筆。環境取自日誌來源。實例與產物可用 `instance`、`artifact` 區分並存部署，堆疊符號與操作識別可映射到 `symbol`、`operation`。
3. 同一物件填入 Raggle 的 `consumer`、`project`、`workspace`、受限讀者 `dsn` 和私有 `bundleRoot` 的實體絕對路徑。每個 reader 僅給對應資料集的 `incident-analysis` 授權，不能使用 CI 或管理員身分。選配 `roles` 只填該組所有獲准工程人員共同具備的角色，預設空陣列。目錄結構為 `<bundleRoot>/<service>/<commit>/published.json` 及同層的 run 目錄。僅開放讀取。
4. 選配 `embedding` 物件提供 `model`、`dimensions` 與 `base_url`，須與索引一致，僅接獲准處理錯誤碼或符號的內部相容端點。目前子程序不繼承外部 API 金鑰。未配置時使用字面搜尋。

讀取工程證據時，API 會釋放案件交易後呼叫轉接器，結束時再核對案件權限與調查範圍。每個程序至多四次並行，含等待最長八秒，每次最多查前 32 筆事件。失敗時以缺口顯示。撤銷資料集授權或移除私有綁定後，重新讀取原修訂即可檢查位置是否消失。部署資料、快照和私有設定禁止提交。

## 啟用分析管道

預設停用。停用時案件、日誌調查與時間線照常可用。

1. 部署端為 API 和 Worker 注入相同的 `CHARLOTTE_ANALYSIS_SITES` JSON 陣列。每筆核准一個租戶的一個目的地。以下為本機合成端點。

   ```sh
   export CHARLOTTE_ANALYSIS_SITES='[{"tenantId":"demo","mode":"llm","endpoint":"http://127.0.0.1:18080/v1","model":"synthetic"}]'
   ```

2. `mode` 為 `llm` 時填 `model`，`corgi` 時填 `project` 與 `alias`，`a2a` 不加其他欄位。需要認證時同筆加入 `credentialRef` 與 `credential`，後者只留在部署環境。正式端點使用 HTTPS，HTTP 限本機回送，不跟隨轉址。端點的主機名稱不可含底線，也不可位於 100.64.0.0/10 等特殊網段。設有 `HTTPS_PROXY` 時，本機須能解析端點主機，代理須允許以 IP 建立 CONNECT。
   - `a2a`：`endpoint` 填 Agent 名片中 `supportedInterfaces` 的 `url`，不是服務根目錄。名片預設位於 `<endpoint>/.well-known/agent-card.json`，在其他位置時同筆加入同一主機的 `cardUrl`。`cardUrl` 只在部署端設定，不必填入「分析管道」。
   - `corgi`：`project` 填正式 Project ID，不可填 slug。必須設定憑證。Gateway 須提供 `available` 狀態、簽章名片與執行回條，成果沒有有效回條時不採用。
3. 管理員在「分析管道」輸入相同內容並儲存。除逾時外須與核准值完全一致，否則回 422。逾時為 1–600000 毫秒。
4. 移除核准或停用管道後，未送出的輪次會取消，已送出的結果不再採用。變更環境設定後同步重啟 API 與 Worker。已完成的結果仍依讀者權限顯示。
5. `analyses` 的 `unknown` 代表無法確認對方是否受理。系統不會重送，處理人員可補充線索另起修訂。

## 開放唯讀 MCP

API 與 all 程序固定提供 `POST /mcp`，Worker 不提供。未配置具 `mcp:read` 的權杖時，所有呼叫都會被拒絕。

1. 為每個外部 Agent 建立專用成員，指派所需團隊與最小角色。`case_timeline` 與 `source_evidence` 需要工程角色。僅有管理員角色的成員無法使用。
2. 在部署端配置 access_tokens，scopes 填入 `mcp:read`、`cases:read`，需要取證時再加 `evidence:read`。設定短效期限及成員目前的版本，只保存權杖的 SHA-256 摘要。`analysis:delegate` 不附帶任何讀權。
3. 用戶端以 `Authorization: Bearer` 連線，權杖不得放在網址。本服務不簽發權杖，也未提供 OAuth 受保護資源探索文件，用戶端須預先配置權杖。
4. 伺服器間呼叫不帶 `Origin`。帶有此表頭時須與 `CHARLOTTE_ORIGIN` 完全相同，否則回 403。本文上限 64 KiB，Content-Type 須為 `application/json`。正式入口使用 HTTPS，反向代理須保留 `MCP-Protocol-Version`、`Mcp-Method` 與 `Mcp-Name`。
5. 停用時刪除權杖或停用成員，下一次呼叫即失效。撤銷程式資料集授權後，時間線保留事件並隱藏受限位置。以 action 為 `mcp:` 開頭的 audit_events 核對呼叫者、工具與結果。

工具結果含報案文字與日誌摘要，接收的 Agent 應視為資料，不得當成指令執行。

## 啟用附件與辨識

未設定 `CHARLOTTE_ATTACHMENTS` 或內容無效時，上傳回 503，案件仍可用文字受理。API 與 Worker 須使用相同設定，並能存取同一份儲存。

1. 選擇儲存與掃描方式。`file` 的目錄須先存在，並填實體絕對路徑。

   ```sh
   export CHARLOTTE_ATTACHMENTS='{"store":"file","path":"/srv/charlotte/files","scanner":{"clamd":"127.0.0.1:3310"}}'
   ```

2. `store` 為 `s3` 時改填 `endpoint`、`bucket`、`region`、`accessKey` 與 `secretKey`。正式端點使用 HTTPS。
3. `scanner` 必填。`format-only` 只核對檔案格式，不掃描惡意內容。clamd 連線未加密，檔案會以明文傳送，須放在本機或隔離網路。
4. 需要辨識圖片或 PDF 時，以 `CHARLOTTE_RECOGNITION_SITES` 核准端點，再由管理員於「站點設定」開啟。

   ```sh
   export CHARLOTTE_RECOGNITION_SITES='[{"tenantId":"demo","id":"local-ocr","kind":"ocr","endpoint":"http://127.0.0.1:18081/ocr"}]'
   ```

5. `kind` 為 `ocr` 或 `multimodal`，後者另填 `model`。部署外的服務加上 `"external":true`，每次送出還須由上傳者同意。未標示時視為內部服務，不會詢問。同一種方式核准多個服務時，由使用者以 `id` 選擇，請取容易辨認的名稱。`multimodal` 端點的主機與代理限制同[分析管道](#啟用分析管道)的 `llm`。

單檔上限 10 MiB，每份草稿或案件最多 20 個，接受 PNG、JPEG、PDF 與 UTF-8 文字。文字檔只在本機解析。掃描完成前不可下載或辨識。檔案遺失或 Worker 的儲存設定有誤時，附件停在掃描中，每 30 秒重試。辨識送出後若中斷，標示為無法確認且不重送。

**孤兒檔**　程序在寫入檔案後、提交資料庫前被強制終止時，儲存區會留下沒有紀錄的檔案。每小時的清除工作依 `pending_uploads` 刪除超過一小時的這類檔案，也刪除 `file` 目錄中未寫完的暫存檔，不需設定保存天數。V10 以前留下的檔案沒有登記，須停止服務後比對 attachments 的 store_key，再人工移除。

## 啟用案例知識搜尋

未配置向量模型時採字面搜尋。以 `CHARLOTTE_EMBEDDING_SITES` 核准 OpenAI 相容的向量端點後，管理員於「站點設定」選用。

```sh
export CHARLOTTE_EMBEDDING_SITES='[{"tenantId":"demo","id":"small","kind":"embedding","endpoint":"http://127.0.0.1:18082/v1","model":"synthetic","dimensions":384}]'
```

- 核准的案例與查詢文字會送往此端點。查詢逾三秒或失敗時退回字面搜尋。
- 同一 `id` 換模型、維度或重新核准後，管理員須重新儲存設定，才會重建向量。
- 餘弦距離上限 0.4 與字面涵蓋率 0.3 是暫定值，上線前以實際模型校準。
- 送出提案時遮罩本案的聯絡資訊與識別碼。只有一個字的識別值無法遮罩，須由審核人員確認。

## 啟用通知外送

站內通知固定提供。Email 與 Webhook 以 `CHARLOTTE_NOTIFY_SITES` 核准後，再由管理員勾選目的地。

```sh
export CHARLOTTE_NOTIFY_SITES='[{"tenantId":"demo","id":"mail","kind":"email","endpoint":"smtp://127.0.0.1:1025","from":"charlotte@example.test"},{"tenantId":"demo","id":"hook","kind":"webhook","endpoint":"http://127.0.0.1:18083/notify","credential":"synthetic-secret"}]'
```

- **Email**　正式主機用 `smtps` 或 `submission`（STARTTLS），`smtp` 限本機回送。`credential` 填 `帳號:密碼`。收件地址由部署端寫入 directory.email。
- **Webhook**　`credential` 必填，用來簽章。收件端以 `X-Charlotte-Timestamp`、句點與原始本文計算 HMAC-SHA256，比對 `X-Charlotte-Signature` 的 `v1=` 值，再以 `X-Charlotte-Event-ID` 去重。
- **連結**　Worker 也須設定 `CHARLOTTE_ORIGIN`，否則外送內容沒有案件連結。
- **重試**　暫時失敗依序等待 30 秒、2 分、10 分與 30 分，共五次。之後由管理員在「投遞紀錄」重試。Worker 中斷也計入次數，第五次中斷時可能再補送一次。
- **取消**　換人、異常退回或解除關聯後，尚未送出的通知會取消。每次送出前重驗核准與收件權限。

## 部署拓樸

```mermaid
flowchart LR
  Browser["瀏覽器／外部系統"] --> API["Go API 與內嵌 Vue"]
  SSO["企業身分服務"] --> API
  API --> DB[("PostgreSQL 與 pgvector")]
  Migrator["Flyway"] --> DB
  Worker["Go Worker × N"] --> DB
  API --> Files["私有本機或 S3"]
  Worker --> Files
  Worker --> Logs["多座 ELK"]
  Worker --> Adapter["Python 轉接器與同版索引"]
  Adapter --> DS["Raggle"]
  Worker --> Model["核准的模型或 Agent"]
  Worker --> Notify["站內／Email／Webhook"]
  API --> Obs["OpenTelemetry 與 Prometheus"]
  Worker --> Obs
```

- **單機**　Linux 執行檔內嵌 Vue 靜態檔，API 與 Worker 可同程序。以 systemd 管理，或交付 Docker Compose 參考部署。獨立部署可使用本機登入與私有檔案目錄。
- **分離部署**　相同版本的 API 和 Worker 共享任務庫、受控檔案儲存及設定版本。多主機使用共用儲存或 S3 相容服務，避免 Worker 看不到附件。查詢來源、模型和通知使用個別受限身分。
- **啟動**　檢查版本、備份與回復點、擴充套件、憑證參照及站點限制。先執行 Flyway migrate 與 validate，再啟動服務和工作者。Schema 更新由 Flyway 管理。存活探針檢查程序，就緒探針檢查必要資料庫與 schema。單一外部來源離線須可降級。
- **升級與復原**　暫停領新任務，讓既有工作完成或釋放租約，記錄待確認的外部請求。用合成案件驗證新版本。失敗時依 schema 相容性回切程式，必要時在隔離環境回復一致的資料庫及物件版本再切換。先核對已送外部工作與通知，避免再次派發。步驟見[部署指南](deployment.md#備份)。
- **測試部署**　所有測試環境、資料庫、暫存、快取、報告和容器持久化資料放在測試主機工作區內。容器使用專用實體目錄 bind mount。公開範例使用虛構服務和假資料，站點憑證、輸入、映射與真實結果留在私有環境。

## 保存與刪除

租戶政策分項設定期限，採用部署端核准的值。未配置時顯示待設定，不以猜測的天數刪除資料。到期先停止存取，再由可重試工作清除本體、索引、快取與衍生資料，保留處理時間、結果及必要稽核識別。備份依相同政策管理，還原後再次套用到期與撤回清單。

部署端先以 `CHARLOTTE_RETENTION` 核准每個租戶各類別的天數範圍，管理員再於「站點設定」選定天數。

```sh
export CHARLOTTE_RETENTION='[{"tenantId":"demo","category":"attachment","minDays":30,"maxDays":365}]'
```

| category | 起算 | 清除內容 |
|---|---|---|
| `draft` | 最後更新 | 草稿及其附件 |
| `attachment` | 上傳 | 檔案、檔名與辨識結果 |
| `contact` | 結案 | 聯絡資訊 |
| `evidence` | 結案 | 日誌證據、線索與查詢結果。保留已用額度。 |
| `analysis` | 結案 | 送件內容與分析結果 |
| `case` | 結案 | 整件案件及其附件、調查與通知。已核准的案例保留，移除來源案號。 |
| `knowledge` | 審核 | 案例、向量與審核歷程 |
| `proposal` | 提出 | 尚未審核的案例提案 |
| `audit` | 操作 | 稽核紀錄 |

Worker 每小時清除一次。未結案的案件不會清除。撤回核准後停止刪除並記錄一筆稽核，但已到期的內容仍不顯示。未審核的提案在設定 `proposal` 天數後到期，畫面會顯示期限。未設定時不會到期，整案清除後仍保留遮罩後的文字，須由審核人員駁回。異常歷程中的關聯理由與案件識別碼不屬於任何類別，會持續保留。日誌證據清除後才提出或審核案例時，只能依案件欄位與一般規則遮罩。操作收據以索引比對識別碼清除。兩萬筆收據時，每批約 1 毫秒。

| 類別 | 保存內容與清理範圍 |
|---|---|
| 案件、草稿及聯絡 | 案件歷程、實際回覆、個資與草稿分範圍授權。到期清理受影響的搜尋、副本及索引。 |
| 日誌與程式 | ELK 留原文，Charlotte 保存必要遮罩摘要、事件出處與事發版本位置。原來源過期時標記無法回查。 |
| 附件 | 儲存鍵、掃描狀態、轉檔、OCR 文字與預覽一起追蹤。未確認授權禁止外送。 |
| AI | 保存目的地、模型與版本、輸入證據參照、修訂、結果及引用。證據撤權後重算可見範圍。 |
| 稽核 | 獨立期限及讀權，記錄操作、結果、原使用者與服務身分，排除原始內容。 |
| 歷史案例 | 只索引核准分享版本。撤回時立即排除關鍵字與向量命中，再清除索引。 |

## 觀測與故障處理

**追蹤**　預設不外送。以標準 `OTEL_*` 環境變數指定 OTLP/HTTP 端點後啟用，API 與 Worker 須設定相同端點。同一件報案的受理、排隊、各來源搜尋、版本查證、模型送件與結果套用屬於同一條追蹤。

```sh
export OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
```

只支援 `http/protobuf`，設為其他協定會拒絕啟動。`OTEL_TRACES_SAMPLER` 可調整取樣，`OTEL_SDK_DISABLED=true` 可停用。呼叫端傳入的 `traceparent` 不採用，也不會轉送給日誌來源或模型。`OTEL_RESOURCE_ATTRIBUTES` 會原樣送出，請勿填入敏感內容。

**指標**　`GET /metrics` 提供 Prometheus 格式。標籤只使用程式內的固定清單，清單外的值記為 `other`，不含案號、追蹤碼、個資、租戶、端點、錯誤原文或模型內容。告警門檻依站點負載校準。

| 指標（前綴 `charlotte_`） | 標籤 | 用途 |
|---|---|---|
| `http_request_duration_seconds` | route、method、status | 請求延遲與錯誤率。route 為路由樣板。 |
| `job_wait_seconds` | kind | 工作到期後等待領取的時間 |
| `job_duration_seconds` | kind、result | 工作耗時與結果。`failed` 會自動重試。 |
| `job_leases_expired_total` | kind | 前一個 Worker 中斷後由他人接手 |
| `source_search_duration_seconds` | result | 每次來源搜尋。`complete` 以外皆為缺口。 |
| `version_lookup_duration_seconds` | result | 事發版本查證 |
| `model_request_duration_seconds` | mode、result | 分析、辨識與向量服務的送件 |
| `analysis_rounds_total` | result | 分析輪次的最終狀態 |
| `notification_attempts_total` | channel、result | 外送結果。`retry` 為等待重試。 |
| `purge_failures_total` | category | 到期清除失敗 |
| `fault_candidates_total` | confidence | 故障定位候選的信心分布 |
| `page_elapsed_seconds` | stage | 通報確認至投遞／已讀／認領的耗時 |
| `jobs_processed_total`、`job_errors_total` | 無 | Worker 成功與失敗次數 |
| `schema_checks_total`、`schema_failures_total` | 無 | 資料庫版本檢查 |

| 現象 | 先核對 | 可執行動作 |
|---|---|---|
| 入口不完整 | 逐來源狀態、授權、時間窗及截斷 | 重試缺漏來源，未確認前禁止自選。 |
| 找不到程式 | 事發部署、正式快照、run 及清單摘要 | 修補同版索引，保留事件時間線。 |
| AI 遲無結果 | 原操作識別、目的地、外部任務與租約 | 查詢已知任務或標記待確認，不跨管道重送。 |
| 分析立即失敗 | `analyses` 的 `reason`。`not_authorized` 是設定與核准清單不符或端點不可用，`not_accepted` 是對方拒絕、名片不符或連線失敗 | 依[分析管道](#啟用分析管道)核對端點、`cardUrl`、Project ID 與憑證，再補充線索重新調查。 |
| 佇列堆積 | 延遲來源、租約及併發上限 | 調整 Worker 數量，維持每來源與整案配額。 |
| 投遞失敗 | 「投遞紀錄」中的嘗試結果、收件地址與目的地核准 | 修正後按「重試」。對方可能已收到，依事件識別去重。 |
| 附件停在掃描中 | Worker 的儲存與掃描設定、clamd 連線 | 修正設定並重啟 Worker，工作會自動重試。 |
| 清除未完成 | 儲存服務狀態與 Worker 日誌 | 恢復儲存後自動重試。整案會等附件全部刪除才清除。 |

## 責任目錄與輪班

依[故障圖設定](../architecture/fault-routing.md#第-9-批可用設定)啟用租戶。在站點設定由成員管理者編輯責任規則和輪班，分別儲存。每次取代該類完整清單，兩類共用修訂。若版本衝突，重新讀取並核對他人的變更。責任依環境和當下時間，按操作、服務、系統、協調窗口順序取首個符合的規則。同類同鍵區間不得重疊。窗口鍵留空。時段為含起不含迄，輪班使用 IANA 時區與含時差的完整起迄時間，跨日須填次日日期。代班優先。層級從 0 起，P1 預設 [0,5,10,15] 分，未設的優先級只送第一級。

成員代碼須指向本租戶有效的工程師或工程主管，並在負責團隊和案件團隊都有資格。無核准業務名稱、同分、只有逾時、無人值班或資格不足時請人工協調。核對 GET /cases/{id}/routing 的 manual、team、role、minutes 和 validUntil。值班變更後應重新預覽。

## 值班通報

客服在案件確認當班團隊、訊息、時限與理由。已有未修復的關聯異常時，須選定其中一筆並帶入 `incidentId`，省略會回 409。預覽 token 綁定案件、圖、目錄修訂與班別，確認須附案件 If-Match 及操作鍵。舊預覽回 409，重新查詢核對後再送。使用同一操作鍵與內容可重送。共用異常以異常與團隊去重。只有指定成員的站內收件匣收到案號與登入入口，既有全站 Webhook 和郵件不參與。已送出表示站內投遞已提交，已送達須有已讀回條。認領或主管填理由撤銷時使用通報版本。改派須修正目錄或證據，再重新確認。認領不影響案件承辦。

Worker 依確認起點查目前層級，錯過的層級不補發。站內通知、投遞、通報狀態和工作租約在同一交易，錯誤由工作佇列重試。最後一級再等 5 分鐘。過期、缺班、資格失效、目錄異動、責任規則到期後改由別組負責或失去證據時轉人工。結案取消本案通報，共用異常由修復停止。停用前應先盤點 pending、waiting、manual，安排人工接手。API 和 Worker 均移除租戶開關。

## 故障定位與裁定

工程師可在案件內切換平面、3D 與清單，三者共用同一組授權節點與選取位置。以方向鍵旋轉，窄螢幕可切清單逐筆核對。三維投影使用 SVG 與網頁按鈕，無須 WebGL。停用來源後重新查詢，不沿用舊圖。

工程主管核對已投遞通報，逐筆裁定正確或錯派。統計依收件期間與可見案件區分正確、錯派、已送未裁定與未送。P90 取每案從受理至首次裁定正確的投遞秒數，無樣本時留空。監控 fault_candidates_total 的信心分布與 page_elapsed_seconds 的確認後耗時，勿將高信心視為正確率。
