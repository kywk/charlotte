# Charlotte

客服憑操作描述即可取得案號。客服與工程師共用案件歷程，分別追蹤處理狀態與調查進度。

**第 2 批已交付報案追蹤與 LDAP 登入。** Vue 工作台支援私人草稿、快速受理、認領轉派、補件、異常關聯、回覆、結案與重開。Go API 與 Worker 可合併或分離執行。PostgreSQL 保存雙期限、歷程及修復通知待送紀錄。調查目前使用固定合成回應，下一批由 CH-17 接入多座 ELK。

[從空庫重播](docs/guides/verification.md) · [啟動與設定](docs/guides/operations.md) · [LDAP 佈建](docs/guides/ldap.md) · [驗收紀錄](docs/tracking/devlog/phase-2.md)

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
