# 目錄職責

[主規範](../AGENTS.md)

```text
./
├── .agent-rules/
│   ├── project-structure.md  # 目錄職責
│   ├── tech-stack.md  # 技術選型
│   ├── tracking.md  # 工作追蹤
│   └── verification.md  # 成果驗收
├── adapters/  # Raggle 授權查詢與正式建置驗證
├── fixtures/raggle/  # 一次性資料庫與合成服務發布
├── cmd/charlotte/  # api、worker、all 入口
├── internal/
│   ├── cases/  # 受理、調查、異常、附件、知識、統計與設定 API
│   ├── analysis/  # 分析管道、送件遮罩、回覆契約與引用核對
│   ├── investigation/  # 多座日誌查詢、候選分組、事件圖、來源授權與版本查證
│   ├── files/  # 附件儲存與掃描
│   ├── knowledge/  # 案例遮罩、向量與搜尋排序
│   ├── routing/  # 責任規則、輪班、值班資格與通報
│   ├── notify/  # 通知事件、投遞與重試
│   ├── retention/  # 保存類別與核准天數
│   ├── sites/  # 辨識、向量與通知端點的部署核准，Rudy 來源轉換
│   ├── sla/  # 工作日曆、雙期限與暫停
│   ├── identity/  # 本機、OIDC、LDAP 登入、授權與成員
│   ├── mcp/  # 唯讀 MCP 工具與稽核
│   ├── jobs/  # 領取、租約、調查、分析、辨識、投遞與到期清除
│   ├── telemetry/  # 指標、追蹤與固定標籤清單
│   └── platform/  # 設定、健康與版本檢查
├── db/migration/  # Flyway 版本化遷移
├── deploy/  # 發布包、systemd、Compose、備份還原、合成資料庫與驗收腳本
├── web/  # Vue 工作台、型別化用戶端、瀏覽器驗收與 Go 內嵌
│   ├── src/case/  # 案件頁的讀取、操作、回覆、補件與重試
│   └── e2e/  # Chrome 流程
├── tests/service/  # 實際程序、合成身分與 HTTP 驗收
├── docs/
│   ├── adr/  # 已確認的架構決策
│   ├── architecture/  # 架構與介面
│   ├── guides/  # 操作指南
│   ├── requirements/  # 需求規格
│   └── tracking/  # 工作追蹤
│       ├── devlog/  # 開發驗證紀錄
│       └── handoff/  # 狀態與交接
├── GLOSSARY.md  # 領域詞彙
└── AGENTS.md  # 主規範與細則索引
```
