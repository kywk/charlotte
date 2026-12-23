# 成果驗收

[主規範](../AGENTS.md) · [驗收指南](../docs/guides/verification.md)

按[批次計畫](../docs/tracking/implementation-plan.md)及[合成矩陣](../docs/requirements/acceptance.md)重播，記錄輸入、結果與缺口。最終驗收 C1–C40 不得略過。文件、契約檢查與產品整合測試分開回報。

所有測試與產物在執行主機真實的 `~/workspace/` 下。需要專案的私有相對目錄時，在該處建立隔離工作副本，再使用副本的 local/ 或 .local/。先核對實體路徑，禁止寫回同步目錄。

原型的 PostgreSQL 與 CLI 測試只供歷史比對。需要重播時在隔離副本根目錄執行，C1–C9 略過數須為零。

```sh
python3 -B -m fixtures.dogstack.seed --verify-cli python3 -B -m unittest discover -s tests -v
```
