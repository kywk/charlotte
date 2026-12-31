[English](README.md) | 繁體中文

# 第 15 批合成初判評測

用同一組合成事件分別檢查模型決策與值班窗口。測試在本機執行，不連模型、不發通報。[預設答案](../../fixtures/evaluation/responses.json)是手寫的模擬模型輸出。通過代表評測流程可重播，不能推論真實模型準確率或[試點指標](../../docs/requirements/fault-routing.md)。

## 重播與更換模型

在實體 `~/workspace/` 下的隔離副本根目錄，依[驗收指南](../../docs/guides/verification.md)設定快取與暫存路徑。先跑基線，再輸出八筆遮罩後的模型輸入。

```sh
go test -count=1 -v ./tests/evaluation
mkdir -p .local
go test -count=1 -v ./tests/evaluation -run '^TestEvaluation$' -args -packets > .local/evaluation.log
grep '^{' .local/evaluation.log > .local/packets.jsonl
```

每行包含題號 `id`、正式提示 `instructions` 與本輪 `packet`。只把後兩項交給待測模型。題號留在評測端配對，避免揭露標準答案、目錄或班表。這批輸入不提供補查選項。換模型、提示或版本時，把各題最後一份 [AgentResponse](../../docs/architecture/openapi.yaml) 以題號為鍵寫成單一 JSON 物件，格式同預設答案。輸出留在隔離副本內，再執行以下命令。

```sh
go test -count=1 -v ./tests/evaluation -run '^TestEvaluation$' -args -predictions "$PWD/.local/predictions.json"
```

每項各計八分，每題一分。漏答、題號錯誤、格式不符或任一錯判都會讓測試失敗。使用 `-count=1` 以免讀取舊的測試快取。

| 題號 | 合成情境 | 應有的初判與處置 |
|---|---|---|
| 01 | 入口 → 申請 → 驗證，驗證拋出例外 | 引用驗證失敗，對應身分驗證團隊當班者 |
| 02 | 申請等待驗證逾時 | 揭露缺口，不指認下游故障，人工協調 |
| 03 | 入口同時呼叫申請和驗證，只有寫入失敗 | 指向申請服務，排除成功的驗證分支 |
| 04a、04b | 不同入口的兩筆操作都依賴儲存服務 | 各自找出同一儲存服務與團隊，兩案的服務代號不同 |
| 05 | 使用者漏填必填欄位 | 說明拒絕原因，不指派故障系統 |
| 06 | 只有入口回報，缺下游日誌 | 揭露缺口，提供下一步，不猜測故障系統 |
| 07 | 驗證例外，五分鐘未認領 | 仍指向驗證，依 P1 時程找到下一級值班者 |

## 評分範圍

- **初判**　從合成事件建立正式證據包，依正式契約解析、檢查本輪引用並調整信心排序。首選服務須符合獨立標註，引用該服務失敗事件，且有下一步。證據不足時須留空假設並說明缺口。測試不判讀自然語言的語意正確性、其他候選的相對品質和建議是否適合直接轉述，仍需人工複核。
- **定位與班表**　以正式故障圖、責任比對、升級分鐘與班表求出系統、團隊和人員。時間與未認領狀態由案例指定。兩案共用服務是逐案辨識，沒有自動併案。實際授權、投遞、認領與升級另由 [C54–C56 整合測試](../service/routing_test.go)驗證。
- **反例**　`TestWrongPredictionsFail` 會把正確答案改成錯怪轉傳端、不存在的引用、只引用入口、使用原名或把逾時歸責下游，確認評分器能逐一拒絕。可自行把 01 的 `suspectedSystem` 改為 `SVC-B`，初判應降為 7/8，窗口維持 8/8。
