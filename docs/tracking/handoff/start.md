# Charlotte 接手入口

**規格內的七個批次都已交付，沒有待領取的任務。** [第 7 批紀錄](../devlog/phase-7.md)包含 C1–C40 從空庫重播的結果。下一步是由部署端在私有環境試點，並依需要從下方選題，另立任務。

## 開工順序

1. 讀[主規範](../../../AGENTS.md)、[領域詞彙](../../../GLOSSARY.md)、[需求](../../requirements/spec.md)與[任務表](../tasks.md)。核對實體路徑、工作樹、版本及變更歸屬。每次提交前載入 smart-commit。保留 Dropbox／Maestral 狀態。
2. 安裝、升級、備份與回切依[部署指南](../../guides/deployment.md)，各項設定見[操作指南](../../guides/operations.md)。
3. 變更程式後依[重播指南](../../guides/verification.md)在實體 `~/workspace/` 下驗收。只用合成資料。新增遷移從 V9 起，並同步更新[就緒檢查](../../../internal/platform/health.go)。

## 試點前由部署端確認

- **升級**　第 6 批以前的 API 在新版資料庫上仍會接受寫入，遷移前必須停止全部舊程序。
- **權限清單**　備份後的撤回只記錄在 `backup.sh --grants` 匯出的清單，須定期執行並存放在另一台主機。
- **入口**　反向代理須擋下 `/livez`、`/readyz` 與 `/metrics`。
- **尚未實測**　原生 Linux 主機、amd64 實機（尤其 systemd）、S3 附件的備份還原、clamd 偵測惡意檔案，systemd 部署使用主機工具備份，以及在 systemd 的強化設定下執行事發版本查證。
- **校準**　案例搜尋門檻須以實際模型調整。

## 可另立任務的事項

- **部署**　clamd 連線未加密，須放在隔離網路。
- **附件**　同一種辨識方式核准多個服務時，畫面無法選擇。強制終止可能留下孤兒檔。
- **整合**　MCP 未提供 OAuth 受保護資源探索。工程權杖呼叫 `case_candidates` 也會觸發版本查證，最長約八秒。

## 平行開發的作法

[第 7 批 PM 交接](pm-batch-7.md)記錄子代理、工作樹與測試分片的規則，後續仍適用。另有兩點：分片重播約 1.5 分鐘，勿與編譯或其他整套測試同時執行。Docker 位址池用盡時，設定 `CHARLOTTE_DB_SUBNET` 與 `CHARLOTTE_SMOKE_SUBNET`。
