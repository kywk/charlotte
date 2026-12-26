# Charlotte 工作規範

客服在原案核對故障證據、確認值班窗口並追蹤認領。AI 只能建議，不選收件人、不發通報或對外回覆。審查時說明對定位、錯派、等待或交接的影響。

- 接手先看[交接](docs/tracking/handoff/start.md)與[追蹤規則](.agent-rules/tracking.md)。新增模組對照[目錄職責](.agent-rules/project-structure.md)與[技術選型](.agent-rules/tech-stack.md)。
- 產品依[主規格](docs/requirements/spec.md)與[合成驗收](docs/requirements/acceptance.md)。介面先讀[架構](docs/architecture/overview.md)，工作台依[操作流程](docs/architecture/workbench.md)及[設計版本、聯動與回歸](DESIGN.md)。
- 依[驗收細則](.agent-rules/verification.md)用同一合成案重播受影響流程與失敗情境。測試和產物只放實體 `~/workspace/` 隔離副本，本機部署、私有設定與結果限副本根目錄 `local/` 或 `.local/`。
- 公開程式、文件、測試與 CI 只用可獨立重播的合成資料。真實服務、內部路由、專有 SDK 映射、日誌、快照及試點結果留在部署端，移出私有目錄也不得提交或強制加入。
- 保留 Dropbox／Maestral 現況。提交前載入 `smart-commit`，用 `git diff --cached --name-status` 核對清單。
