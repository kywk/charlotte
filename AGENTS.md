# Charlotte 工作規範

客服在原案核對故障證據、確認值班窗口並追蹤認領。AI 只提假設與建議，不選收件人、不發通報、不對外回覆。審查時說明對定位、錯派、等待或交接的影響。

## 主規範與細則索引

本檔為專案唯一主規範；執行對應任務前先讀取相關細則，衝突時以本檔與使用者指令為準。

| 細則 | 用途 |
| --- | --- |
| [tech-stack.md](.agent-rules/tech-stack.md) | 技術堆疊 |
| [project-structure.md](.agent-rules/project-structure.md) | 目錄結構描述 |
| [tracking.md](.agent-rules/tracking.md) | 工作追蹤 |
| [verification.md](.agent-rules/verification.md) | 驗證原則 |

## 核心契約與紅線

- **產品與架構**：行為依[主規格](docs/requirements/spec.md)與[合成驗收](docs/requirements/acceptance.md)，API 依 [OpenAPI](docs/architecture/openapi.yaml)，架構依[總覽](docs/architecture/overview.md)，工作台依[流程](docs/architecture/workbench.md)與 [DESIGN.md](DESIGN.md)，文件總覽見 [docs/README.md](docs/README.md)。
- **隔離與隱私**：測試、建置與產物一律在實體 `~/workspace/` 隔離副本執行；私有設定與試點結果限副本根目錄 `local/` 或 `.local/`。公開程式、文件、測試與 CI 嚴禁真實服務、內部路由、專有 SDK 映射、日誌、快照與試點數據。
- **同步與提交**：保留 Dropbox／Maestral 現況；提交前載入 `smart-commit` 並以 `git diff --cached --name-status` 核對清單。
