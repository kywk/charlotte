# Charlotte

客服憑操作描述即可取得案號。Charlotte 從一座或多座 ELK 辨識請求，依事發時的部署版本查證程式，再由 AI 提供可核對的原因假設。客服與工程師沿同一份紀錄接手。

**第 1 批已提供登入、成員管理與服務基礎。** Go API 與 Worker 可合併或分離執行，Vue 3 工作台顯示目前身分、可選系統與團隊。資料由 PostgreSQL 保存。建案與案件追蹤從 CH-23 開始。

[從空庫重播第 1 批](docs/guides/verification.md) · [啟動與設定](docs/guides/operations.md) · [驗收紀錄](docs/tracking/devlog/phase-1.md)

## 開工

先讀[交接文件](docs/tracking/handoff/start.md)，再從[任務表](docs/tracking/tasks.md)領取工作。[分批計畫](docs/tracking/implementation-plan.md)列出每批展示流程及完成條件。

| 需要查閱 | 入口 |
|---|---|
| 產品範圍 | [規格](docs/requirements/spec.md) · [詞彙表](GLOSSARY.md) · [合成驗收](docs/requirements/acceptance.md) |
| 系統與介面 | [架構與流程圖](docs/architecture/overview.md) · [資料模型](docs/architecture/data-model.md) · [ADR](docs/adr/) |
| 使用者操作 | [九個工作畫面](docs/architecture/workbench.md) · [整合指南](docs/architecture/interfaces.md) · [OpenAPI](docs/architecture/openapi.yaml) |
| 調查 | [多座 ELK](docs/architecture/log-sources.md) · [Bloodhound 與 Dogstack](docs/architecture/index-contract.md) · [AI 契約](docs/architecture/analysis.md) |
| 上線準備 | [部署與保存](docs/guides/operations.md) · [驗收指南](docs/guides/verification.md) · [設計驗證](docs/tracking/devlog/phase-0.md) |

## 舊原型

合成資料及調查行為供回歸比對，無須相容或遷移。現行命令列重播見[操作指南](docs/guides/incident-workflow.md)與[背景工作指南](docs/guides/background-investigation.md)。原型需 Python 3.12 以上、相容的 Dogstack client 及隔離的 PostgreSQL 16 以上測試叢集，支援 pg_trgm 與 pgvector。遷移路徑可由 CHARLOTTE_DOGSTACK_MIGRATIONS 指定。
