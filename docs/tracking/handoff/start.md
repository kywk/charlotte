# Charlotte 接手入口

**開發從第 8 批 CH-44 開始，先交付前後端發版取證腳本。** 2026-12-25 的設計基準為 Charlotte `8a0057c`。第 8–13 批目前只有文件，尚未實作。目標為客服在 A 回報、B 轉傳、C 失敗時能直接通知 C，並追蹤至認領。

## 第 8 批開工清單

1. 先依下方開工順序讀取規則，在[任務表](../tasks.md)核對 CH-44 可領後標記 active。讀[增量規格](../../requirements/fault-routing.md)、[ADR 0012](../../adr/0012-fault-routing.md)、[流程與腳本契約](../../architecture/fault-routing.md)、[索引交接](../../architecture/index-contract.md)、[批次計畫](../implementation-plan.md)及[驗收 C41–C43](../../requirements/acceptance.md)。
2. 先看 [合成發布](../../../fixtures/raggle/versions.py)、[查證入口](../../../adapters/knowledge.py)與[清單驗證](../../../adapters/ci_bundle.py)。現有重播依賴合成建置輔助程式，新腳本須能從實際的合成前端及後端 checkout 獨立建置。既有 C1、C4、C15、C34 持續回歸。
3. 只讀核對相鄰專案的規範與當前版本。Raggle `46d7f8d` 看 `docs/guides/snapshots.md`、`docs/guides/cli.md`、`raggle/deployment.py`。Bloodhound `81598e5` 看 `docs/examples/ci/README.md` 與兩個服務入口。Husky `ba8e003` 看 `docs/api/plugin-pipelines.md` 的本機整合版差異。這些是設計時參照，實作要記錄實測版本。外部介面缺口另列，不直接修改其他專案。
4. 先寫 C41 的可重播合成驗收，打通 build、verify，接著發布、部署與唯讀查證，補齊 C42、C43。只交付 Charlotte 端可攜腳本、測資、操作文件及驗證。Husky 正式範本留 CH-53，不連正式服務。
5. 相鄰專案的 workspace 路徑可能是符號連結。先用 pwd -P 核對，在實體 `~/workspace/tests/charlotte/` 下建立本次隔離副本，所有產物、快取、容器掛載及私有 local/ 都留在副本範圍。遵循[驗收指南](../../guides/verification.md)，分開記錄已通過、未執行與阻塞。
6. 完成後在 devlog 記錄重播命令、版本、結果與清理，更新本頁及任務表。僅在依賴完成時釋出 CH-45、CH-53，優先接續第 9 批。提交前載入 smart-commit。

## 正式升級前仍須完成 CH-43

[CH-43](../devlog/ch-43.md) 第 4 階段為真實服務驗收。第 1–7 批與 CH-36 至 CH-42 都已交付。CH-43 的程式已完成，尚未連接過真實的 Corgi Gateway、外部 Agent 或模型，完成下列驗收前請勿升級正式站點。

## 目前狀態

| 項目 | 狀態 |
|---|---|
| 程式 | `main` 的 `41963c4` 起，直連模型、多模態辨識、直連 A2A 與 Corgi 都經 Rudy `v0.1.2` |
| 資料庫 | V10。CH-43 沒有新增遷移，下一個遷移從 V11 起 |
| 合成驗收 | C1–C40 最近一次完整重播在 [CH-41、CH-42](../devlog/ch-41.md)。CH-43 重播其中不含 Raggle 的 105 項整合測試，104 項通過 |
| 已知失敗 | `TestPreferencesWorkbench` 在高負載時失敗，單獨執行通過 |

## CH-43 第 4 階段

先由部署端確認，再依序驗收。任一項不符時不要在 Charlotte 繞過，屬於 Rudy 或 Corgi 的問題回報原專案。

1. **Corgi Gateway**　確認版本提供 `available` 狀態、簽章名片與執行回條。沒有回條時，所有 Corgi 成果都不會採用。
2. **網路**　確認沒有端點使用底線主機名稱或 100.64.0.0/10 等特殊網段。使用 HTTPS 代理時，本機須能解析端點主機。
3. **設定**　依[分析管道](../../guides/operations.md#啟用分析管道)準備 A2A 介面網址、選填的 `cardUrl`、Corgi 正式 Project ID 與憑證。
4. **合成重播**　依[重播指南](../../guides/verification.md)執行完整驗證，含 Raggle 版本查證。
5. **發布包**　依[部署指南](../../guides/deployment.md#驗收發布包)製作並驗收。
6. **真實服務**　在私有環境以合成案件逐一驗證三種管道與多模態辨識，包含送件後斷線。真實輸入與結果不可提交。
7. **獨立驗收**　由另一位執行者重播，並植入第 2、3 階段的缺陷確認測試能抓到。完成後更新紀錄與任務表。

升級與回切步驟見[改用 Rudy 的版本](../../guides/deployment.md#改用-rudy-的版本)。

**維護界線**　Rudy 處理連線與協定，Charlotte 保留授權、遮罩、引用核對與任務恢復。不使用 `replace`、不在正式程式引用 `rudytest`，也不保留第二套用戶端。

## 開工順序

1. 讀[主規範](../../../AGENTS.md)、[領域詞彙](../../../GLOSSARY.md)、[需求](../../requirements/spec.md)與[任務表](../tasks.md)。核對實體路徑、工作樹、版本及變更歸屬。每次提交前載入 smart-commit。保留 Dropbox／Maestral 狀態。
2. 安裝、升級、備份與回切依[部署指南](../../guides/deployment.md)，各項設定見[操作指南](../../guides/operations.md)。
3. 變更程式後依[重播指南](../../guides/verification.md)在實體 `~/workspace/` 下驗收。只用合成資料。新增遷移時同步更新[就緒檢查](../../../internal/platform/health.go)。

## 試點前由部署端確認

- **升級**　第 6 批以前的 API 在新版資料庫上仍會接受寫入，遷移前必須停止全部舊程序。
- **權限清單**　備份後的撤回只記錄在 `backup.sh --grants` 匯出的清單，須定期執行並存放在另一台主機。
- **入口**　反向代理須擋下 `/livez`、`/readyz` 與 `/metrics`。
- **尚未實測**　原生 Linux 主機、amd64 實機（尤其 systemd）、S3 附件的備份還原，systemd 部署使用主機工具備份，以及在 systemd 的強化設定下執行事發版本查證。
- **校準**　案例搜尋門檻須以實際模型調整。

## 可另立任務的事項

- **測試**　`TestPreferencesWorkbench` 在偏好寫入完成前重新載入頁面，應改為先等寫入回應。見 [preferences.spec.ts](../../../web/e2e/preferences.spec.ts)。
- **部署**　clamd 連線未加密，須放在隔離網路。
- **整合**　MCP 未提供 OAuth 受保護資源探索。Charlotte 不是授權伺服器，權杖由部署端配置，改接外部授權伺服器時才需要。

## 平行開發的作法

[第 7 批 PM 交接](pm-batch-7.md)記錄子代理、工作樹與測試分片的規則，後續仍適用。該檔與[第 5 批](pm-batch-5.md)、[第 6 批](pm-batch-6.md)的基準和待辦是當時紀錄，現況以本頁為準。

分片重播勿與編譯或其他整套測試同時執行，負載過高會讓瀏覽器案例逾時。每片使用全新的資料庫副本，重用會因同名資料失敗。Docker 位址池用盡時，設定 `CHARLOTTE_DB_SUBNET` 與 `CHARLOTTE_SMOKE_SUBNET`。
