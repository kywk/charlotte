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
