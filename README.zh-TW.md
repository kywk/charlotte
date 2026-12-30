![Charlotte 從客服報案追查閘道、應用程式與身分服務的日誌，並顯示值班工程師已認領通報。](docs/assets/brand/hero.png)

[English](README.md) | 繁體中文

# Charlotte｜從客服報案到值班認領

客服接到「送出申請失敗」的來電，只有描述也能先取得案號。補上時間與追蹤碼後，Charlotte 會查詢獲授權的日誌。若多筆操作吻合，客服先核對是哪一次。

在[合成案例](docs/architecture/workbench.md#從客服報案到值班認領)中，入口回報失敗，申請服務轉傳錯誤，身分驗證服務拋出例外。客服在原案就能完成三件事。

1. **查原因**　查看呼叫經過、疑似故障點與證據缺口。AI 可提出假設，停用時仍能依事件查證。
2. **找對人**　核對責任目錄與班表選出的驗證團隊窗口，確認後送出站內通報。若只有逾時證據、候選同分或無合格窗口，改由人工協調。
3. **確認接手**　追蹤投遞、已讀、認領與逾時升級。認領不改變案件承辦。工程確認多案屬於同一異常後可共用通報，客服仍逐案回訪與結案。

## 使用與開發

- 全站文件入口見[文件總索引](docs/README.md)（[English Index](docs/en/README.md)）；客服與工程師可查閱[工作台操作](docs/architecture/workbench.md)與[領域詞彙](GLOSSARY.md)。
- 管理員依[部署設定指南](docs/guides/configuration.md)與[安裝、升級與復原](docs/guides/deployment.md)配置 Go API、Worker、Vue 工作台與 PostgreSQL，再依[營運與保存](docs/guides/operations.md)啟用各模組；異常排查見[故障排除 Runbook](docs/guides/troubleshooting.md)。故障定位與直接通報預設關閉。
- 開發與整合從[本機開發指南](docs/guides/local-development.md)、[多語系指南](docs/guides/i18n.md)、[產品規格](docs/requirements/spec.md)、[架構](docs/architecture/overview.md)與 [OpenAPI](docs/architecture/openapi.yaml)開始。接續既有工作見[交接](docs/tracking/handoff/start.md)與[任務表](docs/tracking/tasks.md)。

[合成重播](docs/guides/verification.md)可驗證流程，[合成評測](tests/evaluation/README.md)分別檢查研判與窗口。首次正確通報的耗時和正確率須依[試點指標](docs/requirements/fault-routing.md)在部署端實測。正式升級前仍須完成[真實服務驗收與私有試點](docs/tracking/handoff/start.md)。

## 本機快速驗證

依 [.tool-versions](.tool-versions) 準備 Go 與 Node.js，在實體 `~/workspace/` 下的隔離副本根目錄執行。先依[驗收指南](docs/guides/verification.md)設定暫存與快取，瀏覽器案例使用本機 Chrome。

```sh
go test ./...
go vet ./...
npm ci --prefix web
npm run build --prefix web
PLAYWRIGHT_CHROMIUM_CHANNEL=chrome npm run e2e --prefix web -- clock.spec.ts caseCounts.spec.ts policy.spec.ts metricsUnit.spec.ts endpoint.spec.ts i18n.spec.ts alignment.spec.ts
```

這組指令涵蓋 Go 預設測試、前端型別、正式建置、前端純邏輯單元測試（時間、分類數量、政策驗證、統計、端點、多語系）與 7 種視口合成工作台。驗證資料庫、角色授權及內嵌前端請接續[整合重播](docs/guides/verification.md)。重建工作台時對照[畫面規格](DESIGN.md)與[同案流程](docs/architecture/workbench.md)。

## 授權

Copyright 2026 yu-zhi.chen。以 [Apache License 2.0](LICENSE) 授權，散布時請保留 [NOTICE](NOTICE)。
