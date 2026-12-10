# Charlotte

Charlotte 讓客服用畫面錯誤碼和發生時間受理案件，並讓工程師沿同一份調查紀錄查看候選、事件時間線和事發版本。調查流程可離線重播，模型分析由站點選擇啟用。

在 Charlotte 專案根目錄使用 Python 3.12 以上與已安裝的 Dogstack Python 套件。開發環境可從 `~/workspace/dogstack` 安裝。重播使用本機 PostgreSQL 16 以上，須提供 `pg_trgm` 與 `pgvector`。將 `DOGSTACK_TEST_DSN` 設為可建立拋棄式資料庫及角色的測試管理連線，憑證由本機環境提供。

```sh
python3 -B -m fixtures.dogstack.seed --verify-cli python3 -B -m unittest discover -s tests -v
python3 -B -m fixtures.dogstack.seed python3 -B -m charlotte replay all
python3 -B -m fixtures.dogstack.seed python3 -B -m charlotte replay C6 --view support
```

重播程式從 `~/workspace/dogstack/db/migrations` 載入 Flyway SQL。開發時可用 `CHARLOTTE_DOGSTACK_MIGRATIONS` 指定已安裝版本對應的 migration 目錄。程式會匯入合成資料並在結束時清理測試資料庫及登入角色。

`replay` 可選 `C1` 至 `C6` 或 `all`。公開資料均為合成資料。接上部署端設定後，以 `investigate` 受理、篩選或重試同一案件，再以 `report` 依目前權限讀取修訂。[操作與站點設定](docs/guides/incident-workflow.md)

試點 Workspace 會在保存確定性時間線時建立背景工作。原使用者可透過 `advance` 送件與追蹤。C7–C9 以本機 PostgreSQL 與 Corgi HTTP 替身重播。[Corgi 背景調查與試點](docs/guides/background-investigation.md)
