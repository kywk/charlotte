# 第 4 批事發版本查證

2026-12-23，Codex 完成 [CH-16、CH-28、CH-29](../tasks.md)。[合成矩陣](../../requirements/acceptance.md)通過 C1、C4、C15、C34 與前三批回歸。下一項為[第 5 批 CH-18](../handoff/start.md)。

## 版本與驗收

- Bloodhound 由 `bf2bea4` 至 `0554d19`，Dogstack 沿用 `d993fcd`。Bloodhound 的 `docs/tracking/devlog/ch16.md` 記錄 Java 與前端擷取、訊息與呼叫、八類產物及 CI 驗收。服務建置需明確啟用事發索引。未變更共用 v3 schema。
- Charlotte 由 `4dc0875` 接續。`e8da018` 核對正式清單、快照與 CodeGraph，`91696e6` 串接讀者授權、部署時間與查證投影，`73af59f` 加入事件頁及來源欄位。沿用 V5，技術證據在每次有權讀取時重查。
- 在 `bcdc472` 依[驗收指南](../../guides/verification.md)執行 `python3 -B -m fixtures.dogstack.versions bash deploy/check.sh`。使用 Go 1.27.4、Node 22.24.0、Python 3.13.15、PostgreSQL 16.11、Flyway 13.13.0、Chrome。空庫 V1–V5、validate、Vue 型別檢查、Vite 及 Go 建置通過。38 個 Go 頂層測試及 6 條 Playwright 流程通過，0 失敗、0 略過，含 LDAPS 回歸。
- `b7d4dc0` 將補充檢索限制在符號類型，以 `python3 -B -m fixtures.dogstack.versions` 單獨通過版本查證與合成向量反例。未重跑無關的登入和工作流程。

## 合成輸入與結果

| 案例 | 觀察結果 |
|---|---|
| C1 | 14:03（UTC+8）以 E-17 受理，原始時間與 06:03 UTC 同時保留。兩個不同追蹤碼由 requestId 連接。工程師在 Chrome 點選 portal、core 核對各自的 commit、例外轉換、方法行號與摘要。客服取得的調查沒有技術證據。 |
| C4 | portal 先部署第二版，06:00 回滾至第一版，06:05 起兩版並存，06:10 第一版退場。06:03 仍指第一版，06:06 未指定實例時只列候選，指定 pod-2 後只定位第二版。單元測試另覆蓋起點含、終點不含、實例及版本不符。 |
| C15 | E-99 無同版拋出關聯。合成向量即使命中同版符號，仍顯示缺口。換錯正式清單時只保留部署與日誌，移除綁定後重讀完成的調查不再回傳舊版本及位置。 |
| C34 | 兩個版本同碼、行號不同。同版兩個 run 分開發布與預覽，使用核准清單。查得 raises、例外轉換、固定通道與動態目標缺口。跨服務依據取自日誌，靜態傳遞線索僅供查核。撤銷讀者的資料集授權後查無版本。 |

## 契約、範圍及清理

OpenAPI 3.1 經 openapi-spec-validator 0.7.2 驗證，43 條路徑、74 個結構定義。40 份 Markdown、238 個相對連結、41 個表格、程式碼區塊、21 項任務依賴與 40 項案例批次檢查通過。Mermaid 與 JSON 範例未變動。

使用實際服務、讀者權限、資料庫、CI 腳本與瀏覽器。日誌來源、登入目錄和向量端點使用合成替身。專用 SDK、正式站點和真實資料未測。AI 產生的假設、補查與草稿在第 5 批驗收，完整 C1–C40 留待第 7 批。

本批測試在實體 workspace 的隔離工作樹執行，結束後回收專用容器、網路、資料庫、建置及測試產物、臨時工作樹、分支與 Herdr 子代理。
