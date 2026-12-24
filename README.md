# Charlotte

客服憑操作描述即可取得案號。客服與工程師共用案件歷程，分別追蹤處理狀態與調查進度。

**第 1–7 批已完成合成驗收。** 九個畫面可用鍵盤與手機操作，並保存個人主題、欄位與篩選。[發布包](docs/guides/deployment.md)內嵌工作台，可用 systemd 或 Docker Compose 安裝，並提供指標、追蹤、備份與還原。

客服可上傳截圖、PDF 或文字並逐欄確認辨識線索，審核人員核准去識別化的案例供搜尋。主管可由明細核對統計，管理員可設定通知、期限與[保存天數](docs/guides/operations.md#保存與刪除)。

管理員可選擇 OpenAI 相容端點、A2A Agent 或經 Corgi 派工，分析也可[隨時停用](docs/guides/operations.md#啟用分析管道)。客服取得初步研判與待確認草稿，工程師逐項核對支持與反對證據。啟用[知識轉接器](docs/guides/operations.md#啟用事發版本查證)後，工程師可點選事件，核對當時的部署區間、程式位置、例外轉換與待查事項。客服可依時間、錯誤碼或追蹤碼確認候選。工程師可從服務呼叫圖核對事件時間線與原始出處，並只重試缺漏來源。管理員可設定來源及測試連線。未設定日誌來源時仍可受理、分派、補件、回覆與追蹤案件。Go API 與 Worker 可合併或分離執行。

[從空庫重播](docs/guides/verification.md) · [安裝與復原](docs/guides/deployment.md) · [設定](docs/guides/operations.md) · [LDAP 佈建](docs/guides/ldap.md) · [驗收紀錄](docs/tracking/devlog/phase-7.md)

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
