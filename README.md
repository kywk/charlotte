# Charlotte

客服憑操作描述即可取得案號。Charlotte 從一座或多座 ELK 辨識請求，依事發時的部署版本查證程式，再由 AI 提供可核對的原因假設。客服與工程師沿同一份紀錄接手。

**設計已定案，第 0 批文件交付。** 現有可執行程式仍是 Python 原型。新版採 Go、Vue 3 與 PostgreSQL。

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
