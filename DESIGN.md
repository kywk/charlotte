---
design-version: 1.8.0
navigation-pattern: sidebar
---

# Charlotte 工作台

> **共用設計以 [DogStack](https://github.com/kywk/DogStack) 為準。** 任何介面、版型或樣式工作開始前，必須先讀 DogStack 的 [DESIGN.md](https://github.com/kywk/DogStack/blob/main/DESIGN.md)（本機位於 `~/workspace/DogStack`）。嚴格共用層與本檔衝突時，以 DogStack 為準。本專案的 `web/src/dogstack.css` 由 DogStack 同步，禁止直接修改；共用元件的異動先改 DogStack，再同步回來。主色由本專案的 `--color-brand-*` 覆寫。

Charlotte 是事件調查工作台。客服從線索受理、核對通知對象，工程師查證與認領，雙方回到原案交接。AI 提出假設與建議，通報及回覆由人員確認。

## 閱讀和操作順序

工作台以淺色為基準，保留深色與跟隨系統（預設）。深紫側欄、白色面板、淡灰藍工作區與細分隔線區分導覽、案件及操作。紫色表示可操作和目前位置。紅色搭配文字標示疑似故障與逾期，琥珀色標示傳播，綠色標示成功。

- 先顯示影響決策的資訊。工作台先列常用篩選與案件。受理先填描述及可查線索。案件先看狀態、期限與建議，再查證據。
- 工程師沿有向呼叫逐項追查。平面圖、立體圖與清單共用選取狀態。客服只看核准的業務名稱，沒有證據的關係不畫線。
- 通報在桌面與定位並排，窄螢幕依閱讀順序直排。任何狀態都要有文字，焦點可見，保留原生鍵盤操作和縮放。

## 品牌與共用元件

[品牌目錄](web/public/brand/)採用暫定德國牧羊警犬。偵探帽、放大鏡與證據鏈表達調查定位。完整圖為 `logo.png`，側欄使用 `mark.svg`，分頁使用 `favicon.svg`，登入使用 README 主視覺 `hero.webp`。工作台優先呈現案件，首頁只在側欄放品牌，避免大圖把待辦推到畫面下方。

[共用樣式](web/src/style.css)定義下列 CSS 變數。深色主題另調整文字、表面、邊線、焦點及狀態對比。

| 用途 | 淺色 | 深色 |
| --- | --- | --- |
| 品牌與操作 | `--color-brand-primary` / `--accent` #6950AD、`--color-brand-hover` #543B94、`--color-brand-subtle` / `--tint` #F3F1F8 | #BFADF5、#BFADF5 混 30% 白、#BFADF5 16% 混面板 |
| 主色按鈕文字 | `--ds-on-accent` 白 | `--ds-on-accent` #11161B |
| 導覽 | `--ink` 品牌色 34% 混 #091629，`--sidebar-width` 248px、`--sidebar-collapsed-width` 68px、`--header-height` 64px | `--ink` #191726，右側加 `--line` 分界 |
| 表面與邊線 | `--color-surface` / `--panel` #FFF、`--color-background` / `--soft` #F5F7FA、`--color-border` / `--line` #DFE5EC、`--field` #818DA3 | `--ds-dark-surface`、`--ds-dark-ground`、`--ds-dark-line`、`--ds-dark-field` |
| 文字與焦點 | `--color-text-primary` #1C293B、`--color-text-secondary` / `--muted` #58677A、`--focus` #6950AD（外框 `3px solid var(--focus); outline-offset: 2px`）、`--font-size-body` 14px | `--ds-dark-text`、`--ds-dark-muted`、`--focus` #7DB4F5 |
| 語意狀態 | `--ok` #087354、`--warn` #965109、`--danger` #B42539 | `--ds-success`、`--ds-warning`、`--ds-danger` |
| 統計圖表 | `--series-1` #257DE0、`--series-2` #D35A17、`--series-3` #008F72、`--series-4` #6A4CE2 | #338CED、#E76624、#00A888、#9887EF |
| 登入插畫底色 | `--ds-art-ground` #F3F1F8 | 同淺色，文字用深色 |
| 密度與元件 | `--spacing-unit` 4px、`--radius-sm` 8px、`--radius-md` 12px、`--radius-lg` 16px、`--el-component-size` 36px | 同左 |

### 深色主題與顯示設定

- 顏色一律寫成 `light-dark(淺色, 深色)`，中性色引用 DogStack 的 `--ds-dark-*`。`web/public/theme.js` 由 DogStack 同步，在畫面出現前套用主題，不另寫深色樣式檔或 `.dark` 類別。
- element-plus 只載入淺色基準，`style.css` 的 `#app` 把用到的 `--el-*` 對應到共用變數。新增 element-plus 元件時，一併核對它使用的變數。
- 主題與語言收在同一個選單，主題在上、語言在下。登入後在側欄「更多功能」，登入頁在右上角「顯示設定」，兩處共用 `DisplayPrefs.vue`。
- 主題存在瀏覽器的 `dogstack.theme`，同網域的 DogStack 產品共用，不跟隨帳號。偏好介面的 `theme` 欄位保留原值，工作台不再讀取。
- 登入插畫用 `.ds-art` 融入底色。使用者上傳的圖片維持原色。列印一律淺色。
- 官網內嵌預覽固定淺色（`?theme=light`），不寫入訪客的選擇。

分頁、切換鈕、面板、詳情資訊、狀態與下拉選單用 `ds-*` 元件，表單與按鈕保留 element-plus。`--ds-*` 的明暗色由共用變數推導，不在本專案覆寫。

保留差異：

- 快速篩選外觀同分頁，仍是帶 `aria-pressed` 的按鈕，因為它篩選同一份清單。
- 案件的值班通報留在分頁旁，客服閱讀任何分頁時都能核對窗口與通報。
- 站點設定的儲存錯誤與衝突放在固定於畫面下方的儲存列，所有分頁都看得到，也貼近儲存按鈕。
- 知識庫分頁不標數量，因為 API 沒有各狀態筆數。

本機 Inter、Noto Sans TC、系統字型依序備援。頁標題 24px、區塊 18px、導覽 15px、分組 12px，線性圖示 20 或 22px。內容外距 24px，窄版縮至 16px。導覽列高至少 40px，按鈕 36px，欄位 40px。表格依摘要與期限加高，欄首固定，窄版逐案直排。七項快速篩選數量取自伺服器。案件處理和自動調查各自顯示，保留狀態文字、期限與承辦人。

共用詳情儲存成功在右上顯示約三秒。錯誤、版本衝突和下一步留在操作位置。批次逐筆結果、受理回條、上傳進度及通報送達狀態要供交接核對，保留原有持續顯示方式。站點保存期限確認使用原生對話框，保留焦點限制及關閉後返回。

## 登入與工作區

- 桌面左側 55% 為淡品牌底、完整插畫、產品名和定位，右側 45% 置中放 400px 表單，欄位和按鈕高 48px。800px 以下直排，低高度優先表單。保留租戶代碼、企業登入、本機及 LDAP、登入失敗提示和密碼清除。
- 主內容頂列左側控制側欄。1280px 起預設展開，961–1279px 預設收合。桌機只把收合偏好存入瀏覽器的 `charlotte.sidebar.collapsed`。切換 180ms，減少動態效果時立即切換。收合保留標記、圖示、滑鼠與焦點名稱。品牌回工作台。
- 960px 以下使用抽屜，主內容暫停互動。Tab 與 Shift+Tab 在抽屜內循環，末項為「更多功能」，展開後為「登出」。客服受理期間須可快速開案，故有寫入權時頁首常駐新增報案。保留通知、全域搜尋與 Ctrl／⌘+K。左下更多功能向上開，收合時向右上開，按既有權限列工作區、管理、個人操作與主題、語言，底部登出。Esc 逐層關閉並回復焦點，點外或換頁關閉。後端逐次授權。
- 依[工作台流程](docs/architecture/workbench.md)保留同案操作、送出前核對、快捷鍵、跳至主內容及換頁標題焦點。以 WCAG 2.2 AA 為目標，檢查明暗對比、鍵盤、觸控、200% 放大與無整頁橫向捲動。

### 產品側欄共用規則 / Product sidebar

- 桌面頂列高 64px，第一個控制項距側欄右緣 20px，垂直置中。按鈕 36×36px、1px 分隔色邊框、8px 圓角、表面底色。長帳號及角色在頂列以省略號收尾，完整資訊見「更多功能」。
- 正式版與完整 Demo 使用 Pointer 原版雙態箭頭。展開時顯示向左的 `panel-close`（收合側欄），收合時顯示向右的 `panel-open`（展開側欄）。SVG 為 22×22px，`viewBox="0 0 24 24"`、無填色、`currentColor`、線寬 1.8、圓端圓角。切換時同步可讀名稱與 `aria-expanded`。
- 展開 248px、收合 68px。紫底品牌圖無常駐框、白色外底或外圈陰影，保留鍵盤焦點環。收合時品牌、主要導覽與更多功能保留圖示與可讀名稱，懸停或聚焦顯示提示，保留目前位置標示。
- 展開和手機抽屜的選單對齊觸發鈕，左右各留 14px，248px 側欄內寬 220px。收合時從側欄右方 8px 處開啟，寬度上限 264px。長內容在視窗內捲動，保留 Escape 和外部點擊關閉。
- 完整 Demo 與正式版共用 `App.vue`、`Sidebar.vue` 和權限判斷。官網 iframe 的 `?preview=1` 由 `demoMain.ts` 直接掛載 `RouterView`，不重複頂列和側欄。建置官網後執行 `PLAYWRIGHT_CHROMIUM_CHANNEL=chrome node scripts/site/check.mjs`，檢查四種展示身分及雙語嵌入流程。可設定 `SCREENSHOTS` 保存管理員的三張 1440×900 展示截圖。

## 重建工作台

桌面以 1440 × 900、手機以 390 × 844 核對。深色使用 #11161B 頁底、#1A2128 面板、#E4EAF0 主字、#A4B1BE 次字、#BFADF5 操作色與 #7DB4F5 焦點。明暗版保持相同閱讀順序和操作位置。案號、筆數和時間採等寬數字。

| 畫面 | 由上到下、由左到右 | 窄版與例外 |
|---|---|---|
| 工作台 `/`、案件中心 `/cases` | 標題與發生系統、可分派團隊同列。下方一個清單面板依序放快速篩選、查詢、已存檢視、批次操作、案件及載入筆數 | 650px 以下系統和團隊各一列。760px 以下「搜尋與篩選」預設收合，保留輸入，按鈕標出表單非空欄位數。390 × 844 的預設合成首頁應看得到第一筆案號 |
| 新增報案 `/cases/new` | 快速受理與調查線索各占一欄，最小欄寬 300px、間隔 28px（1000px 起中線分隔）。補充聯絡資訊和其他線索可展開。附件、受理操作（支援 `Ctrl/⌘+Enter`）及我的草稿依序接在後面 | 欄寬不足時按原順序直排。只有描述可「受理」，有完整追蹤碼或事發時間時顯示「受理並調查」。成功後以案號連結進入詳情 |
| 詳情 `/cases/:id` | 返回與重新載入、案號（附一鍵複製）與各進度、摘要。左側依序為提醒面板（下一步、調查缺口、相似案與共同故障）與分頁，右側固定顯示案件資訊（承辦、雙期限）與值班通報。**概要**：調查歷程、定位（2D／3D SVG 無 WebGL 與清單共用選取，3D 附旋轉／俯角／重設視角）、研判與異常。**調查與證據**：進度、候選、分析結果、呼叫圖、時間線、證據與補件。**處理與回覆**：修復驗證、操作、案例提案與回覆。**附件與歷程** | 分析結論與證據放同一分頁，方便逐項核對。切換分頁保留未送出內容，頁內搜尋會打開對應分頁，列印展開全部。沒有內容的分頁不顯示。960px 以下依序為案件資訊、提醒與分頁、通報 |
| 系統異常 `/incidents` | 狀態篩選（未修復／已修復／全部）、關鍵字搜尋、異常清單（50 筆載入更多）與右側詳情。詳情分「修復進度」與「關聯案件」 | 窄版上下直排；從案件帶 `caseId` 進入時直接開啟關聯案件 |
| 知識庫 `/knowledge` | 範圍分頁（審核者看四態，一般看可參考／我的提案）、關鍵字搜尋（不入 URL）、案例清單（增量游標載入更多）與右側 `ArticleView` 審核／撤回面板 | 窄版直排；選中項用淡紫底與細邊線 |
| 統計 `/statistics` | 系統／團隊／時間區間／日週月切換，接 4 組原生 SVG `TrendChart`（案件與異常、首次回應與處理達標率、平均處理時間、重開次數，支援左右鍵與 `Escape` 關提示）與區間明細下鑽 `MetricCases` | 480px 以下提示框自動換行；標示站點時區 |
| 全域搜尋 `/search`、通知 `/notifications` | 全域搜尋按案件、系統異常、歷史案例分區呈現（關鍵字存記憶體不進 URL，搜尋框 `Escape` 清空或失焦）；通知中心支援已讀切換與開案，頁首角標每 30 秒輪詢（上限 `200+`，背景切換 5 秒冷卻） | 480px 以下隱藏「則未讀」視覺文字僅保留螢幕報讀 |
| 成員 `/members`、日誌來源 `/log-sources`、分析管道 `/analysis-provider` | 成員與來源採固定表頭捲動表（`tabindex="0" role="region"`），來源另附四分區表單、連線測試與覆蓋檢查；分析管道依 OpenAI／A2A／Corgi 動態切換表單並於 412／422 保留輸入 | 760px 以下成員與來源表格自動轉直排卡片（`data-label`） |
| 投遞紀錄 `/deliveries`、稽核紀錄 `/audit` | 共用 `records.css`：篩選列接最高 `70vh` 固定表頭表格，投遞失敗列提供單筆重試 | 760px 以下自動轉直排卡片（`td[data-label]::before`） |

### 斷點與全域狀態

- **響應式斷點**：`1280px`（側欄展開門檻）、`1140px`（定位與通報並排）、`1100px`（隱藏頁首帳號與 `kbd`）、`1000px`（受理雙欄分隔線）、`960px`（側欄轉抽屜／詳情改單欄）、`800px`（登入頁直排）、`760px`（篩選收合與表格卡片化）、`660px`（搜尋列滿寬換行、`scroll-padding-top: 116px`）、`650px`（系統與團隊分行）、`480px / 420px / 380px`（窄手機收斂頁首）；高度斷點 `max-height: 720px`（窄版隱藏登入插畫）、`520px`（取消 sticky 頁首）、`480px`（隱藏登入插畫）。
- **全域狀態與防護**：啟動畫面 `.boot` 直接套用已選主題；切頁頂部 3px 進度條 `.opening`（延遲 200ms）；chunk 載入失敗顯示 `.unopened` 重開橫幅；離線提示保留輸入；401 退回登入、403 顯示無權頁、412 保留表單並提示重載；未送出草稿離頁觸發 `beforeunload` 保護。

側欄依權限順排新增報案、工作區（工作台、案件中心、系統異常、知識庫、統計）、管理（成員管理、分析管道、日誌來源管理、站點設定、投遞紀錄、稽核紀錄）、重新驗證。詳情頁沿用案件中心的目前位置。各頁權限與 URL 對照[路由表](web/src/router.ts)及[工作台流程](docs/architecture/workbench.md)。

### 清單狀態

- 快速篩選依序為全部、我的待辦、待認領、緊急、即將逾期、已逾期、待回覆。單列顯示圖示、名稱與數量，寬度不足時橫向捲動。
- 表格欄依序為選取、案號與摘要、優先級、承辦、案件處理、自動調查、期限。僅主管有批次操作資格時顯示勾選。案號與摘要不可隱藏。清單捲動區最高 65vh，760px 以下每案兩欄，摘要、承辦與期限各跨整列。隱藏表頭後仍標出兩種進度名稱。
- 初次讀取顯示六列佔位。切換查詢時舊列淡出且標為忙碌，失敗即清掉舊結果。追加頁失敗保留已載入列。分類數量未知顯示「–」，讀取失敗可單獨重試。空結果、實際載入筆數及是否還有下一頁提供文字狀態。取消勾選回焦首筆勾選框，認領回焦同列案號。

### 站點設定

設定依類別分頁，共用一個儲存列。送出時若其他分頁有欄位不合規則，會打開該分頁並聚焦欄位。

案件狀態轉移表的列是轉移方向，欄是角色和「須填理由」。761px 起捲動區最高 50dvh、固定欄首，避免焦點被頁首與底部儲存列遮住。760px 以下每個轉移獨立一組，角色名稱跟著勾選框。Tab 正向走訪及 Shift+Tab 返回時應看得出操作的是哪項權限。

## 語言

介面提供繁體中文與英文。語言狀態由 DogStack 的 `window.dogstackLocale` 管理，工作台只跟隨 `dogstack:locale` 事件，不另存偏好。文案規則與新增步驟見[多語系指南](docs/guides/i18n.md)，跨專案規則見 DogStack 的 [ARCHITECTURE.md](https://github.com/kywk/DogStack/blob/main/ARCHITECTURE.md)。

- 案件內容、AI 研判、日誌、知識庫、系統與團隊名稱維持原文。值班訊息由後端以中文送出，預覽照原文顯示。
- 後端自行產生的句子（下一步、調查缺口、判讀依據、通知標題、連線測試、值班角色、沒有 AI 研判時的評估）附代碼，介面依代碼顯示譯文。沒有代碼或譯文時顯示中文原文。
- 只下載目前的語言。下載失敗時留在原語言並顯示可重試的提示。語言清單取自 `web/locales/manifest.json`。
- 介面產生的建議說法、聯絡內容與補問線索的預設理由跟隨介面語言。送出後保留當時的文字，切換語言不改寫。
- 句子整句翻譯，數值用欄位代入。日期與數字依介面語言顯示，時區不變。
- 英文採 sentence case。按鈕、導覽與狀態不得截斷，欄位標題可以換行。定位圖節點放不下時換行顯示角色。480px 以下的英文頁首，通知只顯示圖示與數量，名稱留給螢幕報讀，避免頁首多占一列。
- 官網內嵌預覽以 `?lang=` 帶入官網語言，切換時同步，不寫入訪客的選擇。

共用詞依 DogStack 譯法表。以下是 Charlotte 專屬用詞。

| 中文 | English | 中文 | English |
| --- | --- | --- | --- |
| 工作台 | Workbench | 案件 | Case |
| 系統異常 | Incident | 故障定位 | Fault location |
| 值班通報 | On-call alert | 投遞紀錄 | Deliveries |
| 認領 | Claim | 承辦 | Owner |
| 線索 | Clues | 追蹤碼 | Trace ID |
| 候選 | Candidate | 研判 | Assessment |
| 分析管道 | Analysis provider | 案例 | Article |
| 待分派 | To assign | 待補資料 | Needs info |
| 待回覆 | Needs reply | 裁定錯派 | Misrouted |
| 責任目錄 | Duty directory | 輪班 | Shifts |
| 部署端 | The deployment | 重新驗證 | Check sign-in |

## 版本紀錄

- **1.8.0**：登入插畫改用 README 主視覺，深淺色共用淺色底。文案移到語言包，新增語言不用改程式。後端句子附代碼，英文介面不再夾雜系統產生的中文。
- **1.7.0**：語言改接 DogStack 共用狀態，移除自有的語言儲存。補齊全部頁面的英文、日期與單複數，新增用詞表。
- **1.6.0**：深色主題改用 DogStack 共用底盤與 `theme.js`。主題與語言合併到「更多功能」，登入頁改為「顯示設定」，移除頁首主題下拉。
- **1.5.0**：改用 DogStack 共用元件。案件、異常與設定改為分頁，快速篩選改為單列，移除左側色條、陰影與外框堆疊，統一下拉選單。

## 官網設計規範 / Website Design Specification

- **來源與建置入口 / Source & Build Entrypoint**：官網靜態原始碼位於 [`site/`](site/)，由 [`scripts/site/build.mjs`](scripts/site/build.mjs) 驗證資源並輸出靜態官網與合成互動展示（`--out _site`），零外部 CDN 字型或腳本依賴（使用本機 `Inter`、`Noto Sans TC` 與系統字型備援）。
  Website source lives in [`site/`](site/) and is assembled by [`scripts/site/build.mjs`](scripts/site/build.mjs) (`--out _site`) alongside the synthetic demo bundle with zero external CDN dependencies (local/system `Inter` and `Noto Sans TC` stack).
- **主色頂列 / Navigation**：深紫底白字，導覽文字前搭配 18px 線性圖示。右側保留語言、主題、完整展示與 GitHub。低於 1280px 改用抽屜，Escape 關閉並回焦。
  Use a sticky purple bar with white text, 18px line icons, language, theme, Live Demo and GitHub. Below 1280px use a drawer with Escape and focus return.
- **五段式首頁 / Five-section homepage**
  1. **首屏 / Hero (`#top`)**　短標題點出從報案找出故障線索，一句說明授權日誌查詢、人工確認通報及認領追蹤。標題與下方內文左對齊，僅右側品牌插畫使用卡片。保留兩個動作，線上展示為主、預覽工作台為次。
     Lead with finding clues behind a failed request. Use one sentence for authorized log lookup, human confirmation and claim tracking. Align the heading with the content below. Frame only the illustration. Keep the primary Live Demo and secondary workbench preview.
  2. **核心價值 / Core value (`#core-value`)**　三張短卡各回答一個交接問題，涵蓋疑似故障點、值班窗口與實際認領。省略徽章、長導言及重複的痛點對照。
     Use three short cards covering the suspected fault, on-call contact and confirmed response. Omit badges, long introductions and repeated problem statements.
  3. **互動預覽 / Interactive preview (`#workbench`)**　橫向分頁直接切換合成 Demo 的案件詳情、案件清單及新增報案。嵌入時省略重複導覽，保留客服與工程師視角、篩選、定位圖、通報與完整展示入口。
     Tabs open the synthetic demo’s case detail, queue and intake views in one frame. Omit duplicate navigation and keep both roles, filters, fault graphs, paging and the full demo link.
  4. **進階說明 / Further reading**　七步流程、AI 與人工決策界線、架構整合各用原生 `details`，預設收合。導覽及直接連結展開對應內容。
     Keep `#workflow`, `#boundaries` and `#architecture` collapsed in native disclosures. Navigation and deep links open the corresponding section.
  5. **快速開始 / Quick start (`#quickstart`)**　保留工具版本提示、可複製的 Go 測試與前端建置指令及文件連結。
     Show toolchain requirements, copyable Go test and frontend build commands, and documentation links.
  初始 HTML 與英文詞條一致，切換語系時保留展開狀態。
  Initial HTML matches the English copy. Switching languages preserves open disclosures.
- **雙語範圍與合成展示登入 / Bilingual Scope & Synthetic Live Demo**：官網與本設計規範的網站章節採**英文（`en`）為預設**並可即時切換**繁體中文（`zh-TW`）**；核心工作台產品介面維持既有多語設計。`Live Demo`（`./demo/`）由 [`web/demo.html`](web/demo.html) 與 [`web/vite.demo.config.ts`](web/vite.demo.config.ts) 獨立打包（`VITE_DEMO_MODE=1`、Hash 路由與 `demoFetch.ts` 全合成資料攔截），僅在展示建置下於登入頁顯示 `#demo-identity` 角色選擇器（`Support Agent`、`Support Lead`、`On-Call Engineer`、`System Admin`），不影響正式建置與核心產品頁面。
  The homepage defaults to **English (`en`)** and switches cleanly in place to **Traditional Chinese (`zh-TW`)**, scoping bilingual alignment to the homepage and this Website Design Specification. `Live Demo` (`./demo/`) builds an isolated synthetic-data bundle (`VITE_DEMO_MODE=1`, hash history, `demoFetch.ts`) exposing `#demo-identity` (`Support Agent`, `Support Lead`, `On-Call Engineer`, `System Admin`) directly on `LoginView.vue` without altering production builds or core product views.

### 官網排版與預覽 / Website typography and preview

官網共用規格（產品工作台及其預覽內容沿用產品規格）。Shared website rules. Product screens retain their own typography.

- 字型 / Fonts: `"Inter", "Noto Sans TC", "PingFang TC", "Microsoft JhengHei", system-ui, sans-serif`. Code: `ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace`. Local fonts only. Root 100% (16px default).
- 正文 / Body: 14px/1.6, weight 400. H1: `clamp(1.75rem, 1.2rem + 2vw, 2.65rem)`/1.24, 700, tracking -0.025em. Lead: 0.98rem/1.75, 400. H2: `clamp(1.3rem, 1.05rem + 0.9vw, 1.7rem)`/1.32, 700, tracking -0.02em. H3: 16px/1.4, 700.
- 導覽與按鈕 / Nav and actions: 14px/600. Language switch: 12px/600. Caption 12px/400. Code 13px/1.6.
- 功能分頁 / Feature tabs: horizontal scrolling, 0.35rem gap, 44px minimum height, 0.55rem 0.95rem padding, 0.9rem/600, 3px brand underline on selection. Arrow keys, Home/End and visible focus. Synthetic data only.

### 官網共用版心 / Shared website frame v1

- 七站共用同一份 `frame.css`，最後載入。頂列、首屏、各節（含預覽）及頁尾各使用一層 `.site-frame`，背景可滿版。以可用頁寬減 48px，上限 1280px，水平置中，不再加左右內距。1440px 時左右界為 80 / 1360，1280px 時為 24 / 1256。
- 頂列高 64px，34px 品牌圖靠左，導覽與品牌間隔 24px，操作列靠右。低於 1280px 改為右側選單。首屏欄寬 11:9，間隔 48px，900px 以下含 900px 改單欄。產品預覽內部保留原生版型。
- Load the identical frame.css last across all seven sites. Use one centered frame per header, hero, section, preview and footer. Cap content at 1280px with 24px minimum gutters. Align the brand left and controls right in a 64px bar. Collapse navigation below 1280px and stack the 11:9 hero at 900px or narrower. Keep product layouts inside previews.

### 官網文字渲染 / Website text rendering

七站沿用 Husky 的原生文字渲染。共用 frame.css 管理字型、合成字重、平滑方式、字距與行高。品牌 20px/700、字距 -0.025em，導覽和操作連結 14px/600，語系 12px/600，行高均為 1.6。導覽圖示 18px，操作列高 36px，語系按鈕高 30px。不得在個站另設字型平滑或合成策略。驗收須比對最終渲染和相同文字的筆畫。
Use native rasterization and the shared frame.css typography across all seven sites. Check rendered glyphs and computed styles in both languages, including navigation and controls.

## 驗收與聯動

在隔離工作樹的 web 目錄執行 `npm ci`、`npm run build`、`PLAYWRIGHT_CHROMIUM_CHANNEL=chrome npm run e2e -- clock.spec.ts caseCounts.spec.ts alignment.spec.ts`。官網與展示可於隔離輸出目錄執行 `node scripts/site/build.mjs --out <dir>` 驗證。測試使用建置檔及合成 API，設定 SCREENSHOTS 可保留證據。檢查 1920×1080、1440×900、1280×800、1024×768、640×400、390×844、320×568，涵蓋登入失敗、受理、篩選、同案詳情、側欄記憶、更多功能及登出。整合與角色授權另依[驗收指南](docs/guides/verification.md)重播。

**跨專案聯動規範 / Cross-Project Synchronization Requirement**：凡涉及重大設計變更（字體、間距、語意色、主色導覽列、登入與角色選擇框架、五段式官網版型或共用元件），**必須同步更新並核對全部七個相關專案**（`airedale` 含 Collie、`bloodhound`、`charlotte`、`corgi`、`husky`、`pointer`、`whippet`）。導覽調整亦須核對同版型的 Whippet、Husky、Corgi、Collie 與 Charlotte。產品圖像、主色與同案通報細節可於本專案內獨立調整並記錄理由。設計版本採 SemVer：架構或視覺語言重大變更升主版、新增規範升次版、一致性修正升修訂版。
Major design changes (typography, spacing, semantic colors, top navbar shell, login framework, homepage structure, or shared components) **MUST be synchronized across all seven related projects** (`airedale` incl. Collie, `bloodhound`, `charlotte`, `corgi`, `husky`, `pointer`, `whippet`), updating their implementations, `DESIGN.md` specifications, and regression checks together.
