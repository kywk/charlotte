# 安裝正式版本

[操作指南](operations.md) · [發布決策](../adr/0011-release-preferences-and-telemetry.md)

以發布包在 Linux 主機安裝 Charlotte，選擇 systemd 或 Docker Compose，再選擇單機或分離。發布包支援 amd64 與 arm64，執行檔已內嵌工作台與時區資料。

| 方式 | 單機 | 分離 |
|---|---|---|
| systemd | `charlotte.service` | `charlotte-api.service` 加上多個 `charlotte-worker@<埠>.service` |
| Compose | `COMPOSE_PROFILES=single` | `COMPOSE_PROFILES=split`，以 `CHARLOTTE_WORKERS` 指定 Worker 數量 |

## 製作與核對發布包

在 `~/workspace` 內的工作樹執行，PATH 須有[版本檔](../../.tool-versions)指定的 Go 與 Node。

```bash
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

**事發版本查證**　映像不含 Python 與 Dogstack client。需要此功能時使用 systemd 安裝，或自行製作映像。

## 對外提供服務

- 預設只監聽本機。前方放置提供 HTTPS 的反向代理，並由代理設定 HSTS 與壓縮。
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

## 停止服務

停止時先完成進行中的請求（最多 10 秒），再讓執行中的工作多用一個租約（30 秒）。systemd 與 Compose 都等待 60 秒才強制結束，請勿調低。

## 驗收發布包

在本機 Docker 以空庫驗證四種組合。每種都由內嵌工作台登入、受理並上傳附件，等 Worker 完成後重啟，再確認案件仍可追蹤且工作沒有重複執行。

```bash
npm ci --prefix web
bash deploy/smoke.sh .local/release/charlotte-<版本>-linux-<架構>.tar.gz
bash deploy/smoke.sh <發布包> compose-clamd      # 選用，會下載病毒碼
```

需要 Chrome 時設定 `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome`。Docker 位址池用盡時，以 `CHARLOTTE_SMOKE_SUBNET` 指定前兩段空閒網段，例如 `10.214`。systemd 部分在具特權的一次性 Linux 容器內執行。結束後只保留 `~/workspace/tests/charlotte/smoke-*/` 內的日誌。
