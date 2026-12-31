[English](../en/guides/ldap.md) | 繁體中文

# LDAP 登入

登入頁預設使用本機帳號。選取「LDAP」後，輸入租戶代碼、目錄帳號與密碼，按「LDAP 登入」。企業登入仍走 OIDC。LDAP 失敗時不會改用其他登入方式。

## 部署設定

每個 API 執行個體支援一個 LDAPS 目錄。以下為合成範例。

```sh
CHARLOTTE_LDAP_URL=ldaps://directory.example.test:636
CHARLOTTE_LDAP_BASE_DN=ou=people,dc=example,dc=test
CHARLOTTE_LDAP_TENANTS=west,east
CHARLOTTE_LDAP_CA_FILE=/etc/charlotte/example-ca.pem
```

前三項必填。URL 僅含協定、主機及選填的連接埠，預設為 636。租戶白名單以逗號分隔，不接受萬用字元。未指定 CA 檔案時使用系統信任庫，指定後只信任該 PEM 檔內的憑證。四項皆未設定時停用 LDAP，設定不完整時 API 啟動失敗。

請透過 HTTPS 提供登入頁及 API。後端以 TLS 1.2 以上驗證目錄憑證與主機名稱，再以 `uid=<跳脫後的帳號>,<BASE_DN>` 執行 LDAP v3 Simple Bind。連線、握手與驗證共用 5 秒期限，不降級至明文。

## 佈建與撤權

1. 預先建立 `principals`，將 `issuer` 設為設定檔中的完整 LDAPS URL，`subject` 設為目錄帳號原文。比對區分大小寫，明列連接埠與省略連接埠視為不同 issuer。顯示名稱不參與配對。
2. 在每個獲准租戶以 `directory(tenant_id, principal_id)` 綁定身分。純 LDAP 帳號的 `username`、`password_hash` 均留 NULL。建立有效的 `memberships`，依需要授予角色與團隊。無須開啟本機登入或變更資料表。
3. 移除白名單或停用目錄帳號只會阻止後續登入。要撤銷既有工作階段，請在 Charlotte 停用成員。

`POST /api/v1/auth/ldap` 沿用 Login JSON、`X-Charlotte-CSRF: 1`、Session 回應與工作階段 Cookie。空密碼回傳 400，缺少 CSRF 回傳 403，憑證資料錯誤、未授權租戶或無有效成員回傳 401，TLS 或連線失敗回傳 503。登出沿用 `POST /api/v1/auth/logout`。
