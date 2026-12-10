# 受理、排查與交接

> 註：本文件中 Dogstack 舊快照契約、`SnapshotIndex` 與自有 Locator 定位資料的描述，將被 Dogstack ADR 0001（`~/workspace/dogstack/docs/adr/0001-rebuild-on-postgresql-entity-relation-model.md`）取代；改寫計畫見 [P3](../tracking/tasks.md#配合-dogstack-重建p3)。

## 用合成事件操作一次

在 Charlotte 根目錄執行以下指令，建立僅供目前本機帳號操作的合成站點設定。`local/` 供本機案件與設定使用，已由 Git 忽略。

```sh
export PYTHONPATH="$PWD/../dogstack${PYTHONPATH:+:$PYTHONPATH}"
python3 -B - <<'PY'
import json
import os
import pwd
from pathlib import Path

fixtures = Path("fixtures").resolve()
config = json.loads((fixtures / "replay.json").read_text())
for target in config["targets"].values():
    target["synthetic_events"] = str(fixtures / target["synthetic_events"])
snapshots = config["dogstack"]["snapshots"]
config["dogstack"]["snapshots"] = {ref: str(fixtures / path) for ref, path in snapshots.items()}
config["case_db"] = "cases.sqlite3"
config["readers"] = {pwd.getpwuid(os.getuid()).pw_name: {
    "demo-blue": {"role": "support", "cases": ["demo-intake"]},
}}
Path("local").mkdir(exist_ok=True, mode=0o700)
Path("local/synthetic-site.json").write_text(json.dumps(config, indent=2))
PY

python3 -B -m charlotte --config local/synthetic-site.json investigate \
  --target demo-blue --case demo-intake --code E-17 --at 2026-01-15T14:10

python3 -B -m charlotte --config local/synthetic-site.json investigate \
  --target demo-blue --case demo-intake --reference demo-ref-second

python3 -B -m charlotte --config local/synthetic-site.json report \
  --target demo-blue --case demo-intake --revision 1
```

第一次受理回傳兩個同碼候選及命中時間，補上參照編號後收斂到第二筆。可用 `--screen`、`--service` 或 `--reference` 增加線索，或用 `--select` 帶入報告中的候選 ID。新案件須提供 `--code` 和 `--at`。時間可自帶 UTC 位移，也可配合 `--timezone Asia/Taipei`。缺少明確時區、沒有站點預設值，或夏令時間使當地時間有歧義時，CLI 回傳需補資訊，搜尋尚未執行。

每次 `investigate` 以同一案件識別新增修訂。已輸入的欄位可在下次沿用，原報案時間、畫面碼及站點範圍綁定在案件上。`report` 預設讀取最新修訂，來源中斷後可指定舊修訂接手。案件資料庫保存正規化證據、查詢條件及狀態，同一修訂內的相同查詢 ID 只會執行一次。

## 站點與資料權限

`--config` 指向由部署管理者提供的 JSON。相對路徑以設定檔所在目錄為準。下例使用保留網域和合成設定。

```json
{
  "case_db": "cases.sqlite3",
  "readers": {
    "support-user": {"blue": {"role": "support", "cases": ["INC-123"]}},
    "engineer-user": {"blue": {
      "role": "engineer", "cases": ["INC-123"],
      "source_repos": [["counter", "synthetic/blue-counter"]]
    }}
  },
  "targets": {
    "blue": {
      "environment": "sandbox", "application": "checkout", "services": ["counter", "inventory"],
      "codes": {"E-17": ["CHECKOUT_FAILED"]}, "default_timezone": "Asia/Taipei",
      "window_seconds": 60, "result_limit": 100, "query_seconds": 3,
      "correlation": true, "followup_limit": 2, "analysis_seconds": 5,
      "source_repos": [["counter", "synthetic/blue-counter"]],
      "elk": {
        "endpoint": "https://elk.example.test", "indices": ["synthetic-blue"],
        "api_key_env": "CHARLOTTE_BLUE_ELK_API_KEY",
        "fields": {
          "timestamp": "@timestamp", "event_id": "event.id", "environment": "deploy.env",
          "application": "app.id", "service": "service.name", "error_code": "error.code",
          "trace_id": "trace.id", "span_id": "span.id", "parent_span_id": "parent.id",
          "correlation_id": "relay.id", "artifact_id": "build.id", "instance_id": "instance.id",
          "symbol": "error.symbol", "outcome": "event.outcome", "screen": "screen.name",
          "reference": "screen.ref"
        }
      }
    }
  }
}
```

- CLI 以本機 OS 帳號識別讀者。多人服務由受信任的部署端驗證登入身分，供應同樣的案件授權並呼叫 `investigate` 和 `view_report`。設定與案件資料庫由服務帳號保管。資料庫要求只對擁有者開放。
- `readers` 明列讀者可用的站點和案件。客服可看候選代號、命中時間和待補問題。工程師可回查有權限的事件、查詢與原因證據。程式參照另受站點與讀者的 `(service, repo)` 授權交集限制，既有修訂也依目前授權呈現。
- 每個 ELK 金鑰只需指定索引或別名的 `read` 權限。站點映射指定單值欄位，識別欄位使用可做精確比對的 keyword，`event_id` 應在站點索引內唯一且可排序。`outcome` 使用 `error`、`timeout` 或 `ok`。其他值記為 `unknown`。[Elasticsearch 搜尋 API](https://www.elastic.co/docs/api/elasticsearch/v8/operation/operation-search)
- ELK 以 HTTPS 送出固定 `_search`，拒絕重新導向，使用排序、時間窗和筆數上限。回應只取指定欄位，並在 Charlotte 再核對環境、應用、服務、時間與查詢條件。站點未設定選用欄位時，對該欄位的查詢回傳 `unsupported`。[Elasticsearch 欄位投影](https://www.elastic.co/docs/reference/elasticsearch/rest-apis/retrieve-selected-fields)

## 事發版本與來源參照

站點可在頂層加入 `dogstack`。`snapshots` 將發行快照參照對應至 Dogstack v1 JSON，`deployments` 以 `target` 分配部署生效區間，再由 Dogstack 依環境、服務、事件時間、實例與產物識別篩選。Charlotte 把 CI 匯出的快照載入記憶體索引，以精確的 `snapshot_ref` 查授權快照，記錄 commit、擷取器版本與內容摘要。版本並存時保留所有候選，已選定的事發版本才提供程式位置。[合成快照與部署區間](../../fixtures/replay.json)

Dogstack v1 的索引入口以操作和欄位關聯為主。目前 `locations` 由部署端提供，逐筆以 `snapshot_ref` 和 `content_digest` 綁定快照，再提供 `file`、`line` 或 `symbol`，以及選用的 `error_code`。有符號時先查精確符號，接著可用錯誤碼定位。Dogstack 部署記錄或快照無法取得時，事件時間線仍可接手。`ambiguous`、`pending_snapshot`、`no_deployment` 和 `unavailable` 各有狀態，定位資料過期則標記 `source_location_missing`。

## 選用的模型分析

正式站點使用 Corgi Gateway。合成日誌站點可將 `targets.<target>.model_adapter` 設為受信任的 `module:callable`。函式收到 `packet` 和 `timeout`（秒），可把時限傳給模型客戶端。逾時後回來的結果會捨棄。CLI 可用 `--no-model` 逐次停用。[Corgi 背景調查與試點](background-investigation.md)

`packet` 提供案件內的事件代號、服務代號、相對時間、狀態、程式位置代號和允許提出的補查。識別欄位用 `[REDACTED]`，事件原文、實際查詢識別碼、檔名、原始碼及站點密鑰留在調查器一側。Adapter 以 JSON 物件回傳 `hypotheses` 或 `lookups`。範例中的 `E-…`、`L-…` 應取自該輪收到的證據代號。

```json
{
  "hypotheses": [{"statement": "畫面失敗可能與上游逾時有關。", "support": ["E-…", "L-…"], "against": []}],
  "lookups": [{"kind": "correlation", "event": "E-…"}]
}
```

Charlotte 只接受已選候選中原先可見的事件代號及已啟用的補查種類。實際查詢的識別碼由該事件取回，時間與範圍沿用本次案件。站點啟用關聯補查時，該欄位需能在同一站點與時間窗內識別同一筆流程。自動和模型補查共用筆數與時間上限。補查超限、重複或越界時，報告保留決策和既有的證據。模型故障時，確定性時間線、版本和已有的原因假設仍可讀取。

## 離線重播與驗收

```sh
python3 -B -m charlotte replay all
python3 -B -m charlotte replay C6 --view support
python3 -B -m unittest discover -s tests -v
```

| 案例 | 固定輸入及驗收輸出 |
|---|---|
| C1 | `14:03 +08:00` 對應 `06:03Z`。唯一 `trace-c1` 橫跨 `counter` 和 `inventory`，保留 `C1-display`、逾時與成功事件，程式位置連到 counter v2、inventory v1。 |
| C2 | `14:10` 保留距報案各 −9 秒及 +9 秒的兩個候選。加入 `demo-ref-second` 後只選第二筆並保留依據。 |
| C3 | `14:20` 三次重播分別回傳 `empty`、`timeout`、`unavailable`。`14:22` 保留 `C3-orphan` 和缺失的父 span；`14:24` 以同案關聯識別找到 `C3-correlated-root`。 |
| C4 | `14:30` 的 `C4-before-rollback` 仍指向 v2；`14:40` 同時列 v1 與 v3；`14:42` 依實例及建置識別解析 v3。 |
| C5 | `14:50` 模型失效時仍有兩個事件與版本。跨案件補查或引用遭拒，重複 trace 補查也不會送出。 |
| C6 | 藍、綠站點同為 `15:03`、`E-17` 且共用 trace 及畫面參照。每份報告僅列該站點的事件。合成模型封包可核對 `[REDACTED]`，客服檢視可核對候選與可公開進度。 |

事件可依 `log.document_id` 回到[合成事件](../../fixtures/events.json)，程式座標可依 `snapshot_ref`、commit 和摘要回到[合成快照](../../fixtures/snapshots)。公開驗收使用合成資料和 ELK HTTP 替身。部署端盲測與歷史案件準確度留待有授權的私有環境驗證。
