# Charlotte 工作規範

讓客服憑報案線索定位疑似故障、確認通知正確的當班人員，並在原案追蹤認領。AI 只提供可查證的假設與建議，不選收件人、不代發通報或對外回覆。

- **產品行為**依[主規格](docs/requirements/spec.md)與[合成驗收](docs/requirements/acceptance.md)。設計與審查說明變更對定位、錯派、等待或交接的影響。
- **接續工作**查[交接](docs/tracking/handoff/start.md)與[追蹤規則](.agent-rules/tracking.md)。保留 Dropbox／Maestral 現況，提交前載入 `smart-commit`。新增模組查[目錄職責](.agent-rules/project-structure.md)與[技術選型](.agent-rules/tech-stack.md)。
- **介面變更**先讀[架構](docs/architecture/overview.md)。工作台沿用[操作流程](docs/architecture/workbench.md)與[視覺規範](DESIGN.md)。先核對設計版本、側欄版型與產品特例，依該文件的聯動規則與前端回歸驗收。
- **驗收**依[驗收細則](.agent-rules/verification.md)，主流程變更用同一合成案驗證受影響環節及失敗情境。

公開程式、文件、測試與 CI 僅用可獨立重播的合成資料。真實服務、內部路由、專有 SDK 映射、日誌、快照及試點結果留在部署端。所有測試在實體 `~/workspace/` 下的隔離副本執行，本機部署、私有設定與結果只放副本根目錄的 `local/` 或 `.local/`。私有資料即使移出目錄仍禁止提交或強制加入。提交前以 `git diff --cached --name-status` 核對清單。
