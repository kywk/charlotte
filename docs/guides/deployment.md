[English](../en/guides/deployment.md) | 繁體中文

# 安裝、升級與復原

[操作指南](operations.md) · [發布決策](../adr/0011-release-preferences-and-telemetry.md)

以發布包在 Linux 主機安裝、升級、備份與還原 Charlotte。先選擇 systemd 或 Docker Compose，再選擇單機或分離。發布包支援 amd64 與 arm64，執行檔已內嵌工作台與時區資料。

| 方式 | 單機 | 分離 |
|---|---|---|
| systemd | `charlotte.service` | `charlotte-api.service` 加上多個 `charlotte-worker@<埠>.service` |
| Compose | `COMPOSE_PROFILES=single` | `COMPOSE_PROFILES=split`，以 `CHARLOTTE_WORKERS` 指定 Worker 數量 |

## 離線預檢與本機 CI

在乾淨的候選版本隔離副本根目錄執行。只需 Python 3.9 以上及 Bash。

```bash
python3 -I -B deploy/preflight.py
```

成功回傳 0 並列出 schema 版本。失敗先修正提示的檔案再重跑。預檢讀取目前副本的公開檔案，檢查 Bash 語法、範本與打包輸入是否存在、三種 systemd 入口、映像摘要、Raggle 釘版格式及遷移序列與就緒檢查的一致性。它不載入環境設定檔、不寫檔、不連網，也不啟動 Docker。調整就緒 SQL 排版時請同步核對預檢比對式。

本機 CI 可在[隔離環境](verification.md)設定好快取、Go 版本與相依套件後執行下列命令。首次取得模組需要網路。評測採合成答案，不呼叫模型。

```bash
python3 -I -B deploy/preflight.py &&
  go test -mod=readonly -count=1 ./internal/sla ./internal/retention ./internal/routing ./tests/evaluation
```

這兩步不會發布。仍須確認候選 commit 與副本一致、工具版本符合、Raggle 物件可讀，再製作發布包。預檢無法確認主機權限、實際設定、映像可取得性或服務連線。正式放行前另做[版本查證](#部署前補跑版本查證)、[發布包驗收](#驗收發布包)與私有試點。

## 部署前補跑版本查證

`TestVersionEvidence` 核對真實的 Raggle 與 Bloodhound 索引，預設的整合測試不會執行它。每次部署前都要在備妥兩者的環境補跑一次，未通過或未執行時不要放行。

需要[版本檔](../../deploy/versions.sh)指定的 Raggle、Bloodhound `81598e5`、含 pgvector 與 pg_trgm 的獨立 PostgreSQL 16、Python 3.12 以上、CodeGraph 與 JDK 21。依[完整重播](verification.md#第-17-批完整重播)備妥後，在隔離工作樹執行。

```bash
python3 -B -m fixtures.raggle.versions bash deploy/check.sh
```

直接執行該測試會因缺少合成發布而失敗，這是預期行為。

## 製作與核對發布包

在 `~/workspace` 內的工作樹執行，PATH 須有[版本檔](../../.tool-versions)指定的 Go 與 Node。`RAGGLE_CHECKOUT` 指向 [Raggle](https://github.com/kywk/raggle) 的 Git 目錄。發布包固定收錄 [versions.sh](../../deploy/versions.sh) 指定的 commit，不受該目錄目前的分支影響。

```bash
# 預先將 RAGGLE_CHECKOUT 設為 Raggle 的實體絕對路徑
export RAGGLE_CHECKOUT
: "${RAGGLE_CHECKOUT:?請設定 Raggle 目錄}"
set -e
source deploy/versions.sh
git -C "$RAGGLE_CHECKOUT" cat-file -e "$RAGGLE_COMMIT:raggle"
bash deploy/release.sh            # 預設使用目前的 commit，產出於 .local/release
(cd .local/release && shasum -a 256 -c SHA256SUMS)
```

只打包已提交的內容，相同 commit 與工具鏈會得到相同摘要。版本取自 Git 標籤，沒有標籤時為 commit 前 12 碼。安裝後以 `charlotte version` 或啟動日誌核對。

## 以 systemd 安裝

需要 systemd 247 以上，以及具備 pgvector 的 PostgreSQL 16。

1. 建立資料庫與擁有者 `charlotte`。遷移帳號須能建立 pgvector 擴充。
2. 解開發布包，以 root 執行安裝。

   ```bash
   sudo ./systemd/install.sh
   ```

   程式安裝於 `/opt/charlotte/releases/<版本>`，由 `/opt/charlotte/current` 指向使用中的版本。服務帳號為 `charlotte`，資料位於 `/var/lib/charlotte`。服務仍在執行時會拒絕安裝。
3. 編輯 `/etc/charlotte/charlotte.env`，填入資料庫連線與網址。檔案屬 root、權限 0600，服務帳號無法讀取。選用功能見[操作指南](operations.md)。
4. 以 Flyway 13.13.0 對 `/opt/charlotte/current/db/migration` 執行 `migrate` 與 `validate`。
5. 擇一啟動。

   ```bash
   sudo systemctl enable --now charlotte                                          # 單機
   sudo systemctl enable --now charlotte-api charlotte-worker@8081 charlotte-worker@8082   # 分離
   ```

Worker 的實例名稱是探針使用的本機埠，不可重複。多台主機分離部署時，附件須改用 S3 相容服務或共用目錄。

## 以 Compose 安裝

需要 Docker Engine 25 與 Docker Compose 2.24 以上。以下指令以預設帳號 10001 與預設目錄為例。

1. 建立目錄。容器都以同一個非 root 帳號執行，該帳號須擁有這些目錄與檔案。目錄不存在時會停止啟動，不會自動建立。

   ```bash
   sudo install -d -o 10001 -g 10001 -m 0700 /etc/charlotte /srv/charlotte/{postgres,files,clamav}
   sudo install -o 10001 -g 10001 -m 0600 charlotte.env.example /etc/charlotte/charlotte.env
   openssl rand -hex 32 | sudo install -o 10001 -g 10001 -m 0600 /dev/stdin /etc/charlotte/db-password
   cp compose/.env.example compose/.env
   ```

2. 編輯 `charlotte.env` 與 `compose/.env`。資料庫位址、監聽位址與密碼由 Compose 帶入，前者的同名設定不會生效。
3. 執行 `docker compose` 的帳號須能讀取 `charlotte.env`，通常以 root 執行。

   ```bash
   cd compose && sudo docker compose up -d --build --wait
   ```

PostgreSQL 就緒後才遷移，遷移與驗證成功後才啟動服務。服務映像由發布包內的執行檔在本機建置，根目錄唯讀。資料庫只在內部網路，不對外開放。

**附件掃描**　`COMPOSE_PROFILES` 加上 `clamd`，並在 `CHARLOTTE_ATTACHMENTS` 使用 `"scanner":{"clamd":"clamd:3310"}`。clamd 只接在沒有出口的網路，病毒碼由另一個容器下載。首次下載約 110 MB，完成前附件停在掃描中，之後自動重試。

**事發版本查證**　預設映像不含 Python。需要此功能時疊加 [versions.yaml](../../deploy/compose/versions.yaml)，改用內含 Python 3.13 與 Raggle client 的映像（約 143 MB，預設約 44 MB）。

1. 在 `CHARLOTTE_CONFIG` 目錄建立 `knowledge.json`，由容器帳號擁有、權限 0600。內容依[啟用事發版本查證](operations.md#啟用事發版本查證)填寫，其中 `bundleRoot` 固定為 `/var/lib/charlotte/bundles`。`dsn` 與 `base_url` 須從容器內可連線，`127.0.0.1` 會指向容器自己。
2. 在 `compose/.env` 設定索引目錄並疊加檔案。容器以唯讀方式掛載索引，容器帳號須能讀取。

   ```bash
   COMPOSE_FILE=compose.yaml:versions.yaml
   CHARLOTTE_BUNDLES=/srv/charlotte-bundles
   ```

3. 重新執行 `docker compose up -d --build --wait`。建置時會從 PyPI 下載鎖定摘要的相依套件，並確認轉接器可以載入。轉接器的路徑已設定，`charlotte.env` 不需填寫。

## 對外提供服務

- 預設只監聽本機。前方放置提供 HTTPS 的反向代理，並由代理設定 HSTS。工作台的靜態檔已預先壓縮，代理須轉送 `Accept-Encoding`，不必再壓縮。API 回應依設計不壓縮。
- 工作階段 Cookie 只在 HTTPS 或本機送出，使用其他 HTTP 位址將無法登入。
- `/livez`、`/readyz` 與 `/metrics` 不需登入，與工作台共用同一個埠。代理必須對外擋下這三個路徑，由監控系統從維運網路直接連線到服務。Worker 的埠一律不對外。
- 安全表頭與快取由服務設定，代理不需覆寫。

nginx 範例如下，憑證與名稱請自行替換。使用其他代理時套用相同限制。

```nginx
server {
    listen 443 ssl;
    server_name charlotte.example.test;
    ssl_certificate     /etc/nginx/tls/charlotte.crt;
    ssl_certificate_key /etc/nginx/tls/charlotte.key;
    add_header Strict-Transport-Security "max-age=31536000" always;
    client_max_body_size 11m;

    # 比對正規化後的路徑，因此編碼或重複斜線也無法繞過。
    location ~ ^/(livez|readyz|metrics)(/|$) { return 404; }

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }
}
```

## 放行檢查

在主機本機依實際監聽埠執行，兩項都要回傳 HTTP 200 與 `ok`。

```bash
for probe in livez readyz; do
  curl --noproxy '*' -fsS --max-time 5 -w ' HTTP %{http_code}\n' "http://127.0.0.1:8080/$probe" || exit 1
done
```

`livez` 確認程序能回應，`readyz` 另查資料庫及版本。分離模式逐一查 systemd Worker 實例埠，Compose 則以 `docker compose ps` 核對 Worker 數量及健康狀態。若回 503，先查資料庫及 Flyway 驗證結果，保持流量關閉。確認外部無法讀取探針及指標後，在隔離租戶用合成案驗證受理、Worker 完成及原案可讀。停用外送與付費管道，通報須由人員確認。失敗時保留去識別紀錄並依[回切](#回切)處理。

## 停止服務

停止時先完成進行中的請求（最多 10 秒），再讓執行中的工作多用一個租約（30 秒）。systemd 與 Compose 都等待 60 秒才強制結束，請勿調低。

## 備份

發布包的 `recovery/` 提供備份與還原腳本，執行主機需要 Bash。資料庫工具的版本須與伺服器相同或較新。

| 變數 | 內容 |
|---|---|
| `CHARLOTTE_PG_EXEC` | 執行資料庫工具的前綴，例如 `docker compose exec -T postgres`。留空時使用主機的工具與標準 `PGHOST`、`PGPASSFILE` 等變數。 |
| `PGUSER`、`PGDATABASE` | 預設皆為 `charlotte` |
| `CHARLOTTE_FILES` | 附件目錄。使用 S3 時填 `external`，並自行保存同一時間點的儲存桶版本。 |

以下以 Compose 的分離部署為例，在 `compose/` 目錄以 root 執行。單機部署時服務名稱為 `charlotte`。systemd 改用 `systemctl stop`。

```bash
export CHARLOTTE_PG_EXEC="docker compose exec -T postgres" CHARLOTTE_FILES=/srv/charlotte/files
docker compose stop api worker
../recovery/backup.sh /srv/backup
docker compose up -d --wait
```

- 備份時須停止 API 與所有 Worker，使資料庫與附件屬於同一時間點。資料庫仍有其他連線時會拒絕執行。
- 每次備份產生一個目錄，內含資料庫、附件、版本資訊與 SHA-256 清單。附件遺失或內容改變時會失敗，不留下不完整的備份。
- 備份含個資與報案內容，須加密保存並限制讀取，保存期限不得長於各類資料的核准天數。`charlotte.env` 與資料庫密碼不在備份內，請另行保管。

**現行權限清單**　備份之後撤回的案例與權限，只有這份清單知道。請定期執行並存放在另一台主機，不需停止服務。清單只含識別碼與摘要，不含密碼或權杖。

```bash
../recovery/backup.sh --grants /srv/backup/grants.tsv
```

## 還原

還原只接受空的資料庫與空的附件目錄。先在隔離環境完成，核對後再切換。

1. 在隔離主機的發布包 `compose/` 目錄執行。先按安裝步驟備妥設定與全新的空目錄，將新資料根目錄匯出為 `CHARLOTTE_DATA`，將已驗證的備份目錄匯出為 `BACKUP_DIR`。暫用分離模式，只啟動資料庫。

   ```bash
   : "${CHARLOTTE_DATA:?請匯出新目錄}" "${BACKUP_DIR:?請匯出備份目錄}"
   export COMPOSE_PROFILES=split
   docker compose up -d --wait postgres
   ```

2. 執行還原。原資料庫仍可讀取時，先重新產生權限清單。沒有清單時改用 `--no-grants`，並自行核對備份後撤回的項目。

   ```bash
   export CHARLOTTE_PG_EXEC="docker compose exec -T postgres"
   export CHARLOTTE_FILES="${CHARLOTTE_DATA:?請匯出新目錄}/files"
   ../recovery/restore.sh "${BACKUP_DIR:?請匯出備份目錄}" --grants /srv/backup/grants.tsv
   ```

3. 保存畫面上的報告。還原腳本不會啟動服務。若失敗，保持隔離，先核對資料庫及附件。交易提交後仍有筆數檢查與 ANALYZE，失敗時資料庫可能已有資料，附件也可能已清除。保留現場，改用另一組空庫與空目錄重做，勿直接重試或開放流量。
4. 備份的 schema 較舊時，先執行 `docker compose run --rm migrate`。
5. **只啟動 API**，以 `docker compose up -d --wait api` 核對案件、附件與權限。單機部署請暫時改用分離模式。
6. 對照報告與外部系統的紀錄，確認後啟動 Worker。Worker 會立即清除已到期的資料。
7. 管理員在「站點設定」重新勾選通知目的地，再視需要重試通知或重新調查。

外部系統可能在備份後已收到請求，因此還原時會做以下處理：

| 項目 | 還原後 |
|---|---|
| 未完成的分析與辨識 | 尚未送出的標示為已取消，已送出的標示為無法確認。兩者都不會自動重送。 |
| 未完成的日誌調查 | 標示為調查失敗，可重新調查 |
| 等待外送的通知 | 標示為失敗，由管理員決定是否重試 |
| 對外通知目的地 | 全部停用，避免補送備份後已寄出的期限提醒。站內通知照常。 |
| 登入工作階段 | 全部清除，須重新登入 |
| 存取權杖 | 只保留清單內的權杖。沒有清單時全部移除。 |
| 成員、角色、團隊與系統 | 依清單調整，清單以外的權限移除。備份後才建立的成員列在報告中，須重新建立。 |
| 本機密碼 | 備份後改過的密碼失效，須重新設定 |
| 已核准的案例 | 不在清單內或版本不同的案例改為已撤回 |
| 保存天數 | 採用備份與清單中較短的一方 |
| 附件掃描與案例向量 | 照常續做。案例向量可能再次送往核准的向量服務，不會產生重複紀錄。 |

備份後新增的案件無法復原。相同報案重新受理後，會以新案件重新分析。

## 升級

1. 確認新版的 `SHA256SUMS`，閱讀新增的遷移檔。
2. 停止 API 與所有 Worker。**舊版必須全部停止才能遷移。** 第 6 批以前的 API 在新版資料庫上雖回報未就緒，仍會接受寫入。第 7 批起，版本不符時 API 一律回 503。
3. 執行備份並更新權限清單。這份備份是回切的依據。
4. 安裝新版。
   - systemd：執行新版的 `systemd/install.sh`，以 Flyway 執行 `migrate` 與 `validate`，再啟動服務。
   - Compose：將 `compose/.env` 複製到新版目錄，在該處執行 `docker compose up -d --build --wait`，會自動遷移。
5. 以 `/readyz` 與一件合成案件確認後，再開放使用。

### 改用 Rudy 的版本

此版（`41963c4` 起）沒有新的遷移，但端點的檢查較嚴，`a2a` 與 `corgi` 的舊設定可能無法沿用。

1. 先依[分析管道](operations.md#啟用分析管道)核對端點、`cardUrl`、正式 Project ID 與憑證。`llm` 與 `multimodal` 端點另確認主機名稱、網段與代理的限制。
2. 停機前等 `a2a` 與 `corgi` 進行中的輪次結束。端點或專案變更後，舊輪次無法再查件。
3. 停止全部舊程序，備份原本的 `charlotte.env`，再更新核准清單。舊版無法讀取 `cardUrl`，不可在舊版執行時加入。
4. 啟動新版，在「分析管道」儲存相同的新設定，再以合成案件確認。

沒有修改的舊設定不會改送他處。新輪次會失敗，原因為 `not_accepted` 或 `not_authorized`，時間線照常可用。

**回切**　資料庫不需還原，但須一併換回原本的核准清單與後台的管道設定。清單中只要有一筆 `cardUrl`，舊版就會停用全部分析，包含 `llm`。

## 回切

程式只接受與自己相符的資料庫版本。不提供反向遷移，也不得修改 Flyway 紀錄。

| 情況 | 作法 |
|---|---|
| 新舊版的 schema 相同 | 停止服務。systemd 執行舊版的 `systemd/install.sh` 後啟動，Compose 在舊版目錄啟動。資料全部保留。 |
| 新版增加了遷移 | 停止服務，使用新版的 `restore.sh` 將升級前的備份還原到空的資料庫與附件目錄，**不要執行遷移**，再啟動舊版。升級後新增的資料不會保留。 |

第 6 批使用 V7，第 7 批使用 V8，故障定位與通報版使用 V13。還原 V12 起的備份時，未認領且仍在排程的通報轉為人工，報表列出 fault_page 數量。核對備份後的認領與值班資料，撤銷舊通報並視需要重新確認。從 V10 停機備份後依序遷移責任目錄、通報與裁定，先關閉租戶功能驗證舊案。回切前停止所有程序，對帳已投遞項目，還原 V10 備份及原版設定，人工接手備份後新增案件與通報，避免重送。改用 Rudy 的版本也是 V10，回切時另須換回[設定](#改用-rudy-的版本)。V10 只新增尚未完成的上傳紀錄。V9 只新增清除收據用的函式與索引。在資料多的站點，建立索引期間 `operation_keys` 會暫停寫入，請在停機升級時執行。V8 只新增個人偏好資料表與 `jobs.traceparent` 欄位，沒有修改既有內容。回切到第 6 批仍須還原升級前的備份，因為舊版在 V8 上不會就緒，Worker 也不會領取工作。第 6 批沒有發布包，須由原始碼建置。

## 驗收發布包

在本機 Docker 以空庫驗證四種組合。每種都由內嵌工作台登入、受理並上傳附件，等 Worker 完成後重啟，再確認案件仍可追蹤且工作沒有重複執行。`compose-split` 另將備份還原到空的資料庫與目錄，重新登入後再確認一次。

```bash
npm ci --prefix web
bash deploy/smoke.sh .local/release/charlotte-<版本>-linux-<架構>.tar.gz
bash deploy/smoke.sh <發布包> compose-clamd      # 選用，會下載病毒碼，並確認 EICAR 測試檔遭封鎖
bash deploy/smoke.sh <發布包> compose-versions   # 選用，確認轉接器可在受限容器內執行
```

需要 Chrome 時設定 `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome`。Docker 位址池用盡時，以 `CHARLOTTE_SMOKE_SUBNET` 指定前兩段空閒網段，例如 `10.214`。systemd 部分在具特權的一次性 Linux 容器內執行。結束後只保留 `~/workspace/tests/charlotte/smoke-*/` 內的日誌。

## 後續改善待辦

目前可進行隔離候選包驗收。P0 未通過前暫緩正式放行，未核准的管道維持關閉，由人員核對並聯絡當班人員。既有工作沿用[任務表](../tracking/tasks.md)，以下列出判定完成所需的證據。私有試點結果只留在部署端。

### P0 正式放行前

- [ ] **通報與外送**　合成回條無法排除錯派或斷線後重送。依 [CH-43 第 4 階段](../tracking/handoff/start.md#ch-43-第-4-階段)取得專用租戶與核准清單，以同一合成案確認撤權後及跨團隊讀取均遭拒，代班、逾期升級與認領都能在原案對帳。逐一驗證擬啟用的直連模型、A2A、Corgi 與多模態辨識，送件後模擬斷線，核對回條與投遞紀錄無重送，經另一人複核才開放。
- [ ] **資料與入口權限**　[Compose 範本](../../deploy/compose/compose.yaml)共用資料庫初始化、遷移與應用帳號，應用程式可能取得管理權。分離管理、遷移、備份與執行角色，實測執行角色可處理案件，但無法管理角色或連入其他資料庫。依[對外提供服務](#對外提供服務)確認 TLS 有效、外部無法存取三個維運端點、未授權帳號無法讀取機密檔，且掃描不合格的附件遭拒。
- [ ] **還原一致性**　[還原腳本](../../deploy/restore.sh)在提交後才核對附件筆數，查詢失敗可能清掉已解開的附件，留下缺檔案件。將筆數檢查移入交易，提交結果不明時保留附件。以實際儲存後端演練提交前失敗、提交時斷線與提交後失敗，確認筆數不符會回滾、已提交或結果不明時不刪檔。依[還原程序](#還原)在隔離環境逐案核對附件及最新撤權清單，記錄可容忍的資料損失與復原時間，符合目標後才切換。

### P1 候選包與試點

- [ ] **目標主機與負載**　其他架構的合成結果無法排除主機權限不足或尖峰積壓。依[試點前確認事項](../tracking/handoff/start.md#試點前由部署端確認)，在目標原生 Linux 主機（選用 amd64 時須用該架構實機）完成[發布包驗收](#驗收發布包)、升級及[回切](#回切)。使用 systemd 時驗證強化設定下的事發版本查證與主機工具備份還原，使用 S3 時核對同時點物件。確認代理會中斷過慢的上傳、隔離網路外無法連入 clamd。依[通報試點規格](../requirements/fault-routing.md)記錄尖峰與夜間等待分布、錯派率、P90 認領時間及人工接手結果，逐項比對試點目標。

### P2 預檢自動化

- [ ] **降低格式誤判**　[離線預檢](../../deploy/preflight.py)比對映像與就緒 SQL 文字，排版變動可能誤報。讓預檢與就緒檢查共用一份 schema 清單，將既有七種負例納入固定回歸。驗收時僅改排版須通過，逐一注入 Bash 語法錯誤、映像不符、範本缺失、就緒版本不符、遷移缺號、systemd 角色錯置及 Raggle 釘版異常均須失敗。若導入 CI，分開執行無機密預檢與隔離整合驗收，發布仍由人工決定。

### 本次驗證範圍

[發布預檢紀錄](../tracking/handoff/start.md#發布預檢)涵蓋 V13 靜態檢查與四套件九項合成測試，另已個別驗證七種預檢負例。本輪未打包或安裝，未跑完整整合、瀏覽器、容器、資料庫遷移、實際探針或備份還原，也未接外部知識服務、真實模型或身分提供者，未量測現場負載。合成分數無法推論模型準確率，探針成功也無法證明 Worker 已完成案件。
