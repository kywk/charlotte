# charlotte 工作規範

Charlotte 以 Go、Vue 3 與 PostgreSQL 重建報案系統。從[開工交接](docs/tracking/handoff/start.md)接續，沿用[領域詞彙](GLOSSARY.md)與[架構決策](docs/adr/)。

## 核心目的與變更準則

讓客服用報案線索快速定位可能的故障來源，直接聯絡正確系統的當班負責人，並確認有人接手。所有功能、介面、重構、測試與文件變更都要維持這條流程。設計與審查時說明對定位、錯派、等待時間或交接可靠性的影響。與主流程無關的變更可簡述不受影響的理由。

1. 從客服能取得的資訊出發。描述即可受理，線索足夠時自動調查，候選衝突須核對。客服無須先知道內部服務名稱或部署位置。
2. 區分使用者症狀、事件事實、AI 原因假設與已確認根因。保留引用、反證、信心與缺口，按角色顯示。AI 不可指定收件人、代發通報或自動對外回覆。
3. 依可核對的故障證據、責任目錄、當班資格與授權找窗口。證據或資格不足要能轉人工，AI 不可用時保留事件查證與交接。客服確認通報後，分開追蹤投遞、已讀、認領及升級，不改變案件承辦。
4. 影響主流程的變更須用同一合成案驗證受影響環節及失敗情境。完整展示須涵蓋客服輸入、自動調查、AI 初判與依據、定位、窗口預覽、確認通知、工程師收件認領及客服回查。標明替身，依[試點指標](docs/requirements/fault-routing.md)區分合成驗證與實際成效。
5. 多案相似只能提示核對。只統計當下可見的案件，工程確認關聯後才共用異常和通報。個案回覆、重測與結案仍須分別確認。

## 開發與驗收

需求以 [規格](docs/requirements/spec.md) 為準。介面變更先讀 [架構](docs/architecture/overview.md)，排程與分工見 [實作計畫](docs/tracking/implementation-plan.md) 與 [任務](docs/tracking/tasks.md)。依工作類型載入下列細則。

| 細則 | 用途 |
|---|---|
| [tech-stack.md](.agent-rules/tech-stack.md) | 技術選型 |
| [project-structure.md](.agent-rules/project-structure.md) | 目錄職責 |
| [tracking.md](.agent-rules/tracking.md) | 工作追蹤 |
| [verification.md](.agent-rules/verification.md) | 成果驗收 |

公開程式、文件、測試與 CI 皆須能僅用合成資料運作。真實服務名稱、內部路由、專有 SDK 映射、快照、案件日誌及試點結果留在部署端私有空間。

本機測試部署、試點設定與執行結果一律放在實體 `~/workspace/` 下的隔離副本根目錄的 `local/` 或 `.local/`，禁止提交或以 `git add -f` 加入。包含真實輸入、產生的快照、報告、截圖與資料庫。公開的 `fixtures/` 和 `tests/` 只收可獨立重播的合成資料。提交前以 `git diff --cached --name-status` 核對清單；將檔案移出私有目錄不會使它成為公開資料。
