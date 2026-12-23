# Charlotte 開工交接

**下一項是第 7 批，CH-33 與 CH-34 可平行領取。** [第 6 批](../devlog/phase-6.md)已交付附件辨識、案例知識、通知外送、統計、保存期限與站點設定。九畫面驗收、正式部署與全量重播尚待交付。

PM Agent 先看[第 7 批交接與派工順序](pm-batch-7.md)，再按下列入口分派各項實作。

## 開工順序

1. 讀[主規範](../../../AGENTS.md)、[領域詞彙](../../../GLOSSARY.md)、[需求](../../requirements/spec.md)、[任務表](../tasks.md)、[批次計畫](../implementation-plan.md)與[合成矩陣](../../requirements/acceptance.md)。核對實體路徑、工作樹、版本及變更歸屬，依依賴領取任務。每次提交前載入 smart-commit。保留 Dropbox／Maestral 狀態。
2. **CH-33**　九畫面、鍵盤、主題、窄螢幕、角色差異與錯誤恢復。從[工作台設計](../../architecture/workbench.md)開始。驗收 C36。
3. **CH-34**　Linux 發布、前端內嵌、systemd、Compose、觀測、備份還原與版本回切。從[部署拓樸](../../guides/operations.md#部署拓樸)開始。驗收 C38。
4. **CH-35**　前兩項完成後，從空環境重播 C1–C40，零略過。

## 可接續的程式

- [程序入口](../../../cmd/charlotte/main.go)已支援 api、worker 與 all。[就緒檢查](../../../internal/platform/health.go)核對遷移版本，新增遷移從 V8 起。
- [外送核准](../../../internal/sites/sites.go)、[附件儲存](../../../internal/files/store.go)與[保存期限](../../../internal/retention/retention.go)都由環境變數設定，可直接整理成 systemd 與 Compose 的設定範本。
- [到期清除](../../../internal/jobs/retention.go)每小時執行並可重複執行，還原備份後會再次套用。
- [瀏覽器共用函式](../../../web/e2e/support.ts)可供九畫面案例沿用。[清單讀取](../../../web/src/useFeed.ts)與[詳情讀寫](../../../web/src/useDetail.ts)處理撤權、衝突與重試。

依[重播指南](../../guides/verification.md)在實體 `~/workspace/` 下使用隔離工作樹與專用資料庫。只用合成資料。完成後更新任務、版本、驗收紀錄及下一批入口。
