# Go API 與背景 Worker 共用領域模型及 PostgreSQL 任務紀錄

ELK 查詢和模型分析會長於一次受理請求，客服需要先取得案號並能離頁。第一版採 Go 模組化單體，由 PostgreSQL 保存案件、背景工作與執行狀態，API 和 Worker 可合併或分開部署。多個 Worker 依同一份紀錄協調領取與恢復工作，避免另行同步案件和獨立佇列的狀態。
