# 成果驗收

[主規範](../AGENTS.md) · [驗收指南](../docs/guides/verification.md)

按[批次計畫](../docs/tracking/implementation-plan.md)及[合成矩陣](../docs/requirements/acceptance.md)重播，記錄輸入、結果與缺口。第 1–7 批範圍為 C1–C40，含故障定位與通報的最終公開驗收須涵蓋 C1–C60，不得略過。局部驗證須列出實際範圍。文件、契約檢查與產品整合測試分開回報。

所有測試與產物在執行主機真實的 `~/workspace/` 下。需要專案的私有相對目錄時，在該處建立隔離工作副本，再使用副本的 local/ 或 .local/。先核對實體路徑，禁止寫回同步目錄。
