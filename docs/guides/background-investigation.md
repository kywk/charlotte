# Corgi 背景調查與試點

> 本頁只適用於舊 Python 原型。新版以[架構](../architecture/overview.md)與[交接](../tracking/handoff/start.md)為準。

`investigate` 先保存確定性時間線。選定候選後，啟用中的 Workspace 會在同一筆 SQLite 交易建立第一輪待送工作。客服可以離頁，工程師可隨時用 `report` 讀取指定修訂。部署端排程器使用原使用者身分推進工作。每次 `advance` 送件或查詢一次，查到成功結果時驗證並處理該輪提案。

```sh
python3 -B -m charlotte --config local/site.json report \
  --target demo-blue --case demo-incident --revision 1
python3 -B -m charlotte --config local/site.json advance \
  --target demo-blue --case demo-incident --revision 1
```

CLI 以目前 OS 帳號為原使用者。多使用者宿主可呼叫 `advance_background`，傳入登入後的穩定身分 ID，以及每次呼叫都載入目前授權的 `get_site`。排程至少保存目標、案件、修訂與原使用者。用 `report` 讀取的客服和工程師都須有案件權限。推進作業限原使用者，修訂更新後只推進最新修訂。

## 租戶與資料配置

兩個合成租戶使用同一個 Agent ID `incident-analysis`。Corgi 管理者須在各自的 Project／Workspace 分配同一核准版本的 skill 和 Agent 執行設定。正式設定放在 `local/` 或站點的私有設定空間。合成範例使用保留網域與測試替身。[完整站點設定](../../fixtures/gateway-site.json)

| 欄位 | 配置 |
|---|---|
| `gateway.origin` | Corgi HTTPS origin。loopback HTTP 可供隔離測試。 |
| `gateway.tenants` | 每租戶一個專屬 Project 與 Project key。設定檔只填 `project_id` 與密鑰環境變數名稱 `project_key_env`。 |
| `targets.<target>.gateway` | 配置 `tenant_id`、`workspace_id` 和已分配的 `agent_id`。同一租戶的不同環境各有獨立 Workspace。目標名稱是案件儲存的命名空間。 |
| `gateway.pilot` | 一組 `tenant_id` 和 `workspace_id`。設為 `null` 即停止新送件、輪詢與 AI 補查。 |
| `readers` | 以驗證後的身分 ID 為鍵，逐目標列出 `tenant_id`、客服或工程師角色、可讀案件與選用的 `source_repos`。工程師的 repo 權限另取站點與讀者授權的交集。 |
| `dogstack.targets.<target>` | 消費系統、同一個 Corgi Project／Workspace、讀者角色連線環境變數，以及選用的部署環境與服務對映。 |
| `gateway.source_datasets` | 每筆記錄資料擁有者 `owner`、准許的 `tenant_ids` 與 `snapshots`。快照以 service、repo、snapshot ref 及 SHA-256 內容摘要指定版本。共讀範例開放 counter 的第二版快照。 |

案件、候選、日誌及證據參照、AI 回應、任務收據、SQLite 資料庫與密鑰均屬各站點私有資料。觀測來源按租戶配置獨立索引和唯讀憑證，確認別名也指向該租戶的資料。Dogstack 部署歷程按目標配置，共讀授權只涵蓋明列的快照版本。查詢、送出背景分析、套用結果和讀取修訂時，Charlotte 依目前租戶、案件、repo 授權與 Dogstack 讀權核對證據。若原使用者是客服，該輪來源資料以其權限擷取，工程師可用自己的身分另建修訂補齊有權讀取的來源。

既有 SQLite 可直接查詢。把既有目標接至 Gateway 時，先確認原案件的歸屬，並在該目標加上 `legacy_tenant_id` 和新的讀者租戶授權。此欄須等於目前配置的租戶。之後建立的修訂帶有租戶識別。保留同一目標原有的資料邊界。

## Corgi 與宿主的回應契約

Charlotte 依 Corgi 的 `contracts/http-v1.md` 使用消費端 `POST /v1/tasks` 和 `GET /v1/tasks/{id}`。每次請求以 Project key 驗證，`X-Gateway-User-ID` 為原使用者。送件 body 固定四個欄位。SQLite 先保存冪等鍵與內容，收到 202 後再保存任務 ID。受理回應遺失時，重送原內容、原身分與原鍵。

- Charlotte 的 `input` 含 `operation_id`、UTC `deadline` 與 `evidence`。Agent 從 `evidence` 取得經遮罩的事件、程式位置代號及可提出的補查。原始日誌、案件識別、檔名、密鑰和查詢值留在站點。
- Worker 於呼叫模型前檢查 `deadline`，並將剩餘時間傳給執行端。宿主收到已驗證的 Corgi assignment 與結構化答案後，呼叫 `publish_result(store, assignment, answer)`。Worker 將回傳參照帶入 Corgi v1 的 attempt `finish`，以 `status: succeeded`、原 `lease_version` 與 `reclaimed: true` 完成租約。assignment 含完整 `input`、Project／Workspace／原使用者／Agent、task ID、attempt ID 與租約版本。
- 結果由宿主保存於私有 SQLite。參照綁定 assignment 的範圍、租約和該輪完整輸入。憑證、已驗證的 assignment 和結果交付由宿主控制。Agent 的輸出限於假設與補查提案，引用須來自該輪送出的證據。套用前再核對目前案件、候選、權限及快照版本。[輸出格式](incident-workflow.md#選用的模型分析)
- 補查必須來自選定候選最初的時間線，查詢使用原時間窗和現行站點政策。案件共用 `analysis_seconds` 的絕對截止時間與 `followup_limit`，包含規則補查、背景輪次及修訂切換。期限涵蓋排隊和重啟時間。完成時間在期限內的既有結果，恢復輪詢後仍可驗證。期限過後可核對送件收據和任務狀態，Worker 依輸入中的截止時間停止分析，Charlotte 停止新增補查或分析輪次。

宿主驗證 Corgi bearer 與該次工具授權後，可呼叫 `Site.tool_resolver(target_name, case_id, metadata, task_id=...)`。宿主應以已驗證的任務識別與案件範圍傳入選定候選的事件。metadata 提供 `user_id`、`project`、`workspace`、`task` 與附時區的 `expires_at`。Charlotte 再核對案件、綁定及期限，使用固定用途 `incident-analysis` 向 Dogstack 查詢。確定性受理、報告與宿主執行的補查沿用受信任的登入身分。

工程師檢視列出每輪送件重試與輪詢錯誤次數、可查證的假設引用、補查決策和階段耗時。來源查詢、版本解析為本機耗時。排隊與執行用 Corgi Task 的狀態與時間戳計算，輪詢跳過領件時保留未知值。客服看到可公開的案件進度。

## 本機局部驗證、PM 整合與站點驗收

```sh
python3 -B -m fixtures.dogstack.seed python3 -B -m unittest discover -s tests -p test_background.py -v
```

| 案例 | 可觀察輸出 |
|---|---|
| C7 | 受理前已有時間線。遺失一次 202 後重送相同請求。完成補查後若程序中斷，恢復時沿用已保存的收據。後續輪次與修訂沿用同一截止時間和查詢上限。 |
| C8 | 原候選仍可按修訂讀取。並行切換候選後，舊結果留在原任務。repo 權限或版本授權撤銷後，相關來源與模型假設退出檢視。跨案請求、已換候選的事件與未知引用遭拒。 |
| C9 | 兩租戶讀到同一授權快照，各自只讀自己的案件與日誌。跨租戶查詢和結果參照遭拒。Gateway 故障、任務失敗或取消時可讀確定性時間線。停用試點後操作仍可查閱和受理。 |

PM 在整合環境執行 C1–C9 的測試套件。測試使用本機 PostgreSQL 與 ELK、Corgi HTTP 替身，可在無外部網路時執行。

```sh
mkdir -p .local
TMPDIR="$PWD/.local" python3 -B -m fixtures.dogstack.seed --verify-cli python3 -B -m unittest discover -s tests -v
```

正式站點需完成 Corgi Project、Workspace、Agent／skill 及密鑰授權，核對登入身分對映、排程器與 Worker 結果交付，取得日誌與快照資料擁有者核准，再啟用一個試點 Workspace。停用演練把 `pilot` 設為 `null`，確認既有修訂仍可追溯。已交付 Corgi 的任務沿用原截止時間，由維運核對狀態。正式效能、盲測和試點資料由站點私有保存。
