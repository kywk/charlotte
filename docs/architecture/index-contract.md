[English](../en/architecture/index-contract.md) | 繁體中文

# Bloodhound、Raggle 與 Charlotte 的交接

各服務在 CI 使用 Bloodhound 的參考腳本。Raggle 負責受控檢索，Charlotte 只依事發時間查證。新版不依賴 Bloodhound Web 服務。第 4 批合成驗收使用 Bloodhound `0554d19`、Raggle `d993fcd`，重播方法見[驗收指南](../guides/verification.md)。

```mermaid
flowchart LR
  Source["服務與完整 commit"] --> Build["Bloodhound 建置腳本"]
  Build --> Bundle["CodeGraph、同版快照、清單"]
  Bundle --> Verify["校驗與發布選擇紀錄"]
  Verify --> Store["Raggle 正式快照"]
  CD["CD 部署與退場"] --> Log["部署歷程"]
  Event["案件事件與時間"] --> Resolve["解析候選版本"]
  Log --> Resolve
  Resolve -->|已確認| Store
  Resolve -->|版本不明| Gap["記錄缺口"]
  Store --> Check{"讀權、版本、摘要一致？"}
  Bundle --> Check
  Check -->|是| Evidence["程式位置與可能路徑"]
  Check -->|否| Gap
```

## 既有入口及責任

- Bloodhound 的 `docs/examples/ci/` 是被分析服務使用的建置入口。先讀該處 README，核對 frontend.sh、backend.sh、service_index.py、pipeline.py 和 record_deployment.py。別把 Bloodhound 自身發布管線當作服務索引作業。
- 每份 CI 產物以 service、完整 commit 及 run 區分。沿用 manifest.json、snapshot.json、codegraph.db 及選配 evidence.json。published.json 固定正式建置與清單摘要。多次建置不能任意挑選。原始檔、映射與索引均留在私有空間。
- CD 獨立記錄 environment、service、instance、artifact、commit、release、started_at 與 ended_at。採起點含、終點不含。索引尚未發布時可記錄部署，重試建置不改寫上線時間。
- Raggle Python client 的消費者用途為 `incident-analysis`。沿用現有部署解析、實體、關聯、證據及字面／向量搜尋。以授權快照內容摘要核對同版 CI 清單。不可直接以索引檔跳過 Raggle 授權。
- Charlotte 負責從日誌解析服務、選擇版本、保留引用及缺口。若授權不足、索引內容不符或沒有可讀位置，保留仍獲准的證據。版本鎖定後才可使用該版的精確查詢、CodeGraph 與混合檢索。

## 第 4 批的讀取邊界

在服務首次發布前啟用 `--incidents` 或 `BH_INCIDENT_INDEX=1`。這條路徑要求四份同版檔案齊備。`published.json` 綁定 run 與 manifest.json 的 SHA-256。清單綁定 snapshot.json、codegraph.db、evidence.json 的檔案雜湊。`content_digest` 使用排序鍵、緊湊分隔、UTF-8 的 v3 快照計算，須與 Raggle 授權快照一致。不要用檔案雜湊替代內容摘要。部署端須保護發布指標與索引目錄，僅允許核准的建置工作寫入。

[查詢程式](../../adapters/knowledge.py)按事件鎖定服務與版本，再以 Raggle 的精確查詢、關聯和混合搜尋取得可讀證據。[清單檢查](../../adapters/ci_bundle.py)以唯讀 SQLite 核對位置及方法呼叫，不回傳原始碼。附加線索只能佐證已取得讀權的證據 ID。跨服務的實際關聯仍須有日誌依據，未授權的符號、純動態目標或僅有搜尋排名均不足以判定原因。

## 在 Bloodhound 補強的八項產物

先以 Nuxt／Vue 及 Spring Java 合成服務查核既有能力。可沿用的部分加回歸案例。擷取缺口在 Bloodhound 修正，避免 Charlotte 重做解析器。下表描述驗收需求，不代表現有擷取器都已支援。

| 類型 | 可交接證據 | 必驗反例 |
|---|---|---|
| 錯誤碼定義與拋出 | error_code、symbol、raises、同版檔案與行號 | 同碼多處、動態組碼 |
| 例外轉換 | 原例外、處理器、轉換後的錯誤碼與出處 | 全域攔截器無法確定分支 |
| 前端錯誤 | 畫面、API、對應錯誤訊息與追蹤碼截取規則 | 通用訊息無法識別服務 |
| API 呼叫 | 提供端操作、消費端呼叫及兩端版本 | 動態目標未解析 |
| 外部平台 | 出站操作、已審核映射與呼叫位置 | 只有平台名稱、沒有呼叫依據 |
| 非同步訊息 | 發送、接收、可識別的通道與訊息欄位 | 多消費端及重送 |
| 追蹤傳遞 | 接收、轉傳、換發與關聯欄位對照 | 只見相似命名或時間 |
| 建置清單 | 服務、repo、commit、run、擷取版本、快照內容摘要、檔案校驗與狀態 | 同版多次建置、預覽混入、摘要錯配 |

標準 v3 可表達的實體及關聯沿用原契約。無法表達的部分先以同版、受清單校驗的附加證據表示，附來源、適用版本、可見範圍、推論依據與缺口，不能擴大原授權。若需改動共用 schema，另提跨專案契約變更。

## 驗收順序

1. 建置同一服務兩個版本和其中一版的兩次 run，驗證清單與正式選擇紀錄。匯入一次性資料庫，分別記錄上線、並存及回滾。
2. 由 Charlotte 以合成事件時間查正式版本，逐一核對符號、錯誤碼與位置。換用不同 read grant，驗證授權範圍。
3. 重播 C1、C4、C15、C34。刻意換錯 manifest、撤銷讀權、移除關聯，各自保留正確缺口。跨 repo 分別記錄版本、驗收命令與結果。
