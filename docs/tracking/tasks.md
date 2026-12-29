# Charlotte 分工任務

追蹤入口為本表。[完整規格](../requirements/spec.md) · [合成驗收](../requirements/acceptance.md) · [批次計畫](implementation-plan.md) · [接手前先讀](handoff/start.md)

**目前交付**　[第 16 批多案協作](devlog/ch-63.md)已完成合成驗收。[CH-43 真實服務與部署端試點](handoff/start.md)仍待驗。CH-01–CH-14 是已移除的 Python 原型歷程。

- `ready-for-agent` 可領取，`planned` 待依賴，`active` 已領，`blocked` 有具體阻塞，`done` 已有驗收紀錄。領取後寫執行人、日期與證據連結。
- 依賴欄使用 CH 編號。依賴完成後才轉可領取。主責表示工作角色，可由同一 Agent 依序完成。提交與驗收按[工作追蹤細則](../../.agent-rules/tracking.md)執行。

| 編號 | 批次 | 狀態 | 依賴 | 主責 | 交付與完成條件 |
|---|---|---|---|---|---|
| CH-15 | 0 | done | — | 設計 | [規格](../requirements/spec.md)、架構及交接已整理。見[第 0 批紀錄](devlog/phase-0.md)。 |
| CH-19 | 1 | done | 15 | 平台 | 建 Go 模組、API／Worker／合併入口、設定與關閉流程。Flyway 從空庫建立租戶、成員、角色、操作鍵、稽核、任務與租約。就緒能辨識 schema 錯誤。 |
| CH-20 | 1 | done | 19 | 身分 | 本機及 OIDC 登入、OAuth 授權、成員管理、可用系統與團隊、登出及撤權。兩租戶 C29。 |
| CH-21 | 1 | done | 19 | 前端 | Vue、Pinia、Router、Element Plus、型別化 API、登入與權限導覽。接上 CH-20，以瀏覽器驗證切換、停用及拒讀。 |
| CH-22 | 1 | done | 19、20、21 | 整合 | 實測空庫、雙角色、合併及分離啟動、租約恢復與前後端 C29。提交第 1 批交接。 |
| CH-23 | 2 | done | 22 | 案件 | 草稿、解析、案號、冪等受理、狀態機、認領與轉派、回覆、結案重開、並行衝突。C11、C30。 |
| CH-24 | 2 | done | 23 | 工作流 | 異常提示、確認關聯、修復通知待送、工作日曆、雙期限及歷程。C12、C17、C18、C31。 |
| CH-25 | 2 | done | 23、24 | 前端與 QA | 工作台、快速受理、清單、詳情、系統異常與客服交接。從實際 API 驗收第 2 批。 |
| CH-17 | 3 | done | 25 | 日誌 | 多來源設定與連線測試、前綴和精確搜尋、擴窗、欄位映射、授權與完整度。C2、C3、C10、C16、C40。 |
| CH-26 | 3 | done | 17 | 調查 | 候選分組、衝突與鏡像、換發識別碼、非同步追查、查詢預算、部分重試。C21–C25。 |
| CH-27 | 3 | done | 26 | 前端與 QA | 來源管理、選取候選、互動事件圖、時間線、來源缺口。驗收第 3 批。 |
| CH-16 | 4A | done | 15 | Bloodhound | 在 Bloodhound 依[索引契約](../architecture/index-contract.md)核對並補強八類證據與合成 CI 產物。交付版本清單與 C34 的產製端重播。 |
| CH-28 | 4B | done | 16、27 | 知識整合 | Python 轉接器、部署解析、版本與授權核對、關聯和混合搜尋、同版 CodeGraph。C1、C4、C15、C34。 |
| CH-29 | 4B | done | 28 | 前端與 QA | 圖上點選服務查版本、程式位置與反證。實測跨專案建置、回滾、撤權與摘要不符。 |
| CH-18 | 5 | done | 29 | AI | 三管道、分析契約、受限多輪補查、重驗、任務恢復、反證及草稿。C5–C8、C13、C14、C26、C27、C39。 |
| CH-30 | 5 | done | 18 | 整合與 QA | 唯讀 MCP、A2A 與資料投影、模型設定及雙角色查證。跨租戶與停用演練 C9、C19、C28。 |
| CH-31 | 6 | done | 30 | 檔案與知識 | 附件授權、掃描、辨識、人工修正、案例審核、向量與字面搜尋、撤回及到期清除。C20、C32、C35。 |
| CH-32 | 6 | done | 30 | 營運 | 三種通知、重試與稽核、統計、SLA、站點設定與管理 UI。C33、C37。 |
| CH-33 | 7 | done | 31、32 | UI 與 QA | 九畫面、鍵盤、主題、窄螢幕、角色差異與錯誤恢復，C36。 |
| CH-34 | 7 | done | 31、32 | 維運 | Linux、前端內嵌、systemd、Compose、OTel、Prometheus、備份還原與版本回切，C38。 |
| CH-35 | 7 | done | 33、34 | 驗收 | 空環境重播 C1–C40 零略過，完成安裝、操作、復原指南及交付證據。站點私有驗收另記。 |
| CH-36 | 後續 | done | 35 | 部署 | Compose 可選用內含 Python 與 Raggle client 的映像，在唯讀容器內完成事發版本查證。發布包內的轉接器可直接執行。 |
| CH-37 | 後續 | done | 35 | 維護 | 移除 Python 原型。程式、部署與文件改用 Raggle 新名稱，既有證據編號不變。 |
| CH-38 | 後續 | done | 35 | 資料 | 以索引清除操作收據，兩萬筆時不再逐筆全文比對。未審核的提案可設定保存天數。 |
| CH-39 | 後續 | done | 35 | 附件 | 單獨刪除附件，列出並重用既有辨識結果。 |
| CH-40 | 後續 | done | 35 | 畫面 | 全域搜尋、案件狀態轉移規則設定，統計日期改採站點時區。 |
| CH-41 | 後續 | done | 39 | 附件 | 多個辨識服務可供選擇，中斷上傳留下的檔案自動清除，發布包驗收確認 clamd 會封鎖惡意檔案。 |
| CH-42 | 後續 | done | 36 | 整合 | Agent 讀取候選不等版本查證。改用支援符號層級的 Raggle 重播。 |
| CH-43 | 後續 | blocked | 42 | 整合 | AI 通訊改用 Rudy，分四階段。前 3 階段的程式已合入 `main`（`41963c4`），第 4 階段已完成發布包、合成重啟及獨立缺陷驗收，設定預檢與合成回歸通過。缺部署端租戶及四種管道授權。 |
| CH-44 | 8 | done | 42 | 發版整合 | 交付[前後端發版腳本](../architecture/fault-routing.md)、參數與結果契約、四服務合成重播及操作指南。C41–C43。 |
| CH-45 | 9 | done | 44 | 調查 | 建立呼叫嘗試、API 操作、關聯類型及版本化圖 API。C44 圖形部分、C45。 |
| CH-46 | 9 | done | 45 | 調查 | 交付錯誤傳播規則、故障候選、反證與信心分級。C44、C46–C48。 |
| CH-47 | 10 | done | 46 | 分析 | 擴充引用契約、隔離原始碼補查、撤權與回收。C49–C50。 |
| CH-48 | 10 | done | 46 | 工作台 | 交付工程師 2D 圖、側欄、鍵盤清單及角色投影。C51。 |
| CH-49 | 11 | done | 46 | 目錄 | 建立團隊綁定、輪班、代班、管理畫面與通報預覽。C52–C53。 |
| CH-50 | 12 | done | 49 | 通知 | 交付確認、去重、認領、取消、回條、升級及稽核。C54–C56。 |
| CH-51 | 12 | done | 48、50 | 工作台 | 交付客服簡圖、確認、認領與更正流程，重播 C51–C56。 |
| CH-52 | 13 | done | 48 | 工作台 | 提供選用 3D 探索與清單回退。C58。 |
| CH-53 | 13 | done | 44 | 發版整合 | 交付 Husky 範本、受控發布端對接、失敗補跑及停用指南。C57。 |
| CH-54 | 13 | done | 47、51、52、53 | 整合驗收 | 升級、回切、指標、操作指南、C59–C60 及全量重播，私有驗收分列。 |
| CH-55 | 14 | done | 54 | 前端 | [淺色工作台、受理與故障定位改版](devlog/ch-55.md)，重播客服與工程師通報流程。 |
| CH-56 | 14 | done | 55 | 前端 | [載入速度、操作連續性、伺服器待辦計數與結構重構](devlog/ch-56.md)。其餘結構項目待選定。 |
| CH-57 | 15 | done | 43 程式、51、56 | 研判與交接 | [合成評測、盤查歷程、修復重測與工程回饋](devlog/ch-57.md)，C61–C63。真實管道與試點另驗。 |
| CH-58 | 16 | done | 57 | AI 追問與補件 | [多案協作](devlog/ch-63.md) |
| CH-59 | 16 | done | 58 | 相似報案 | [多案協作](devlog/ch-63.md) |
| CH-60 | 16 | done | 59 | 共同異常範圍 | [多案協作](devlog/ch-63.md) |
| CH-61 | 16 | done | 60 | 共用通報防重 | [多案協作](devlog/ch-63.md) |
| CH-62 | 16 | done | 61 | 客服應對話術 | [多案協作](devlog/ch-63.md) |
| CH-63 | 16 | done | 62 | 多角色合成驗收及錄影 | [多案協作](devlog/ch-63.md) |

## 客服聯絡說明與修復交接

2026-12-25，Codex 接續 CH-51、CH-56。範圍含[客服調查進度、呼叫經過及交接](../architecture/workbench.md#從客服報案到值班認領)、故障圖客服投影與同案通報。驗證範圍見[同案補驗](devlog/ch-56.md#客服同案流程補驗)。

## 領取與交接

| 任務 | 執行人 | 狀態與證據 | 下一步 |
|---|---|---|---|
| CH-15 | Codex | [文件驗證](devlog/phase-0.md) | CH-19 啟動第 1 批 |
| CH-19 | Codex，2026-12-23 | [遷移、啟停與租約](devlog/phase-1.md) | CH-20 與 CH-21 |
| CH-20 | Codex，2026-12-23 | [雙租戶 HTTP 驗收](devlog/phase-1.md) | CH-22 |
| CH-21 | Codex，2026-12-23 | [Chrome 登入與撤權](devlog/phase-1.md) | CH-22 |
| CH-22 | Codex，2026-12-23 | [空庫完整重播](devlog/phase-1.md) | CH-23 |
| CH-23 | Codex，2026-12-23 | [受理、補件、並行認領及 LDAP](devlog/phase-2.md) | CH-24 |
| CH-24 | Codex，2026-12-23 | [雙期限、異常關聯與修復通知](devlog/phase-2.md) | CH-25 |
| CH-25 | Codex，2026-12-23 | [實際 API、Chrome 與空庫重播](devlog/phase-2.md) | CH-17 |
| CH-17 | Codex，2026-12-23 | [多座來源、線索與授權範圍](devlog/phase-3.md) | CH-26 |
| CH-26 | Codex，2026-12-23 | [鏡像、重試與跨服務關聯](devlog/phase-3.md) | CH-27 |
| CH-27 | Codex，2026-12-23 | [三角色 Chrome 與空庫重播](devlog/phase-3.md) | CH-16 |
| CH-16 | Codex，2026-12-23 | [Bloodhound `0554d19` 產製與重播](devlog/phase-4.md) | CH-28 |
| CH-28 | Codex，2026-12-23 | [部署解析、建置核對與同版證據](devlog/phase-4.md) | CH-29 |
| CH-29 | Codex，2026-12-23 | [跨服務案件 API 與 Chrome 版本切換](devlog/phase-4.md) | CH-18 |
| CH-18 | Claude（PM）、Codex 與 Claude 子代理，2026-12-23 | [三管道、受限補查與中斷恢復](devlog/phase-5.md) | CH-30 |
| CH-30 | Claude（PM）與 Claude 子代理，2026-12-23 | [唯讀 MCP、管道設定與雙角色檢視](devlog/phase-5.md) | CH-31、CH-32 |
| CH-31 | Claude（PM）與 Claude 子代理，2026-12-24 | [附件辨識、案例審核與撤回](devlog/phase-6.md) | CH-33、CH-34 |
| CH-32 | Claude（PM）與 Claude 子代理，2026-12-24 | [通知投遞、統計、保存期限與站點設定](devlog/phase-6.md) | CH-33、CH-34 |
| CH-33 | Claude（PM）與 Claude 子代理，2026-12-24 | [九畫面、個人偏好、錯誤恢復與角色](devlog/phase-7.md) | CH-35 |
| CH-34 | Claude（PM）與 Claude 子代理，2026-12-24 | [發布包、觀測、備份還原與回切](devlog/phase-7.md) | CH-35 |
| CH-35 | Claude（PM），2026-12-24 | [C1–C40 空庫重播](devlog/phase-7.md) | [部署端試點](handoff/start.md) |
| CH-36 | Claude，2026-12-24 | [Compose 事發版本查證](devlog/phase-7.md#後續修正) | [部署端試點](handoff/start.md) |
| CH-37 | Claude，2026-12-24 | [原型退場與 Raggle 更名](devlog/ch-37.md) | [部署端試點](handoff/start.md) |
| CH-38、CH-39、CH-40 | Claude，2026-12-24 | [已知限制補強](devlog/ch-38.md) | [部署端試點](handoff/start.md) |
| CH-41、CH-42 | Claude，2026-12-24 | [附件與整合的剩餘限制](devlog/ch-41.md) | [部署端試點](handoff/start.md) |
| CH-43 | Claude（PM），2026-12-24 | [分階段約定與驗證](devlog/ch-43.md) | [第 4 階段](handoff/start.md#ch-43-第-4-階段) |
| CH-43 第 4 階段 | Codex，2026-12-25 | [發布包、獨立驗收與完整回歸](devlog/ch-43.md#第-4-階段整合驗收) | 私有環境核對與真實送件 |
| CH-44 | Codex，2026-12-25 | [四服務取證](devlog/ch-44.md) | CH-45、CH-53 |
| CH-45、CH-46 | Codex，2026-12-25 | [第 9 批調查圖與傳播](devlog/ch-45.md) | 第 10 批 CH-47、CH-48 |
| CH-47、CH-48 | Codex，2026-12-25 | [第 10 批隔離查證與工程師圖](devlog/ch-47.md) | 第 11 批 CH-49 |
| CH-49 | Codex，2026-12-25 | [第 11 批責任目錄與輪班](devlog/ch-49.md) | 第 12 批 CH-50、CH-51 |
| CH-50、CH-51 | Codex，2026-12-25 | [第 12 批通報與認領](devlog/ch-50.md) | 第 13 批 CH-52、CH-53、CH-54 |
| CH-52–54 | Codex，2026-12-25 | [第 13 批整合與發布](devlog/ch-52.md) | [部署端試點及 CH-43 第 4 階段](handoff/start.md) |
| CH-55 | Codex，2026-12-25 | [第 14 批工作台改版](devlog/ch-55.md) | [部署端試點及 CH-43 第 4 階段](handoff/start.md) |
| CH-56 | Claude，2026-12-25 | [量測、變更與重構](devlog/ch-56.md) | [部署端試點及 CH-43 第 4 階段](handoff/start.md) |
| CH-34 發布預檢 | Codex，2026-12-26 | [V13 離線檢查與合成測試](handoff/start.md#發布預檢) | 候選包驗收與 CH-43 |
| CH-56 延伸 | Codex，2026-12-27 | [清單、統計與鍵盤回歸](devlog/ch-56.md#清單與統計回歸) | 候選包驗收與 CH-43 |
| 官網語系維護 | Codex，2026-12-29 | [語系切換與證據收合回歸](devlog/site-locale-2026-12-29.md) | Pages 發布後複驗；CH-43 不變 |
