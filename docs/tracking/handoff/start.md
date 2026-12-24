# Charlotte 接手入口

第 8–13 批 CH-44–54 的程式與合成驗收見[第 13 批紀錄](../devlog/ch-52.md)。接續 CH-43 第 4 階段與部署端試點。先讀下方開工順序、[增量規格](../../requirements/fault-routing.md)、[ADR 0012](../../adr/0012-fault-routing.md)、[流程](../../architecture/fault-routing.md)、[計畫](../implementation-plan.md)及[驗收](../../requirements/acceptance.md)。

## 故障定位與通報試點

- 依[發版指南](../../guides/evidence.md)固定 Bloodhound 81598e5 和 Raggle cb15913。先讓部署端取得此 Raggle 版本並升至 V12。逐服務綁定獨立 cd_role，既有未綁定服務仍由 CI 登記部署。Charlotte 發布包的唯讀轉接器沿用原釘版。
- 在私有環境以合成案確認 Husky 可信來源、撤權、隔離補查與站內值班回條。沒有可驗證來源時繼續使用受保護 CI/CD。補查只檢查核准的同版 Java 例外拋出行。通報只進指定成員的站內收件匣。
- 依[操作指南](../../guides/operations.md#責任目錄與輪班)核對時區、代班與升級，還原前後對帳。未驗收功能維持關閉。正式盲測、P90 及夜間分布留在部署端，合成耗時不能推論試點達標。

## 正式升級前仍須完成 CH-43

[CH-43](../devlog/ch-43.md) 第 4 階段為真實服務驗收。第 1–7 批與 CH-36 至 CH-42 都已交付。CH-43 的程式已完成，尚未連接過真實的 Corgi Gateway、外部 Agent 或模型，完成下列驗收前請勿升級正式站點。

## 目前狀態

| 項目 | 狀態 |
|---|---|
| 程式 | `main` 的 `41963c4` 起，直連模型、多模態辨識、直連 A2A 與 Corgi 都經 Rudy `v0.1.2` |
| 資料庫 | V13。下一個遷移從 V14 起 |
| 合成驗收 | [CH-54](../devlog/ch-52.md) 空庫重播 190 個 Go 頂層測試及 62 條 Chrome 流程通過。另驗四服務回滾、Husky 替身與隔離補查。偏好測試已等待寫入回應 |
| 上線條件 | 仍須完成下列 CH-43 第 4 階段與私有試點 |

## CH-43 第 4 階段

[第一批紀錄](../devlog/ch-43.md#第-4-階段第一批)涵蓋必要發布包及獨立合成缺陷驗收。部署端先跑[離線設定預檢](../../guides/verification.md#ch-43-私有管道預檢)，再驗私有服務。任一項不符時不要在 Charlotte 繞過，屬於 Rudy 或 Corgi 的問題回報原專案。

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

- **部署**　clamd 連線未加密，須放在隔離網路。
- **整合**　MCP 未提供 OAuth 受保護資源探索。Charlotte 不是授權伺服器，權杖由部署端配置，改接外部授權伺服器時才需要。

## 平行開發的作法

[第 7 批 PM 交接](pm-batch-7.md)記錄子代理、工作樹與測試分片的規則，後續仍適用。該檔與[第 5 批](pm-batch-5.md)、[第 6 批](pm-batch-6.md)的基準和待辦是當時紀錄，現況以本頁為準。

分片重播勿與編譯或其他整套測試同時執行，負載過高會讓瀏覽器案例逾時。每片使用全新的資料庫副本，重用會因同名資料失敗。Docker 位址池用盡時，設定 `CHARLOTTE_DB_SUBNET` 與 `CHARLOTTE_SMOKE_SUBNET`。
