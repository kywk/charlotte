# 驗證原則

[主規範](../AGENTS.md) · [驗收指南](../docs/guides/verification.md)

- 所有測試、建置與產物一律在實體 `~/workspace/` 隔離副本執行，來源目錄保持乾淨。
- 完整公開驗收須沿用[同案驗收主線](../docs/requirements/acceptance.md#一條跨批次的驗收主線)並零略過通過[合成矩陣](../docs/requirements/acceptance.md)。
- 文件、契約與整合測試分開回報，明確列出輸入、結果、替身、未驗範圍與缺口；合成結果不得代替[部署端私有試點](../docs/requirements/fault-routing.md)。
