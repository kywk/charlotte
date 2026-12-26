# Charlotte｜從客服報案到值班認領

**客服收到一通「送出申請失敗」的電話，該先找誰？** 畫面上的錯誤可能來自下游服務。逐一打給入口、申請、驗證團隊，客服得反覆轉述，使用者也得等每一組查完。

Charlotte 讓客服在同一張案件上看見**可能的原因、判斷依據、該聯絡的當班團隊，以及有沒有人接手**。目標是縮短從受理到首次正確通報的時間，減少逐層轉派，同時保留客服對外回覆的責任。

## 一件申請失敗，如何找到負責人

以下為合成情境，已啟用日誌、AI 分析、故障定位與值班通報。

| 步驟 | 客服看到什麼，能做什麼 |
|---|---|
| 受理 | 選「申請系統」，填入操作描述、事發時間和追蹤碼前六碼。只有描述也能先拿案號，稍後補件。 |
| 自動調查 | 系統比對獲授權的日誌。若兩筆操作都符合，客服先核對時間，避免查錯人。 |
| AI 初判 | AI 根據遮罩後的事件提出假設。這一案可能是身分驗證發生例外，還要確認申請是否入件。客服可編修建議回覆，實際聯絡後才記錄。 |
| 故障定位 | 入口回報失敗，申請服務轉傳錯誤，驗證服務拋出例外。系統依呼叫關係標出疑似來源與信心。客服可複製呼叫經過和 AI 建議，或帶入通報理由再核對。工程師可從假設回查事件與反證。 |
| 直接通報 | 系統按責任目錄與當下班表找到驗證團隊的值班工程師。客服核對窗口、理由與升級時程後送出，指定人員收到站內通知。 |
| 確認接手 | 客服在原案分辨已送出、已讀與已認領。未認領時依設定升級，認領通報不會更換案件承辦人。 |
| 多人來電 | 系統按近 15 分鐘的發生系統與錯誤碼提示相似案件。工程確認共同異常後，客服可沿用通報並逐案回電。 |
| 修復重測 | 工程師用新追蹤碼和時間查詢重測日誌，記錄實際原因。客服看見單次結果與缺口，仍須回訪確認。 |

**AI 提出可能的原因，責任目錄與班表決定收件人。** AI 停用時仍可依事件定位。有逾時卻沒有故障證據、候選同分或無合格值班人員時，轉由人工協調。高信心也需要工程師查證。

## 如何衡量成效

[合成評測案例庫](tests/evaluation/README.md)提供七種情境、八筆輸入，可替換模型回答並分開計算研判與窗口是否正確。案件頁的「盤查歷程」顯示本版已查範圍。工程人員可比對原始 AI 假設與實際原因，回饋只留在案件中。

[試點目標](docs/requirements/fault-routing.md)是受理到初判 P90 在 3 分鐘內、到首次正確通報 P90 在 5 分鐘內，高信心首選團隊正確率至少 95%。「正確」由工程主管事後裁定，另列未投遞、未裁定、錯派與認領耗時。這些是目標，合成展示無法證明正式環境達標。

## 啟用與驗證

- **客服與工程師**　見[同案操作流程](docs/architecture/workbench.md#從客服報案到值班認領)。支援附件辨識、知識庫、共用異常、鍵盤與手機操作。
- **管理員**　設定[日誌來源](docs/guides/operations.md#啟用日誌查詢)、[分析管道](docs/guides/operations.md#啟用分析管道)及[責任目錄與輪班](docs/guides/operations.md#責任目錄與輪班)。故障定位與直接通報預設關閉。分析可使用 OpenAI 相容端點、A2A 或 Corgi，出站通訊經 [Rudy](https://github.com/kywk/rudy)。
- **部署與驗收**　Go API 與 Worker 可合併或分離，Vue 工作台內嵌於發布包。見[部署與復原](docs/guides/deployment.md)、[LDAP](docs/guides/ldap.md)、[發版取證](docs/guides/evidence.md)及[合成重播](docs/guides/verification.md)。正式升級前仍須完成[真實服務驗收與私有試點](docs/tracking/handoff/start.md)。

## 開工

先讀[交接文件](docs/tracking/handoff/start.md)，再從[任務表](docs/tracking/tasks.md)領取工作。[分批計畫](docs/tracking/implementation-plan.md)列出每批展示流程及完成條件。

| 需要查閱 | 入口 |
|---|---|
| 產品範圍 | [規格](docs/requirements/spec.md) · [詞彙表](GLOSSARY.md) · [合成驗收](docs/requirements/acceptance.md) |
| 系統與介面 | [架構與流程圖](docs/architecture/overview.md) · [資料模型](docs/architecture/data-model.md) · [ADR](docs/adr/) |
| 使用者操作 | [工作台與操作流程](docs/architecture/workbench.md) · [整合指南](docs/architecture/interfaces.md) · [OpenAPI](docs/architecture/openapi.yaml) |
| 調查 | [多座 ELK](docs/architecture/log-sources.md) · [Bloodhound 與 Raggle](docs/architecture/index-contract.md) · [AI 契約](docs/architecture/analysis.md) |
| 上線準備 | [部署與保存](docs/guides/operations.md) · [驗收指南](docs/guides/verification.md) · [設計驗證](docs/tracking/devlog/phase-0.md) |

## 授權

Copyright 2026 yu-zhi.chen。以 [Apache License 2.0](LICENSE) 授權，散布時請保留 [NOTICE](NOTICE)。
