# 目錄結構描述

[主規範](../AGENTS.md)

```text
charlotte/
├── AGENTS.md                   # 主規範與細則索引
├── .agent-rules/               # 細部規範（技術堆疊、結構、追蹤、驗證）
├── cmd/
│   ├── charlotte/              # api、worker、all 主執行檔入口
│   └── charlotte-preflight/    # 離線環境設定與管道預檢工具
├── internal/
│   ├── cases/                  # 受理、調查、異常、附件、知識、統計與設定 API
│   ├── analysis/               # 分析管道、送件遮罩、回覆契約與引用核對
│   ├── investigation/          # 多座日誌查詢、候選分組、事件圖、來源授權與版本查證
│   ├── files/                  # 附件儲存與掃描
│   ├── knowledge/              # 案例遮罩、向量與搜尋排序
│   ├── routing/                # 責任規則、輪班、值班資格與通報
│   ├── phrase/                 # 後端句子的代碼與中文原文
│   ├── notify/                 # 通知事件、投遞與重試
│   ├── retention/              # 保存類別與核准天數
│   ├── sites/                  # 辨識、向量與通知端點的部署核准與 Rudy 來源轉換
│   ├── sla/                    # 工作日曆、雙期限與暫停
│   ├── identity/               # 本機、OIDC、LDAP 登入、授權與成員管理
│   ├── mcp/                    # 唯讀 MCP 工具與稽核
│   ├── jobs/                   # 領取、租約、調查、分析、辨識、投遞與到期清除
│   ├── telemetry/              # 指標、追蹤與固定標籤清單
│   └── platform/               # 設定、健康與資料庫版本檢查
├── adapters/                   # Raggle 授權查詢與正式建置驗證（Python）
├── fixtures/raggle/            # 一次性資料庫與合成服務發布
├── db/migration/               # Flyway 版本化遷移（下一個從 V14 起）
├── deploy/                     # 發布包、systemd、Compose、備份還原與驗收腳本
├── web/                        # Vue 工作台、語言包（locales）、型別化用戶端、E2E 與 Go 內嵌
├── site/                       # 官網與其文案
├── scripts/                    # 官網建置（site）與文件連結檢查（docs）
├── tests/                      # 合成評測（evaluation）與服務整合驗收（service）
└── docs/                       # 專案文件主目錄（詳見 docs/README.zh-TW.md）
    ├── en/                     # 英文版，路徑與中文版對應
    ├── requirements/           # 需求與驗收規格
    ├── research/               # 研究資料與技術調研
    ├── architecture/           # 系統架構、資料模型與 API 契約
    ├── adr/                    # 架構決策紀錄
    ├── tracking/               # 任務、計畫、開發日誌（devlog）與交接（handoff）
    └── guides/                 # 安裝、設定、開發、驗收與故障排除指南
```
