// Charlotte Official Site — Interactive Workbench & Theme / Locale Controller
// Uses strictly public synthetic walkthrough data from docs/architecture/workbench.md.

const STORAGE_THEME = "charlotte.site.theme";
const STORAGE_LOCALE = "charlotte.site.locale";

const I18N = {
  "zh-TW": {
    "page.title": "Charlotte ｜ 從客服報案到值班認領的事件調查工作台",
    skip: "跳到主要內容",
    "nav.coreValue": "核心價值",
    "nav.workbench": "介面預覽",
    "nav.workflow": "七步流程",
    "nav.boundaries": "判斷界線",
    "nav.architecture": "系統架構",
    "nav.quickstart": "快速開始",
    "nav.demo": "線上展示",
    "ctrl.lang": "語言",
    "ctrl.langSwitcher": "語言切換",
    "ctrl.theme": "外觀主題",
    "theme.system": "自動",
    "theme.light": "淺色",
    "theme.dark": "深色",
    "theme.prefix": "主題：",
    "hero.eyebrow": "Apache-2.0 · Go + Vue 3 · 事件調查工作台",
    "hero.title": "從客服報案到值班認領，同一案件完成查證與交接",
    "hero.lead":
      "客服接到回報時，只需描述就能立即取得案號；補上時間與追蹤碼後，Charlotte 自動查詢授權日誌、整理呼叫鏈與疑似故障點。AI 只提出假設與建議，值班通報與對外回覆一律由人員確認。",
    "hero.ctaPrimary": "開啟線上展示",
    "hero.ctaPreview": "互動預覽工作台",
    "hero.ctaSecondary": "快速開始",
    "hero.p1Title": "1. 查原因",
    "hero.p1Desc": "呼叫經過、疑似故障點與反證缺口同案呈現",
    "hero.p2Title": "2. 找對人",
    "hero.p2Desc": "依責任目錄與班表預覽窗口，人工確認後通報",
    "hero.p3Title": "3. 確認接手",
    "hero.p3Desc": "投遞、已讀與認領分離追蹤，認領不改承辦",
    "hero.caption": "Design System v1.3.0 · 淺色基準與深色主題雙模式",
    "cv.eyebrow": "核心價值",
    "cv.title": "為何事件交接總是卡關？Charlotte 如何在同一案解決",
    "cv.desc": "當客服紀錄、系統日誌與值班認領分散在不同工具時，案件往往在轉派中失去線索。Charlotte 讓證據、責任窗口與交接紀錄留在同一案件內。",
    "cv.painBadge": "現行團隊痛點",
    "cv.painTitle": "拖慢客服應對與值班排查的原因",
    "cv.p1t": "跨層交接失去脈絡",
    "cv.p1d": "客服在群組與工單間反覆複製截圖、逐組轉派，原始追蹤碼、事發時間與來電補充經常在交接途中遺失。",
    "cv.p2t": "盲目通報與未核實的 AI 猜測",
    "cv.p2d": "只憑逾時訊息推測歸屬容易錯派團隊；若由 AI 自動選收件人或對外回覆，更可能誤承諾處理結果。",
    "cv.solBadge": "Charlotte 解法",
    "cv.solTitle": "單一案件證據鏈與人員確認交接",
    "cv.s1t": "授權日誌自動查證與角色視角隔離",
    "cv.s1d": "客服只需描述就能取得案號，補上線索後自動映射實際呼叫路徑。客服只看核准的業務名稱，工程師查閱 2D／3D 圖與程式位置。",
    "cv.s2t": "人員確認通報與分離式認領追蹤",
    "cv.s2d": "AI 只提出假設與草稿；值班窗口由人員核對確認後才送出通知，投遞、已讀與認領狀態獨立追蹤並回到原案驗證結案。",
    "wb.eyebrow": "實際 UI/UX 互動預覽（合成資料）",
    "wb.title": "直接操作 Charlotte 工作台介面",
    "wb.desc":
      "以下直接沿用 Charlotte 實作的深紫側欄、七項快速篩選、2D／3D SVG 故障呼叫圖與值班通報面板。你可以切換「客服」與「工程師」視角，或直接進入完整多角色線上展示。",
    "wb.openDemo": "開啟完整線上展示",
    "wb.roleSwitchAria": "切換操作角色",
    "wb.roleEngineer": "工程師視角（含呼叫圖與反證）",
    "wb.roleSupport": "客服視角（核准業務路徑與通報）",
    "wb.hint": "提示：點擊左側導覽切換工作台／CS-1042 詳情／新增報案；所有資料均為公開合成案例。",
    "wb.navNew": "新增報案",
    "wb.navGroup": "工作區",
    "wb.navWorkbench": "工作台",
    "wb.navCase": "案件詳情 · CS-1042",
    "wb.searchMock": "搜尋案號、追蹤碼、系統…",
    "wf.eyebrow": "同案閉環流程",
    "wf.title": "從「送出申請失敗」到修復驗證的七個步驟",
    "wf.desc": "客服與工程師共用案號及處理紀錄，避免資訊在逐層轉派中遺失，並在每個關鍵節點保留人工查核。",
    "wf.s1t": "客服受理",
    "wf.s1d": "只需操作描述即可先取得案號；補上系統、時間與追蹤碼前綴即可按「受理並調查」，多筆吻合時先核對候選。",
    "wf.s2t": "等候調查",
    "wf.s2d": "案件處理進度與自動調查進度分開顯示，依實際後端狀態呈現查詢日誌、查證與 AI 回應，不製造假進度。",
    "wf.s3t": "讀取初判",
    "wf.s3d": "檢視 AI 初步研判與支持／反對證據，可帶入建議回覆草稿，但核對完成前不對使用者承諾入件結果。",
    "wf.s4t": "核對窗口",
    "wf.s4d": "客服依核准的業務呼叫路徑與責任目錄、班表核對值班窗口；僅有逾時證據或候選同分時回退人工協調。",
    "wf.s5t": "確認通知",
    "wf.s5d": "填寫通報理由並確認送出站內通知；「已送出」僅代表投遞，不代表已有人接手，未認領才依時程逐級升級。",
    "wf.s6t": "值班接手",
    "wf.s6d": "工程師從通知開啟同案，比對 2D／3D 呼叫圖、事件時間線與程式碼位置後認領通報，案件承辦人維持不變。",
    "wf.s7t": "驗證修復",
    "wf.s7d": "修復後「以新操作重測」核對原異常服務是否恢復並交接客服；多案屬同一異常可共用通報，仍逐案回訪結案。",
    "bd.eyebrow": "安全與判斷界線",
    "bd.title": "讓 AI 加速查證，把決定權留在人手上",
    "bd.desc": "Charlotte 在設計規格與架構層就明確劃定自動化邊界，確保每一次定位、通報與對外回覆都可稽核、可覆核。",
    "bd.c1t": "AI 只提假設，不自動發通知",
    "bd.c1d": "AI 不選擇收件人、不自動發送通報、不直接對外回覆；即使停用 AI 分析管道，人員仍可直接依事件證據查證。",
    "bd.c2t": "無證據不畫線，逾時不武斷歸責",
    "bd.c2d": "只有實際觀測到的呼叫才建立圖邊；僅有逾時證據、多候選同分或缺少合格值班人時，主動回退人工協調。",
    "bd.c3t": "角色資料投影與最小揭露",
    "bd.c3d": "客服只看核准的業務名稱與聯絡說明，工程師按權限查閱事件時間線、版本快照與程式位置，敏感線索不入網址。",
    "bd.c4t": "狀態分離與完整稽核軌跡",
    "bd.c4d": "送達、已讀、認領與主管裁定皆獨立留存；認領通報不改變案件承辦，所有設定與通報操作皆具稽核與保存控管。",
    "arch.eyebrow": "技術堆疊與模組架構",
    "arch.title": "單體可部署、元件可替換的工程底座",
    "arch.desc": "以 Go 模組化單體搭配內嵌 Vue 3 工作台，API 與 Worker 可合併或分離部署，預設關閉直接通報與自動定位，逐步依站點核准啟用。",
    "arch.c1t": "Go 模組化單體服務",
    "arch.c1d": "單一執行檔支援 api、worker、all 模式，搭配 OpenAPI 契約與離線預檢工具 charlotte-preflight。",
    "arch.c2t": "Vue 3 + TypeScript 工作台",
    "arch.c2d": "Vite、Pinia、Vue Router、Element Plus，原生 SVG 2D／3D 定位圖與趨勢圖（無 WebGL），以 WCAG 2.2 AA 為目標。",
    "arch.c3t": "多座日誌與同版查證",
    "arch.c3d": "支援多座唯讀 ELK、Raggle Python 轉接器與 Bloodhound 同版 CodeGraph，精準對應事發版本程式碼。",
    "arch.c4t": "PostgreSQL · pgvector · Flyway",
    "arch.c4d": "版本化遷移（V1–V13）、去識別化知識庫向量檢索，附件支援私有本機或 S3 相容儲存與防毒掃描。",
    "arch.c5t": "AI 管道、唯讀 MCP 與身分驗證",
    "arch.c5d": "支援出站模型、A2A／Corgi 經 Rudy 轉換、唯讀 MCP 工具稽核，以及 OIDC、OAuth 2.0、LDAP 與本機登入。",
    "arch.c6t": "可觀測性與企業維運",
    "arch.c6d": "內建 OpenTelemetry、Prometheus 指標、systemd 與 Docker Compose 發布包，提供完整備份還原與驗收劇本。",
    "qs.eyebrow": "快速開始",
    "qs.title": "幾分鐘內開啟線上展示或在本機驗證 Charlotte",
    "qs.desc": "不需資料庫或容器環境即可先在瀏覽器以多角色合成資料體驗；若要在本機開發或部署，請依下方精簡步驟啟動並查閱儲存庫文件。",
    "qs.step1Title": "開啟瀏覽器線上展示",
    "qs.step1Desc": "在登入頁直接選擇 Support Agent、Support Lead、On-Call Engineer 或 System Admin，立即體驗角色視角與合成案件。",
    "qs.step1Cta": "進入線上展示",
    "qs.step2Title": "本機建置與單元驗證",
    "qs.step2Desc": "依 .tool-versions 準備 Go 與 Node.js，執行下方指令驗證 Go 單元測試與 Vue 3 前端建置。",
    "qs.step3Title": "依站點需求設定與上線",
    "qs.step3Desc": "詳細 PostgreSQL 遷移、日誌來源串接、OIDC/LDAP 登入與故障通報核准設定，請參閱儲存庫文件。",
    "qs.cmdTitle": "本機快速起步指令",
    "qs.copy": "複製指令",
    "qs.copied": "已複製",
    "qs.d1t": "DESIGN.md · 工作台設計規範",
    "qs.d1d": "色彩變數、深淺色基準、官網規範與無障礙驗收標準",
    "qs.d2t": "工作台操作與同案流程",
    "qs.d2d": "從客服報案到值班認領與修復驗證的完整說明",
    "qs.d3t": "設定與部署指南",
    "qs.d3d": "PostgreSQL 遷移、日誌來源、OIDC/LDAP 與站點上線步驟",
    "qs.d4t": "完整文件總索引（繁體中文 / English）",
    "qs.d4d": "系統架構總覽、OpenAPI 契約、驗證指南與 ADR 決策紀錄",
    "footer.copy": "Copyright 2026 yu-zhi.chen · 以 Apache License 2.0 授權",
    "footer.glossary": "領域詞彙",
  },
  en: {
    "page.title": "Charlotte | Incident Investigation Workbench from Support Intake to On-Call Claim",
    skip: "Skip to main content",
    "nav.coreValue": "Core Value",
    "nav.workbench": "Live Preview",
    "nav.workflow": "Workflow",
    "nav.boundaries": "Boundaries",
    "nav.architecture": "Architecture",
    "nav.quickstart": "Quick Start",
    "nav.demo": "Live Demo",
    "ctrl.lang": "Language",
    "ctrl.langSwitcher": "Language switcher",
    "ctrl.theme": "Appearance",
    "theme.system": "Auto",
    "theme.light": "Light",
    "theme.dark": "Dark",
    "theme.prefix": "Theme: ",
    "hero.eyebrow": "Apache-2.0 · Go + Vue 3 · Investigation Workbench",
    "hero.title": "From customer report to on-call claim in one shared case",
    "hero.lead":
      "When a caller reports \"submission failed,\" support opens a case with a description and gets a case number right away. Add a timestamp or trace prefix and Charlotte gathers authorized logs, maps the call chain, and helps people verify the on-call owner before paging.",
    "hero.ctaPrimary": "Launch Live Demo",
    "hero.ctaPreview": "Interactive Preview",
    "hero.ctaSecondary": "Quick Start",
    "hero.p1Title": "1. Investigate Causes",
    "hero.p1Desc": "Call path, suspected fault point, and evidence gaps together",
    "hero.p2Title": "2. Find the Right Owner",
    "hero.p2Desc": "Preview shift schedule and routing directory before paging",
    "hero.p3Title": "3. Confirm Handoff",
    "hero.p3Desc": "Track delivery, read receipts, and claim separately from ownership",
    "hero.caption": "Design System v1.3.0 · Light & Dark Theme Parity",
    "cv.eyebrow": "Core Value",
    "cv.title": "Why incident handoffs break down—and how Charlotte fixes them",
    "cv.desc": "Customer-facing incidents stall when support, logs, and on-call engineering live in separate tools. Charlotte keeps evidence, routing, and accountability inside one shared case.",
    "cv.painBadge": "Current Pain Points",
    "cv.painTitle": "What slows support and engineering down today",
    "cv.p1t": "Lost context across handoffs",
    "cv.p1d": "Support copies partial screenshots into chat threads and escalates team by team while the original trace ID, incident time, and caller details disappear between tools.",
    "cv.p2t": "Blind paging & unverified AI guesses",
    "cv.p2d": "Guessing blame from timeout symptoms pages the wrong team, while letting AI auto-reply or pick recipients risks false promises and missed SLA handoffs.",
    "cv.solBadge": "Charlotte's Solution",
    "cv.solTitle": "Single-case evidence with human-confirmed handoff",
    "cv.s1t": "Authorized log lookup & role-safe views",
    "cv.s1d": "Support gets a case number from a plain description, then adds clues to map observed service calls. Support sees approved business names; engineers inspect 2D/3D graphs and code locations.",
    "cv.s2t": "Confirmed paging & separated claim state",
    "cv.s2d": "AI only drafts hypotheses and replies—people confirm the shift responder, track delivery separately from on-call claim, and verify recovery in the original case.",
    "wb.eyebrow": "Authentic UI/UX Preview (Synthetic Data)",
    "wb.title": "Explore the real Charlotte workbench interface",
    "wb.desc":
      "Built directly with Charlotte's deep-purple sidebar, 7 quick filters, 2D/3D SVG fault call graph, and on-call paging panel. Switch between Support and Engineer views below, or open the full multi-role Live Demo.",
    "wb.openDemo": "Open Full Live Demo",
    "wb.roleSwitchAria": "Switch operator perspective",
    "wb.roleEngineer": "Engineer View (Call Graph & Evidence)",
    "wb.roleSupport": "Support View (Approved Path & Paging)",
    "wb.hint": "Tip: Use the left sidebar to switch between Workbench, Case CS-1042, and New Case. All data is synthetic.",
    "wb.navNew": "New Case",
    "wb.navGroup": "Workspace",
    "wb.navWorkbench": "Workbench",
    "wb.navCase": "Case · CS-1042",
    "wb.searchMock": "Search case, trace ID, system…",
    "wf.eyebrow": "Single-Case Loop",
    "wf.title": "Seven steps from \"submission failed\" to verified recovery",
    "wf.desc": "Support and engineering share one case number and timeline, preventing lost context across escalations while keeping human checkpoints at every step.",
    "wf.s1t": "Support Intake",
    "wf.s1d": "Open a case with a description alone to get a case ID, or add system, time, and trace prefix to launch log investigation immediately.",
    "wf.s2t": "Background Investigation",
    "wf.s2d": "Case handling status and investigation progress stay separate, showing real log queries, code checks, and AI status without fake progress.",
    "wf.s3t": "Review Hypotheses",
    "wf.s3d": "Inspect AI hypotheses alongside supporting and contradicting evidence. Draft customer replies remain editable until verified.",
    "wf.s4t": "Verify On-Call Owner",
    "wf.s4d": "Cross-check the approved business path against the routing directory and shift schedule; fall back to manual coordination on ties or timeouts.",
    "wf.s5t": "Confirm In-App Page",
    "wf.s5d": "Enter a paging reason and confirm. \"Sent\" only means delivered—never assume claimed. Unclaimed pages escalate on schedule.",
    "wf.s6t": "On-Call Claim",
    "wf.s6d": "Engineers open the same case from notifications, review 2D/3D call graphs and code citations, then claim without altering case ownership.",
    "wf.s7t": "Verify Recovery",
    "wf.s7d": "Retest with a fresh operation trace to confirm the affected service recovered, then hand back to support for customer follow-up.",
    "bd.eyebrow": "Human-in-the-Loop Guardrails",
    "bd.title": "AI speeds up evidence gathering; people own every decision",
    "bd.desc": "Charlotte enforces clear automation boundaries across its spec, API, and UI so every fault hypothesis, page, and customer reply stays auditable.",
    "bd.c1t": "AI proposes, never pages or replies",
    "bd.c1d": "AI never picks recipients, triggers pages, or messages customers. When AI is disabled, operators still verify directly from event evidence.",
    "bd.c2t": "No fabricated edges or timeout blame",
    "bd.c2d": "Only observed calls draw graph edges. Timeout-only evidence, tied candidates, or missing eligible responders fall back to manual handoff.",
    "bd.c3t": "Role-based data projection",
    "bd.c3d": "Support sees approved business names and contact briefs; engineers see timelines, snapshots, and code locations. Sensitive clues stay out of URLs.",
    "bd.c4t": "Separated states & full audit trail",
    "bd.c4d": "Delivery, read receipts, claim, and lead review are tracked independently. Claiming a page never changes case ownership.",
    "arch.eyebrow": "Architecture & Capabilities",
    "arch.title": "Single-binary simplicity with replaceable adapters",
    "arch.desc": "A modular Go monolith with an embedded Vue 3 workbench. Run API and Worker together or separately; fault routing and paging stay off by default until approved per site.",
    "arch.c1t": "Modular Go Monolith",
    "arch.c1d": "One binary supports api, worker, and all modes, backed by an OpenAPI contract and offline charlotte-preflight checks.",
    "arch.c2t": "Embedded Vue 3 + TypeScript UI",
    "arch.c2d": "Vite, Pinia, Vue Router, Element Plus, and native SVG 2D/3D fault graphs & trend charts (zero WebGL), targeting WCAG 2.2 AA.",
    "arch.c3t": "Multi-Cluster Logs & CodeGraph",
    "arch.c3d": "Read-only multi-ELK queries, Raggle Python adapter, and Bloodhound same-version CodeGraph for exact commit verification.",
    "arch.c4t": "PostgreSQL · pgvector · Flyway",
    "arch.c4d": "Versioned migrations (V1–V13), redacted knowledge vector search, and local or S3-compatible attachment storage with scanning.",
    "arch.c5t": "AI Pipelines, Read-Only MCP & Auth",
    "arch.c5d": "Outbound models or A2A/Corgi via Rudy, audited read-only MCP tools, plus OIDC, OAuth 2.0, LDAP, and local login.",
    "arch.c6t": "Observability & Operations",
    "arch.c6d": "Built-in OpenTelemetry, Prometheus metrics, systemd and Docker Compose packages, plus backup/restore and verification runbooks.",
    "qs.eyebrow": "Quick Start",
    "qs.title": "Try the Live Demo or run Charlotte locally in minutes",
    "qs.desc": "Start directly in the browser with synthetic multi-role data, or clone the repository to run unit tests and build the web workbench locally. Detailed deployment and database guides live in the repository.",
    "qs.step1Title": "Try the browser Live Demo",
    "qs.step1Desc": "Pick Support Agent, Support Lead, On-Call Engineer, or System Admin on the login page to explore role-scoped views with zero setup.",
    "qs.step1Cta": "Open Live Demo",
    "qs.step2Title": "Verify Go & Vue locally",
    "qs.step2Desc": "Prepare Go and Node.js per .tool-versions and run the starter commands below inside an isolated workspace.",
    "qs.step3Title": "Configure for your site",
    "qs.step3Desc": "Use the repository documentation for PostgreSQL setup, ELK log sources, OIDC/LDAP, and fault routing approval.",
    "qs.cmdTitle": "Starter Local Build & Check",
    "qs.copy": "Copy",
    "qs.copied": "Copied",
    "qs.d1t": "DESIGN.md · Design Specification",
    "qs.d1d": "Color tokens, light/dark baselines, website spec, and WCAG 2.2 AA checklist",
    "qs.d2t": "Workbench Flow & Walkthrough",
    "qs.d2d": "End-to-end guide from customer intake to on-call claim and retest",
    "qs.d3t": "Configuration & Deployment Guides",
    "qs.d3d": "PostgreSQL migrations, log sources, OIDC/LDAP, and site rollout",
    "qs.d4t": "Full Documentation Index (EN / zh-TW)",
    "qs.d4d": "Architecture overview, OpenAPI contract, verification guide, and ADRs",
    "footer.copy": "Copyright 2026 yu-zhi.chen · Licensed under Apache License 2.0",
    "footer.glossary": "Glossary",
  },
};

// Public synthetic data from docs/architecture/workbench.md
const SYNTHETIC_CASES = [
  {
    id: "CS-1042",
    priority: "P2",
    summary: { "zh-TW": "申請送出失敗，未收到案號", en: "Application submission failed, no case number received" },
    owner: { "zh-TW": "客服一組", en: "Support Team 1" },
    status: "investigating",
    statusLabel: { "zh-TW": "處理中", en: "In Progress" },
    progressLabel: { "zh-TW": "分析完成", en: "Analysis Ready" },
    dueText: { "zh-TW": "首次回應剩 7 分", en: "First reply in 7m" },
    dueTone: "tone-warn",
    tags: ["mine", "soon", "reply"],
  },
  {
    id: "CS-1041",
    priority: "P1",
    summary: { "zh-TW": "查詢頁逾時，等待驗證回應", en: "Query page timed out awaiting auth response" },
    owner: { "zh-TW": "工程二組", en: "Engineering 2" },
    status: "investigating",
    statusLabel: { "zh-TW": "處理中", en: "In Progress" },
    progressLabel: { "zh-TW": "等待確認候選", en: "Awaiting Candidate" },
    dueText: { "zh-TW": "處理逾期 12 分", en: "Resolution overdue 12m" },
    dueTone: "tone-danger",
    tags: ["urgent", "overdue"],
  },
  {
    id: "CS-1040",
    priority: "P3",
    summary: { "zh-TW": "補件附件上傳顯示錯誤碼 E-17", en: "Attachment upload returned error code E-17" },
    owner: { "zh-TW": "未分派", en: "Unassigned" },
    status: "new",
    statusLabel: { "zh-TW": "新進案件", en: "New" },
    progressLabel: { "zh-TW": "查詢日誌中", en: "Querying Logs" },
    dueText: { "zh-TW": "首次回應剩 42 分", en: "First reply in 42m" },
    dueTone: "",
    tags: ["unclaimed", "soon"],
  },
];

const FAULT_NODES = [
  {
    id: "gw",
    col: 0,
    row: 0,
    role: "report",
    service: { "zh-TW": "線上入口", en: "Web Gateway" },
    roleLabel: { "zh-TW": "回報", en: "Reported" },
    op: "POST /submit",
    statusCode: "502",
    errorCode: "E-17",
    time: "14:03:11.042 → 14:03:11.418",
    version: "v2.14.0",
    evidence: {
      "zh-TW": "引用 · 線上入口 14:03:11 · 收到下游回傳失敗並回應使用者 E-17。",
      en: "Citation · Web Gateway 14:03:11 · Received downstream failure and returned E-17 to caller.",
    },
    location: "gateway/handler/submit.go:88 HandleSubmit · commit 9c41a2b",
  },
  {
    id: "app",
    col: 1,
    row: 0,
    role: "relay",
    service: { "zh-TW": "申請系統", en: "Application Service" },
    roleLabel: { "zh-TW": "轉傳", en: "Relayed" },
    op: "CreateApplication",
    statusCode: "500",
    errorCode: "E-17",
    time: "14:03:11.061 → 14:03:11.409",
    version: "v4.8.2",
    evidence: {
      "zh-TW": "引用 · 申請系統 14:03:11 · 呼叫身分驗證失敗後中止入件並轉傳錯誤。",
      en: "Citation · Application Service 14:03:11 · Aborted submission and relayed auth exception.",
    },
    location: "application/service/create.go:142 Create · commit 51e8d0f",
  },
  {
    id: "auth",
    col: 2,
    row: 0,
    role: "suspect",
    service: { "zh-TW": "身分驗證", en: "Identity Service" },
    roleLabel: { "zh-TW": "疑似來源", en: "Suspected Origin" },
    op: "VerifySessionToken",
    statusCode: "500",
    errorCode: "ERR_KEY_EXPIRED",
    time: "14:03:11.089 → 14:03:11.395",
    version: "v3.5.1",
    evidence: {
      "zh-TW": "引用 · 身分驗證 14:03:11 · 驗章金鑰過期拋出例外（高信心候選）。反證待查：尚須確認申請是否重複入件。",
      en: "Citation · Identity Service 14:03:11 · Signing key expired exception (High confidence). Counter-check: confirm no duplicate record was persisted.",
    },
    location: "identity/token/verify.go:64 VerifySessionToken · commit 7a2f19c",
  },
];

const FAULT_EDGES = [
  { from: "gw", to: "app", kind: "call" },
  { from: "app", to: "auth", kind: "call" },
  { from: "auth", to: "app", kind: "propagation" },
  { from: "app", to: "gw", kind: "propagation" },
];

const state = {
  locale: "en",
  theme: "system",
  role: "engineer", // 'engineer' | 'support'
  wbView: "detail", // 'list' | 'detail' | 'intake'
  collapsed: false,
  quickFilter: "",
  graphMode: "2d", // '2d' | '3d' | 'list'
  selectedNode: "auth",
  evidenceExpanded: true,
  yaw: 22,
  tilt: 18,
  pageState: "preview", // 'preview' | 'waiting' | 'claimed'
  pageReason: "",
  intakeSystem: "online-apply",
  intakeError: "14:03 E-17 Submit failed Trace ab12cd",
  intakeDesc: "Caller clicked submit and saw an error without receiving a case number.",
  intakeSubmitted: false,
};

function t(key) {
  return (I18N[state.locale] && I18N[state.locale][key]) || I18N.en[key] || key;
}

function updateThemeControls() {
  const shortLabel =
    state.theme === "light" ? t("theme.light") : state.theme === "dark" ? t("theme.dark") : t("theme.system");
  const fullLabel = `${t("theme.prefix")}${shortLabel}`;
  document.querySelectorAll("[data-theme-label]").forEach((el) => {
    el.textContent = shortLabel;
  });
  document.querySelectorAll("[data-theme-label-full]").forEach((el) => {
    el.textContent = fullLabel;
  });
  document.querySelectorAll("[data-theme-toggle]").forEach((el) => {
    el.setAttribute("aria-label", fullLabel);
    el.setAttribute("title", fullLabel);
  });
}

function applyTheme(value, persist = true) {
  state.theme = value;
  const meta = document.querySelector('meta[name="color-scheme"]');
  if (meta) {
    meta.content = value === "light" || value === "dark" ? value : "light dark";
  }
  updateThemeControls();
  if (persist) {
    try {
      if (value === "system") localStorage.removeItem(STORAGE_THEME);
      else localStorage.setItem(STORAGE_THEME, value);
    } catch {}
  }
}

function applyLocale(value, persist = true) {
  state.locale = value === "zh-TW" ? "zh-TW" : "en";
  document.documentElement.lang = state.locale === "en" ? "en" : "zh-Hant-TW";
  document.title = t("page.title");
  document.querySelectorAll(".locale-btn[data-locale]").forEach((btn) => {
    const active = btn.getAttribute("data-locale") === state.locale;
    btn.classList.toggle("active", active);
    btn.setAttribute("aria-pressed", String(active));
  });
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key) el.textContent = t(key);
  });
  document.querySelectorAll("[data-i18n-aria]").forEach((el) => {
    const key = el.getAttribute("data-i18n-aria");
    if (key) el.setAttribute("aria-label", t(key));
  });
  updateThemeControls();
  if (persist) {
    try {
      localStorage.setItem(STORAGE_LOCALE, state.locale);
    } catch {}
  }
  renderWorkbench();
}

function escapeHtml(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function iconSvg(name, size = 18) {
  const paths = {
    home: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
    check: "M4 12l5 5L20 6",
    cases: "M3 6h6l2 2h10v12H3zM3 6V4h6l2 2h8v2",
    bolt: "M14 2L4 14h7l-1 8 10-13h-7z",
    time: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l4 2",
    alert: "M12 3 2 20h20zM12 9v4m0 3v.2",
    reply: "M4 4h16v12h-9l-6 5v-5H4zM8 9h8m-8 4h5",
    target: "M20 12a8 8 0 1 1-16 0 8 8 0 1 1 16 0M12 1v5m0 12v5M1 12h5m12 0h5",
    bell: "M5 15V9a7 7 0 0 1 14 0v6l2 2H3zM10 20q2 3 4 0",
  };
  return `<svg class="ui-icon" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${paths[name] || paths.home}"/></svg>`;
}

function renderCaseList() {
  const zh = state.locale !== "en";
  const filters = [
    { key: "", icon: "home", name: zh ? "全部" : "All", count: SYNTHETIC_CASES.length },
    { key: "mine", icon: "check", name: zh ? "我的待辦" : "My Queue", count: 1 },
    { key: "unclaimed", icon: "cases", name: zh ? "待認領" : "Unclaimed", count: 1 },
    { key: "urgent", icon: "bolt", name: zh ? "緊急" : "Urgent", count: 1 },
    { key: "soon", icon: "time", name: zh ? "即將逾期" : "Due Soon", count: 2 },
    { key: "overdue", icon: "alert", name: zh ? "已逾期" : "Overdue", count: 1 },
    { key: "reply", icon: "reply", name: zh ? "待回覆" : "To Reply", count: 1 },
  ];

  const rows = state.quickFilter
    ? SYNTHETIC_CASES.filter((c) => c.tags.includes(state.quickFilter))
    : SYNTHETIC_CASES;

  return `
    <div class="wb-panel">
      <div class="wb-tabs" role="group" aria-label="${zh ? "快速篩選" : "Quick filters"}">
        ${filters
          .map(
            (f) => `
          <button type="button" data-filter="${f.key}" aria-pressed="${state.quickFilter === f.key}">
            <span>${iconSvg(f.icon, 16)} ${f.name}</span>
            <b>${f.count}</b>
          </button>`
          )
          .join("")}
      </div>

      <div class="wb-table-wrap">
        <table class="wb-table">
          <caption class="visually-hidden">${zh ? "合成案件清單" : "Synthetic case list"}</caption>
          <thead>
            <tr>
              <th scope="col">${zh ? "案號／摘要" : "Case / Summary"}</th>
              <th scope="col">${zh ? "優先級" : "Priority"}</th>
              <th scope="col">${zh ? "承辦" : "Owner"}</th>
              <th scope="col">${zh ? "案件處理" : "Case Status"}</th>
              <th scope="col">${zh ? "自動調查" : "Investigation"}</th>
              <th scope="col">${zh ? "期限" : "SLA"}</th>
            </tr>
          </thead>
          <tbody>
            ${rows
              .map(
                (r) => `
              <tr>
                <td>
                  <button type="button" class="wb-case-link" data-open-case="${r.id}">${r.id}</button>
                  <div class="wb-summary">${escapeHtml(r.summary[state.locale])}</div>
                </td>
                <td><span class="badge ${r.priority === "P1" ? "badge-p1" : ""}">${r.priority}</span></td>
                <td>${escapeHtml(r.owner[state.locale])}</td>
                <td><span class="badge ${r.status === "new" ? "badge-new" : ""}">${escapeHtml(r.statusLabel[state.locale])}</span></td>
                <td>${escapeHtml(r.progressLabel[state.locale])}</td>
                <td><span class="${r.dueTone}">${escapeHtml(r.dueText[state.locale])}</span></td>
              </tr>`
              )
              .join("")}
          </tbody>
        </table>
      </div>
    </div>
  `;
}

function buildFaultSpaceHtml() {
  const zh = state.locale !== "en";
  const spatial = state.graphMode === "3d";
  const yaw = spatial ? (state.yaw * Math.PI) / 180 : 0;
  const pitch = spatial ? (state.tilt * Math.PI) / 180 : 0;

  const points = new Map();
  for (const node of FAULT_NODES) {
    const x = node.col * 196;
    const z = node.role === "suspect" ? 48 : 0;
    const depth = z * Math.cos(yaw) - x * Math.sin(yaw);
    points.set(node.id, {
      x: 92 + x * Math.cos(yaw) + z * Math.sin(yaw),
      y: 78 + node.row * 120 * Math.cos(pitch) - depth * Math.sin(pitch),
      scale: 1 + Math.max(-0.15, depth / 1600),
    });
  }

  const allPts = [...points.values()];
  const width = Math.max(540, ...allPts.map((p) => Math.ceil(p.x + 96)));
  const height = Math.max(168, ...allPts.map((p) => Math.ceil(p.y + 72)));

  const linesSvg = FAULT_EDGES.map((e) => {
    const a = points.get(e.from);
    const b = points.get(e.to);
    const dir = b.x >= a.x ? 1 : -1;
    const back = e.kind === "propagation";
    const x1 = a.x + dir * 73 * a.scale;
    const x2 = b.x - dir * (73 * b.scale + 3);
    const y1 = a.y + (back ? 13 : -9);
    const y2 = b.y + (back ? 13 : -9);
    const mid = (x1 + x2) / 2;
    const dash = back ? ' stroke-dasharray="5 4"' : "";
    return `
      <g class="${e.kind}">
        <path d="M${x1.toFixed(1)} ${y1.toFixed(1)} C${mid.toFixed(1)} ${y1.toFixed(1)},${mid.toFixed(1)} ${y2.toFixed(1)},${x2.toFixed(1)} ${y2.toFixed(1)}"${dash} />
        <path d="M${(x2 - dir * 6).toFixed(1)} ${(y2 - 4).toFixed(1)} L${x2.toFixed(1)} ${y2.toFixed(1)} L${(x2 - dir * 6).toFixed(1)} ${(y2 + 4).toFixed(1)}" />
      </g>`;
  }).join("");

  const nodesHtml = FAULT_NODES.map((n) => {
    const pt = points.get(n.id);
    return `
      <button type="button" class="fs-node" data-select-node="${n.id}" data-role="${n.role}"
        aria-pressed="${state.selectedNode === n.id}"
        style="left:${pt.x.toFixed(1)}px;top:${pt.y.toFixed(1)}px;transform:translate(-50%,-50%) scale(${pt.scale.toFixed(3)})">
        <strong>${escapeHtml(n.service[state.locale])} · ${escapeHtml(n.roleLabel[state.locale])}</strong>
        <span>${escapeHtml(n.op)}</span>
        <span>${escapeHtml(n.statusCode)} ${escapeHtml(n.errorCode)}</span>
      </button>`;
  }).join("");

  const controlsHtml = spatial
    ? `
    <div class="fs-controls">
      <label>${zh ? "旋轉" : "Yaw"} <input type="range" min="0" max="40" value="${state.yaw}" id="fs-yaw"></label>
      <label>${zh ? "俯角" : "Tilt"} <input type="range" min="0" max="35" value="${state.tilt}" id="fs-tilt"></label>
      <button type="button" class="btn btn-sm" id="fs-reset">${zh ? "重設視角" : "Reset View"}</button>
    </div>`
    : "";

  return `
    ${controlsHtml}
    <div class="fs-space" tabindex="0" aria-label="${spatial ? (zh ? "三維呼叫圖" : "3D call graph") : (zh ? "平面呼叫圖" : "2D call graph")}">
      <div class="fs-scene" style="width:${width}px;height:${height}px">
        <svg width="100%" height="100%" aria-hidden="true" fill="none" stroke-width="2">${linesSvg}</svg>
        ${nodesHtml}
      </div>
    </div>
    <div class="fs-key">
      <span><i></i>${zh ? "呼叫" : "Call"}</span>
      <span class="error"><i></i>${zh ? "錯誤傳播" : "Error propagation"}</span>
    </div>
  `;
}

function renderCaseDetail() {
  const zh = state.locale !== "en";
  const isEngineer = state.role === "engineer";
  const focus = FAULT_NODES.find((n) => n.id === state.selectedNode) || FAULT_NODES[2];
  const contactText = zh
    ? "CS-1042 呼叫經過：線上入口 → 申請系統 → 身分驗證。待查原因：身分驗證疑似金鑰過期，請確認是否已入件。"
    : "CS-1042 call path: Web Gateway → Application Service → Identity Service. Suspected key expiry; please verify whether submission persisted.";

  let faultContent = "";
  if (!isEngineer) {
    faultContent = `
      <div class="support-brief">
        <div class="support-path">${zh ? "核准業務呼叫經過：線上入口 → 申請系統 → 身分驗證" : "Approved business path: Web Gateway → Application Service → Identity Service"}</div>
        <p style="margin:0;color:var(--muted)">${escapeHtml(contactText)}</p>
        <p style="margin:0;font-size:12.5px;color:var(--muted)">${
          zh
            ? "角色資料投影：客服視角隱藏內部 operationId、程式碼行號與原始堆疊，避免技術細節干擾對外溝通。"
            : "Role projection: Support view hides internal operation IDs, code lines, and raw stack traces."
        }</p>
      </div>`;
  } else if (state.graphMode === "list") {
    faultContent = `
      <div class="fs-list">
        ${FAULT_NODES.map(
          (n) => `
          <button type="button" data-select-node="${n.id}" aria-pressed="${state.selectedNode === n.id}">
            <span><strong>${escapeHtml(n.service[state.locale])}</strong> · ${escapeHtml(n.roleLabel[state.locale])}</span>
            <code>${escapeHtml(n.op)} (${escapeHtml(n.statusCode)} ${escapeHtml(n.errorCode)})</code>
          </button>`
        ).join("")}
      </div>`;
  } else {
    faultContent = buildFaultSpaceHtml();
  }

  const inspectorHtml = isEngineer
    ? `
    <div class="fs-inspector">
      <div>
        <strong>${escapeHtml(focus.service[state.locale])} · ${escapeHtml(focus.roleLabel[state.locale])}</strong>
        <p>${escapeHtml(focus.op)}　${escapeHtml(focus.statusCode)} ${escapeHtml(focus.errorCode)}</p>
        <p>${escapeHtml(focus.time)} · ${zh ? "版本" : "Version"} ${escapeHtml(focus.version)}</p>
      </div>
      <div>
        <details id="wb-evidence-disclosure"${state.evidenceExpanded ? " open" : ""}>
          <summary>${zh ? "事件引用與反證核對" : "Event citation & counter-check"}</summary>
          <p>${escapeHtml(focus.evidence[state.locale])}</p>
          <code>${escapeHtml(focus.location)}</code>
        </details>
      </div>
    </div>`
    : "";

  let pagingBody = "";
  if (state.pageState === "preview") {
    pagingBody = `
      <strong class="paging-recipient">${zh ? "驗證團隊 · 主值班" : "Identity Team · Primary On-Call"}</strong>
      <p class="paging-sub">${zh ? "班表有效至 2026/12/29 18:00" : "Shift valid until 2026-12-29 18:00"}</p>
      <p class="paging-msg">${zh ? "站內訊息" : "In-app message"}<br>CS-1042 ${zh ? "故障通報，請登入認領" : "fault page — please sign in to claim"}</p>
      <ol class="paging-steps" aria-label="${zh ? "通報時程" : "Escalation schedule"}">
        <li>${zh ? "立即" : "Now"}</li>
        <li>${zh ? "10 分" : "10m"}</li>
        <li>${zh ? "20 分" : "20m"}</li>
      </ol>
      <p class="paging-sub">${zh ? "未認領才逐級通知，案件承辦不變。" : "Escalates only if unclaimed. Case ownership stays unchanged."}</p>
      <div class="paging-actions">
        <button type="button" class="btn btn-sm" id="fill-contact-btn">${zh ? "帶入聯絡說明" : "Insert contact brief"}</button>
      </div>
      <label class="paging-field" for="paging-reason">${zh ? "通報理由" : "Paging reason"}
        <textarea id="paging-reason" rows="2" maxlength="300" placeholder="${zh ? "說明已核對的線索及需要協助的事項" : "Describe verified clues and requested action"}">${escapeHtml(state.pageReason)}</textarea>
      </label>
      <div class="paging-actions">
        <button type="button" class="btn btn-primary" id="confirm-page-btn">${zh ? "確認通知值班人員" : "Confirm & Page On-Call"}</button>
      </div>
    `;
  } else if (state.pageState === "waiting") {
    pagingBody = `
      <div class="paging-status-box">
        <strong class="paging-recipient">${zh ? "驗證團隊 · 待認領" : "Identity Team · Waiting Claim"}</strong>
        <p style="margin:0" class="tone-warn">${zh ? "第 1 級 · 已送出，尚無已讀回條" : "Level 1 · Sent, awaiting read receipt"}</p>
        <p style="margin:0;color:var(--muted)">${zh ? "「已送出」僅代表站內投遞，不能據此認定有人接手。" : "'Sent' only confirms delivery, not that someone has taken ownership."}</p>
        <div class="paging-actions">
          ${
            isEngineer
              ? `<button type="button" class="btn btn-primary" id="claim-page-btn">${zh ? "認領通報（工程師）" : "Claim Page (Engineer)"}</button>`
              : `<button type="button" class="btn btn-sm" id="switch-to-eng-btn">${zh ? "切換至工程師視角認領" : "Switch to Engineer View to Claim"}</button>`
          }
          <button type="button" class="btn btn-sm" id="reset-page-btn">${zh ? "重設示範狀態" : "Reset Demo State"}</button>
        </div>
      </div>
    `;
  } else {
    pagingBody = `
      <div class="paging-status-box">
        <strong class="paging-recipient">${zh ? "驗證團隊 · 已認領" : "Identity Team · Claimed"}</strong>
        <p style="margin:0" class="tone-ok">${zh ? "eng-oncall 已於剛剛認領通報" : "Claimed by eng-oncall just now"}</p>
        <p style="margin:0;color:var(--muted)">${zh ? "案件承辦維持「客服一組」，工程修復後將交接回原案由客服回訪結案。" : "Case owner remains Support Team 1; engineering hands back in the same case after fix."}</p>
        <button type="button" class="btn btn-sm" id="reset-page-btn">${zh ? "重設示範狀態" : "Reset Demo State"}</button>
      </div>
    `;
  }

  return `
    <div class="wb-panel">
      <div class="case-head">
        <div class="case-head-meta">
          <span class="case-id">CS-1042</span>
          <span class="badge">P2</span>
          <span class="badge badge-new">${zh ? "案件處理：處理中" : "Case: In Progress"}</span>
          <span class="badge badge-ok">${zh ? "自動調查：分析完成" : "Investigation: Ready"}</span>
        </div>
        <span class="tone-warn">${zh ? "首次回應剩 7 分" : "First reply due in 7m"}</span>
      </div>

      <div class="case-grid">
        <div class="wb-subpanel">
          <div class="modes-head">
            <h3>${iconSvg("target", 18)} ${zh ? "故障定位" : "Fault Localization"}</h3>
            ${
              isEngineer
                ? `
              <div class="modes" role="group" aria-label="${zh ? "定位檢視模式" : "Localization view mode"}">
                <button type="button" data-graph-mode="2d" aria-pressed="${state.graphMode === "2d"}">${zh ? "呼叫圖" : "2D Graph"}</button>
                <button type="button" data-graph-mode="3d" aria-pressed="${state.graphMode === "3d"}">3D</button>
                <button type="button" data-graph-mode="list" aria-pressed="${state.graphMode === "list"}">${zh ? "清單" : "List"}</button>
              </div>`
                : ""
            }
          </div>

          <div class="finding">
            ${iconSvg("alert", 20)}
            <div>
              <small>${zh ? "初步研判 · 疑似來源 · 高信心" : "Hypothesis · Suspected Origin · High Confidence"}</small>
              <strong>${zh ? "身分驗證" : "Identity Service"}</strong>
              ${isEngineer ? `<code>VerifySessionToken</code>` : ""}
            </div>
          </div>

          ${faultContent}
          ${inspectorHtml}
        </div>

        <div class="wb-subpanel">
          <div class="paging-head">
            <h3>${iconSvg("bell", 18)} ${zh ? "值班通報" : "On-Call Paging"}</h3>
          </div>
          ${pagingBody}
        </div>
      </div>
    </div>
  `;
}

function parseClues(raw) {
  const traceMatch = raw.match(/\b(?:trace[:\s-]*)?([a-f0-9]{6,16})\b/i);
  const errMatch = raw.match(/\b(E-\d+|ERR_[A-Z0-9_]+|50\d)\b/i);
  const timeMatch = raw.match(/\b([01]?\d|2[0-3]):([0-5]\d)\b/);
  return {
    trace: traceMatch ? traceMatch[1] : "",
    errorCode: errMatch ? errMatch[1].toUpperCase() : "",
    time: timeMatch ? `${timeMatch[1]}:${timeMatch[2]}` : "",
  };
}

function renderIntake() {
  const zh = state.locale !== "en";
  const clues = parseClues(state.intakeError);
  const canInvestigate = Boolean(clues.trace || clues.time);

  return `
    <div class="wb-panel">
      <div class="intake-grid">
        <div class="intake-col">
          <h3 style="margin:0;font-size:16px">${zh ? "快速受理" : "Quick Intake"}</h3>
          <label class="intake-field" for="intake-system">
            ${zh ? "發生系統" : "System"}
            <select id="intake-system">
              <option value="online-apply" ${state.intakeSystem === "online-apply" ? "selected" : ""}>${zh ? "線上申請" : "Online Application"}</option>
              <option value="member-portal" ${state.intakeSystem === "member-portal" ? "selected" : ""}>${zh ? "會員查詢入口" : "Member Query Portal"}</option>
            </select>
          </label>
          <label class="intake-field" for="intake-error">
            ${zh ? "錯誤訊息（貼上即時辨識線索）" : "Error message (live clue parser)"}
            <input id="intake-error" type="text" value="${escapeHtml(state.intakeError)}">
          </label>
          <label class="intake-field" for="intake-desc">
            ${zh ? "操作描述" : "Operation description"}
            <textarea id="intake-desc" rows="3">${escapeHtml(state.intakeDesc)}</textarea>
          </label>
        </div>

        <div class="intake-col">
          <h3 style="margin:0;font-size:16px">${zh ? "送出前確認與辨識線索" : "Pre-submit Verification & Clues"}</h3>
          <ul class="clue-list">
            <li>
              <span>${zh ? "追蹤碼前綴" : "Trace prefix"}</span>
              <code>${clues.trace ? escapeHtml(clues.trace) : zh ? "未偵測（可先僅受理）" : "None (intake only)"}</code>
            </li>
            <li>
              <span>${zh ? "錯誤碼" : "Error code"}</span>
              <code>${clues.errorCode ? escapeHtml(clues.errorCode) : "—"}</code>
            </li>
            <li>
              <span>${zh ? "事發時間" : "Incident time"}</span>
              <code>${clues.time ? `${escapeHtml(clues.time)} (UTC+8)` : "—"}</code>
            </li>
          </ul>
          <p style="margin:0;font-size:13px;color:var(--muted)">
            ${
              canInvestigate
                ? zh
                  ? "已具備追蹤碼或事發時間，受理後將自動啟動背景日誌查詢。"
                  : "Trace or timestamp detected — background log investigation will start automatically."
                : zh
                  ? "目前僅有操作描述，可先取得案號，待補線索後再調查。"
                  : "Description only — you can still open a case immediately and add clues later."
            }
          </p>
          <div style="display:flex;flex-wrap:wrap;gap:8px">
            <button type="button" class="btn btn-primary" id="intake-submit-btn">
              ${canInvestigate ? (zh ? "受理並調查" : "Open & Investigate") : (zh ? "受理" : "Open Case")}
            </button>
            <button type="button" class="btn btn-sm" id="intake-demo-btn">${zh ? "套用合成範例" : "Reset Example"}</button>
          </div>
          ${
            state.intakeSubmitted
              ? `<p class="tone-ok" style="margin:0;font-size:13.5px">${
                  zh
                    ? "已建立合成案件 CS-1043，背景調查已排程（可點此前往 CS-1042 詳情體驗完整定位）。"
                    : "Synthetic case CS-1043 opened and investigation queued."
                }</p>`
              : ""
          }
        </div>
      </div>
    </div>
  `;
}

function renderWorkbench() {
  const zh = state.locale !== "en";
  const shell = document.getElementById("wb-shell");
  const body = document.getElementById("wb-body");
  const titleEl = document.getElementById("wb-topbar-title");
  const accName = document.getElementById("wb-account-name");
  const accMeta = document.getElementById("wb-account-meta");
  if (!shell || !body) return;

  // Preserve native disclosure state before replacing the workbench markup.
  const evidence = body.querySelector("#wb-evidence-disclosure");
  if (evidence) state.evidenceExpanded = evidence.open;

  shell.classList.toggle("collapsed", state.collapsed);
  const collapseBtn = document.getElementById("wb-collapse-btn");
  if (collapseBtn) collapseBtn.setAttribute("aria-expanded", String(!state.collapsed));

  document.getElementById("role-engineer")?.setAttribute("aria-pressed", String(state.role === "engineer"));
  document.getElementById("role-support")?.setAttribute("aria-pressed", String(state.role === "support"));

  if (accName && accMeta) {
    accName.textContent = state.role === "engineer" ? "eng-oncall" : "support-agent";
    accMeta.textContent =
      state.role === "engineer"
        ? zh
          ? "demo-tenant · 工程師"
          : "demo-tenant · Engineer"
        : zh
          ? "demo-tenant · 客服人員"
          : "demo-tenant · Support";
  }

  document.querySelectorAll("[data-wb-view]").forEach((btn) => {
    const view = btn.getAttribute("data-wb-view");
    btn.setAttribute("aria-current", view === state.wbView ? "page" : "false");
  });

  if (titleEl) {
    const titles = {
      list: zh ? "工作台 · 案件中心" : "Workbench · Cases",
      detail: zh ? "案件詳情 · CS-1042" : "Case Detail · CS-1042",
      intake: zh ? "新增報案" : "New Case Intake",
    };
    titleEl.textContent = titles[state.wbView];
  }

  if (state.wbView === "list") body.innerHTML = renderCaseList();
  else if (state.wbView === "intake") body.innerHTML = renderIntake();
  else body.innerHTML = renderCaseDetail();

  bindWorkbenchEvents();
}

function bindWorkbenchEvents() {
  const body = document.getElementById("wb-body");
  if (!body) return;

  body.querySelectorAll("[data-filter]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.quickFilter = btn.getAttribute("data-filter") || "";
      renderWorkbench();
    });
  });

  body.querySelectorAll("[data-open-case]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.wbView = "detail";
      renderWorkbench();
    });
  });

  body.querySelectorAll("[data-graph-mode]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.graphMode = btn.getAttribute("data-graph-mode") || "2d";
      renderWorkbench();
    });
  });

  body.querySelectorAll("[data-select-node]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.selectedNode = btn.getAttribute("data-select-node") || "auth";
      renderWorkbench();
    });
  });

  const yawInput = document.getElementById("fs-yaw");
  if (yawInput) {
    yawInput.addEventListener("input", (e) => {
      state.yaw = Number(e.target.value);
      renderWorkbench();
      document.getElementById("fs-yaw")?.focus();
    });
  }

  const tiltInput = document.getElementById("fs-tilt");
  if (tiltInput) {
    tiltInput.addEventListener("input", (e) => {
      state.tilt = Number(e.target.value);
      renderWorkbench();
      document.getElementById("fs-tilt")?.focus();
    });
  }

  document.getElementById("fs-reset")?.addEventListener("click", () => {
    state.yaw = 22;
    state.tilt = 18;
    renderWorkbench();
  });

  const reasonEl = document.getElementById("paging-reason");
  if (reasonEl) {
    reasonEl.addEventListener("input", (e) => {
      state.pageReason = e.target.value;
    });
  }

  document.getElementById("fill-contact-btn")?.addEventListener("click", () => {
    state.pageReason =
      state.locale === "en"
        ? "CS-1042 Web Gateway → Application Service → Identity Service (E-17). Please verify key expiry."
        : "CS-1042 線上入口 → 申請系統 → 身分驗證（E-17），請核對驗章金鑰狀態。";
    renderWorkbench();
  });

  document.getElementById("confirm-page-btn")?.addEventListener("click", () => {
    if (!state.pageReason.trim()) {
      state.pageReason =
        state.locale === "en"
          ? "Verified trace ab12cd and E-17 error; requesting on-call check."
          : "已核對追蹤碼 ab12cd 與錯誤碼 E-17，請值班窗口協助確認。";
    }
    state.pageState = "waiting";
    renderWorkbench();
  });

  document.getElementById("claim-page-btn")?.addEventListener("click", () => {
    state.pageState = "claimed";
    renderWorkbench();
  });

  document.getElementById("switch-to-eng-btn")?.addEventListener("click", () => {
    state.role = "engineer";
    renderWorkbench();
  });

  document.getElementById("reset-page-btn")?.addEventListener("click", () => {
    state.pageState = "preview";
    state.pageReason = "";
    renderWorkbench();
  });

  document.getElementById("intake-system")?.addEventListener("change", (e) => {
    state.intakeSystem = e.target.value;
  });

  document.getElementById("intake-error")?.addEventListener("input", (e) => {
    const pos = e.target.selectionStart;
    state.intakeError = e.target.value;
    state.intakeSubmitted = false;
    renderWorkbench();
    const nextInput = document.getElementById("intake-error");
    if (nextInput) {
      nextInput.focus();
      if (typeof pos === "number") nextInput.setSelectionRange(pos, pos);
    }
  });

  document.getElementById("intake-desc")?.addEventListener("input", (e) => {
    state.intakeDesc = e.target.value;
  });

  document.getElementById("intake-submit-btn")?.addEventListener("click", () => {
    state.intakeSubmitted = true;
    renderWorkbench();
  });

  document.getElementById("intake-demo-btn")?.addEventListener("click", () => {
    state.intakeError = "14:03 E-17 送出失敗 Trace ab12cd";
    state.intakeDesc =
      state.locale === "en"
        ? "Caller clicked submit and saw an error without receiving a case number."
        : "使用者按下送出申請後畫面顯示錯誤，未收到案號。";
    state.intakeSubmitted = false;
    renderWorkbench();
  });
}

function init() {
  // Initialize theme from storage
  try {
    const savedTheme = localStorage.getItem(STORAGE_THEME);
    if (savedTheme === "light" || savedTheme === "dark") {
      applyTheme(savedTheme, false);
    }
  } catch {}

  // Sync theme across tabs
  window.addEventListener("storage", (event) => {
    if (event.key === STORAGE_THEME) {
      applyTheme(event.newValue === "light" || event.newValue === "dark" ? event.newValue : "system", false);
    }
  });

  document.querySelectorAll("[data-theme-toggle]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const order = ["system", "light", "dark"];
      const next = order[(order.indexOf(state.theme) + 1) % order.length];
      applyTheme(next, true);
    });
  });

  document.querySelectorAll(".locale-btn[data-locale]").forEach((btn) => {
    btn.addEventListener("click", () => applyLocale(btn.getAttribute("data-locale") || "en", true));
  });

  // Mobile drawer
  const menuBtn = document.getElementById("nav-toggle");
  const drawer = document.getElementById("mobile-drawer");
  const headerEl = document.querySelector(".site-header");
  function setDrawer(open) {
    if (!menuBtn || !drawer) return;
    menuBtn.setAttribute("aria-expanded", String(open));
    drawer.hidden = !open;
    drawer.classList.toggle("open", open);
  }
  menuBtn?.addEventListener("click", () => setDrawer(drawer?.hidden ?? false));
  drawer?.querySelectorAll("a").forEach((a) => a.addEventListener("click", () => setDrawer(false)));
  document.addEventListener("click", (e) => {
    if (drawer && !drawer.hidden && headerEl && !headerEl.contains(e.target)) {
      setDrawer(false);
    }
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && drawer && !drawer.hidden) {
      setDrawer(false);
      menuBtn?.focus();
    }
  });

  // Workbench shell controls
  document.getElementById("wb-collapse-btn")?.addEventListener("click", () => {
    state.collapsed = !state.collapsed;
    renderWorkbench();
  });

  document.getElementById("role-engineer")?.addEventListener("click", () => {
    state.role = "engineer";
    renderWorkbench();
  });

  document.getElementById("role-support")?.addEventListener("click", () => {
    state.role = "support";
    renderWorkbench();
  });

  document.querySelectorAll("[data-wb-view]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.wbView = btn.getAttribute("data-wb-view") || "detail";
      renderWorkbench();
    });
  });

  // Copy quickstart command
  const copyBtn = document.getElementById("copy-cmd-btn");
  copyBtn?.addEventListener("click", async () => {
    const cmd = document.getElementById("quickstart-cmd")?.textContent || "";
    try {
      await navigator.clipboard.writeText(cmd);
      copyBtn.textContent = t("qs.copied");
      setTimeout(() => {
        copyBtn.textContent = t("qs.copy");
      }, 2000);
    } catch {}
  });

  // Initialize locale (English default)
  let initialLocale = "en";
  try {
    const savedLocale = localStorage.getItem(STORAGE_LOCALE);
    if (savedLocale === "en" || savedLocale === "zh-TW") initialLocale = savedLocale;
  } catch {}
  applyLocale(initialLocale, false);
}

init();
