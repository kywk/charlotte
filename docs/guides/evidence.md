[English](../en/guides/evidence.md) | 繁體中文

# 服務發版取證

受控端使用獨立、唯讀工具環境。複製 deploy/evidence.py、[設定 schema](../../deploy/evidence.schema.json) 與同層的 adapters/，無須執行 Charlotte。依腳本 PINS 固定工具版本，Raggle cb15913 在 checkout 執行 uv sync --locked 和 npm ci --prefix extractors/nuxt，使用其虛擬環境，BLOODHOUND_CHECKOUT 指向 81598e5。另需 JDK、Git、POSIX flock。在乾淨的 PATH、HOME 和 TMPDIR 執行，工具與政策不能來自被分析的 checkout。禁用來源端自訂指令。只提供該動作需要的身分。

由受保護 CI 依核准 repo、HEAD、服務、run 和租戶配發下列私有設定。configDigest 為已提交 config.json 原始位元組的 SHA-256，與快照中包含符號工具的設定摘要分開。範例路徑與摘要須替換。每租戶使用獨立 Raggle 資料庫與讀者，私有檔案根目錄為 storage/tenant。僅受控端可寫入。禁止將政策檔路徑、端點或發布核准交給外部事件指定。

```json
{
  "tenant":"demo","service":"alpha","run":"one","environment":"test",
  "profile":"backend","repo":"https://example.invalid/alpha",
  "root":"/private/source/alpha","storage":"/private/bundles",
  "commit":"1111111111111111111111111111111111111111",
  "configDigest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "audiences":["staff"],"consumer":"charlotte-replay","project":"demo","workspace":"desk",
  "embedding":{"model":"demo","dimensions":4,"base_url":"https://embedding.example.invalid/v1"}
}
```

```sh
job() { python3 -I deploy/evidence.py "$1" "$POLICY"; }
echo '{}' | job build
echo '{}' | job verify
echo '{}' | job preview
# 受保護發布程序核准後才在政策加入 approvedManifest
echo '{}' | job release
echo '{}' | job embed
echo '{"start":"2026-01-01T00:00:00Z","artifact":"image-one","instance":"slot1"}' | job record
echo '{"at":"2026-01-01T00:10:00Z","operation":"alpha:POST /demo/widgets/search","code":"E-17"}' | job check
echo '{"start":"2026-01-01T00:00:00Z","end":"2026-01-01T01:00:00Z","artifact":"image-one","instance":"slot1"}' | job end
```

- frontend 使用 Nuxt 頁面、功能與 wrapper 對照。backend 使用 Spring、openapi.json、src/main/java。保留 coverage_gaps 與 evidence.json 的 gap。動態呼叫不作執行證明。四檔和同目錄旁的 run.sha256 一起保存，摘要只能從受信任建置取得。離線驗證不需要 DSN。
- preview、release、embed 用 CHARLOTTE_CI_DSN。預覽僅限核准讀者，Raggle 明確指定 commit 的 API 可以查預覽，正式讀者必須經 check 的部署解析。受保護分支核對發版證明與建置摘要後才將 manifestDigest 寫入 approvedManifest。每版固定首次核准的 run，衝突須人工稽核。正式化後缺指標或 .embedding 時以相同政策重送 release，受控排程撿取 pending 後跑 embed。失敗可重試，字面搜尋仍可用。
- record、end 用 CHARLOTTE_CD_DSN。Raggle V12 綁定 service.cd_role，獨立登入只繼承 dogstack_cd。可先上線後發布，選填 release，退場時重送相同欄位並加 end。回滾另開區間。前端用 instance 記建置 ID、artifact 記資產版本。check 以 CHARLOTTE_READER_DSN 和事發時間查唯一部署，選填 instance、artifact、symbol、code。前端 operation 用功能 ID，如 web:feature/claims%2Findex。禁止傳入真實請求網址。
- 一行 JSON 與退出碼依[契約](../architecture/fault-routing.md)。查詢成功仍須檢查 resolution、exact、gaps。reconcile 需對帳。停用時停止新工作，保留正式指標和部署歷程。合成重播依[驗收環境](verification.md)改用 cb15913 和獨立資料庫，執行 python3 -B -m fixtures.raggle.release。

## Husky 受控對接

匯入[外掛範本](../../deploy/husky/plugin.yaml)，將 charlotte-python-3137 綁至 Python 3.13.7-alpine3.22 的 sha256:9ba6d8cbebf0fb6546ae71f2a1c14f6ffd2fdab83af7fa5669734ef30ad48844。部署成功後獨立執行，失敗策略選 continue。每個核准工作固定 job，禁止覆寫。外掛只交付 512 bytes 內的 job.json，無連線、憑證或原始碼。

由平台受信任的收集器回查執行紀錄，產生唯讀 source.json。無法回查時維持受保護 CI/CD，不開此入口。受控主機執行以下命令，檔案和收據目錄僅發布帳號能寫入，政策與建置物在執行期間不可修改。

```sh
python3 -I deploy/husky/broker.py /private/source.json /private/grants.json /private/receipts < job.json
```

grants.json 以 job 為鍵，每筆含 enabled、source、action、policy 絕對路徑、政策檔 sha256 與 payload。source 與回查結果須完整相等，包含 workspace、board、line、stage、run、step、version、image 摘要、status（succeeded）與 event。核准者須將該版本與政策內的 commit、建置摘要及部署證明比對，不能由票據自報。

| event | action | 受控端核准 |
|---|---|---|
| test | verify | 僅離線驗證 |
| deployment.succeeded | release | proof 填 release，限定 CI |
| deployment.succeeded | record 或 end | 各自獨立核准，proof 填同名動作，限定 CD |

同一來源及動作共用收據，成功後原樣重送回 replayed。失敗先核對正式指標、部署區間及收據，再以相同核准資料重送。收據寫入前中斷時仍依下游冪等處理。停用時取消觸發並將 enabled 設為 false，保留收據和部署歷史。
