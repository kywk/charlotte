# 技術堆疊

[主規範](../AGENTS.md) · [系統架構](../docs/architecture/overview.md)

| 範圍 | 定案 |
|---|---|
| 服務 | Go 模組化單體，API 與 Worker 可合併或分離；REST 契約見 [OpenAPI](../docs/architecture/openapi.yaml)。 |
| 前端 | Vue 3、TypeScript、Vite、Pinia、Vue Router、Element Plus，可內嵌於 Go 執行檔。 |
| 儲存 | PostgreSQL、Flyway（V1–V13）、pgvector；附件採私有本機或 S3 相容儲存。 |
| 調查 | 多座 ELK 唯讀、Raggle Python 轉接器、Bloodhound 同版 CodeGraph。 |
| AI 與身分 | 出站模型／直接或 Corgi A2A 經 Rudy；唯讀 MCP；OIDC、OAuth 2.0、LDAP 與本機帳號。 |
| 維運 | Linux、systemd、Docker Compose、OpenTelemetry、Prometheus。 |

工具鏈版本見 [.tool-versions](../.tool-versions)，升級時同步更新建置、CI 與部署腳本。
