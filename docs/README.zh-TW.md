[English](README.md) | 繁體中文

# Charlotte 文件總索引

本頁按角色與目錄整理專案全部文件。英文版放在 `docs/en/` 的相同路徑。根目錄另提供 [README](../README.zh-TW.md)、[DESIGN.md](../DESIGN.md)、[GLOSSARY.md](../GLOSSARY.md)、[PRODUCT.md](../PRODUCT.md) 與 [AGENTS.md](../AGENTS.md)。

## 依角色快速入口

| 角色 | 建議先讀 |
| --- | --- |
| **新進開發者** | [本機開發指南](guides/local-development.md) → [架構總覽](architecture/overview.md) → [資料模型](architecture/data-model.md) → [OpenAPI](architecture/openapi.yaml) |
| **維運與部署管理員** | [部署設定指南](guides/configuration.md) → [安裝、升級與復原](guides/deployment.md) → [營運與輪班](guides/operations.md) → [故障排除 Runbook](guides/troubleshooting.md) |
| **串接者** | [API 與整合](architecture/interfaces.md) → [OpenAPI](architecture/openapi.yaml) → [分析契約](architecture/analysis.md) |
| **產品與前端重建** | [主規格](requirements/spec.md) → [DESIGN.md](../DESIGN.md) → [工作台操作](architecture/workbench.md) → [合成驗收矩陣](requirements/acceptance.md) |
| **接手進度與驗收** | [交接入口](tracking/handoff/start.md) → [任務表](tracking/tasks.md) → [驗收指南](guides/verification.md) |

## 目錄總覽

- **`docs/requirements/`（需求與驗收）**：[主規格](requirements/spec.md)、[合成驗收矩陣](requirements/acceptance.md)、[故障定位與通報試點](requirements/fault-routing.md)。
- **`docs/architecture/`（架構與契約）**：[總覽](architecture/overview.md)、[資料模型](architecture/data-model.md)、[介面與時序](architecture/interfaces.md)、[OpenAPI](architecture/openapi.yaml)、[工作台流程](architecture/workbench.md)、[多座日誌](architecture/log-sources.md)、[分析契約](architecture/analysis.md)、[定位與通報規則](architecture/fault-routing.md)、[索引契約](architecture/index-contract.md)。
- **`docs/adr/`（架構決策紀錄）**：ADR 0001–0012，記錄關鍵技術與領域邊界決策。
- **`docs/guides/`（操作與實務指南）**：
  - [部署設定指南](guides/configuration.md) — 全環境變數、核准清單 JSON、反向代理、Raggle 雙釘版與離線預檢
  - [安裝、升級與復原](guides/deployment.md) — 發布包、systemd、Docker Compose、備份與回切
  - [營運、保存與輪班](guides/operations.md) — 日誌、分析管道、MCP、附件、通知、保存期限、Prometheus 與輪班
  - [本機開發與除錯](guides/local-development.md) — 工具鏈、隔離副本、前後端測試與新增遷移／API
  - [多語系架構指南](guides/i18n.md) — `en`／`zh-TW` 語系設計、擴充新語系與測試契約
  - [故障排除 Runbook](guides/troubleshooting.md) — 資料庫、ELK、AI 管道、版本查證、通報與附件排查
  - [批次驗收指南](guides/verification.md) — 合成重播與 CH-43 私有預檢
  - [LDAP 登入](guides/ldap.md) · [服務發版取證](guides/evidence.md)
- **`docs/research/`（研究資料）**：公開可分享的技術調研與評測筆記（見 [research/README.zh-TW.md](research/README.zh-TW.md)）。
- **`tests/evaluation/`（合成評測）**：[評測說明](../tests/evaluation/README.zh-TW.md)。
- **`docs/tracking/`（追蹤與交接）**：[任務表](tracking/tasks.md)、[分批計畫](tracking/implementation-plan.md)、`devlog/` 與 `handoff/`。
