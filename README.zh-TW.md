![Charlotte 從客服報案追查閘道、應用程式與身分服務的日誌，並顯示值班工程師已認領通報。](docs/assets/brand/hero.png)

# Charlotte

Charlotte 把客服來電整理成案件，從日誌找出失敗的操作，並協助聯絡值班工程師。

[English](README.md) | 繁體中文

## 為什麼需要

來電者說「按下送出後失敗了」。客服手上往往沒有追蹤碼，也不知道是哪個服務，只能逐層轉派。工程師接手後重問一次，沒有人確定是否已經有人處理。

Charlotte 適合需要一起處理異常的客服與工程團隊，且組織的日誌放在一座或多座 Elasticsearch（ELK）。

## 如何解決

```mermaid
flowchart LR
  A["客服受理"] --> B["查詢獲授權的日誌"]
  B --> C["客服確認是哪次操作"]
  C --> D["時間線、疑似故障與缺口"]
  D --> E["客服確認通報值班人員"]
  E --> F["工程師認領"]
  F --> G["客服回覆並結案"]
```

- **有多少線索就先受理**　只有描述也能取得案號。之後補上時間、追蹤碼或錯誤碼，在原案接續調查。
- **先看證據**　每項發現都指向日誌事件，或當時執行版本的程式位置。缺少或查詢失敗的來源會標示為缺口。
- **AI 可選用**　模型或 Agent 可提出假設與建議回覆，不會選擇通報對象、發送通報或回覆來電者。停用時案件、日誌與時間線照常可用。
- **找對人**　依責任目錄與班表找出窗口。證據不清楚或沒有合格人員時，改由人工協調。
- **同一案件，兩種閱讀方式**　客服看白話說明，工程師在授權範圍內看事件、呼叫圖與程式位置。

後端是 Go 服務與 Worker，資料存於 PostgreSQL，工作台使用 Vue 3，介面提供繁體中文與英文。見[架構總覽](docs/architecture/overview.md)與[一件案件的完整流程](docs/architecture/workbench.md#從客服報案到值班認領)。

## 快速開始

用合成資料試用工作台。只需要 Node.js，版本見 [.tool-versions](.tool-versions)。

```sh
git clone https://github.com/kywk/charlotte.git
cd charlotte
npm ci --prefix web
npm run dev --prefix web -- --config vite.demo.config.ts
```

開啟 <http://localhost:5173/demo.html>，選擇身分後登入，會看到案件清單與 CS-1042「申請送出失敗」。展示只在瀏覽器執行，不連線任何服務。

另外安裝 Go 後，執行 `go test ./...` 可跑後端預設測試，各套件應顯示 `ok`。要執行真正的服務，請依[本機開發指南](docs/guides/local-development.md)或[安裝指南](docs/guides/deployment.md)。

## 文件

| 對象 | 從這裡開始 |
|---|---|
| 客服與工程師 | [工作台操作](docs/architecture/workbench.md)、[領域詞彙](GLOSSARY.md) |
| 部署者 | [安裝、升級與復原](docs/guides/deployment.md)、[設定](docs/guides/configuration.md)、[營運](docs/guides/operations.md)、[故障排除](docs/guides/troubleshooting.md) |
| 串接者 | [API 與整合](docs/architecture/interfaces.md)、[OpenAPI](docs/architecture/openapi.yaml) |
| 貢獻者 | [本機開發](docs/guides/local-development.md)、[主規格](docs/requirements/spec.md)、[多語系](docs/guides/i18n.md) |

全部文件見[文件總索引](docs/README.zh-TW.md)。

## 狀態、參與與授權

**狀態**　規劃的功能已完成並以合成資料驗證。真實服務驗收與私有試點尚未完成，目前還不適合正式使用。故障定位與值班通報預設關閉。見[後續改善待辦](docs/guides/deployment.md#後續改善待辦)。

**部署前**　`TestVersionEvidence` 需要 Raggle 與 Bloodhound 環境，預設測試不會執行它。[每次部署前都要補跑](docs/guides/deployment.md#部署前補跑版本查證)。

**參與**　問題與建議請開 [GitHub issue](https://github.com/kywk/charlotte/issues)。修改程式前先讀[本機開發指南](docs/guides/local-development.md)與 [AGENTS.md](AGENTS.md)。程式、測試與 issue 只用合成資料。

**授權**　Copyright 2026 yu-zhi.chen。以 [Apache License 2.0](LICENSE) 授權，散布時請保留 [NOTICE](NOTICE)。
