# 技術選型

[主規範](../AGENTS.md) · [系統架構](../docs/architecture/overview.md)

| 範圍 | 定案 |
|---|---|
| 服務 | Go 模組化單體，API 與 Worker 可合併或分離。REST 契約見 [OpenAPI](../docs/architecture/openapi.yaml)。 |
| 前端 | Vue 3、TypeScript、Vite、Pinia、Vue Router、Element Plus。可內嵌 Go。 |
| 儲存 | PostgreSQL、Flyway、pgvector。附件使用私有本機檔案或 S3 相容服務。 |
| 調查 | 多座 ELK 唯讀、Raggle Python 轉接器、Bloodhound 同版 CodeGraph。 |
| AI 與身分 | 出站的模型、直接或 Corgi A2A 經 [Rudy](https://github.com/kywk/rudy)。唯讀 MCP。OIDC、OAuth 2.0 及獨立部署帳號。 |
| 維運 | Linux、systemd、Docker Compose、OpenTelemetry、Prometheus。 |

第 1 批核對工具鏈與部署端支援版本，將實測版本固定在建置及相依管理設定，後續同步維護。
