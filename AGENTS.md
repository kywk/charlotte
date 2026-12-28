# Charlotte 工作規範

客服在原案核對故障證據、確認值班窗口並追蹤認領。AI 只提假設與建議，不選收件人、不發通報、不對外回覆。審查時說明對定位、錯派、等待或交接的影響。

- **接手與追蹤**：進度看[交接入口](docs/tracking/handoff/start.md)與[任務表](docs/tracking/tasks.md)，完成任務後同步更新交付、版本、證據與待驗項目。
- **產品與契約**：行為依[主規格](docs/requirements/spec.md)與[合成驗收](docs/requirements/acceptance.md)，API 依 [OpenAPI](docs/architecture/openapi.yaml)，系統架構依[總覽](docs/architecture/overview.md)。
- **工作台與視覺**：互動依[工作台流程](docs/architecture/workbench.md)，畫面、雙主題 Token、斷點與回歸依 [DESIGN.md](DESIGN.md)。
- **隔離與測試**：測試、建置與產物一律在實體 `~/workspace/` 隔離副本執行；本機部署、私有設定與試點結果限副本根目錄 `local/` 或 `.local/`。公開完整驗收須零略過通過[合成矩陣](docs/requirements/acceptance.md)，文件、契約與整合分開回報，合成結果不得代替[私有試點](docs/requirements/fault-routing.md)。
- **隱私與提交**：公開程式、文件、測試與 CI 只用可獨立重播的合成資料；真實服務、內部路由、專有 SDK 映射、日誌、快照與試點結果留在部署端，嚴禁提交。保留 Dropbox／Maestral 現況；提交前載入 `smart-commit` 並以 `git diff --cached --name-status` 核對清單。
