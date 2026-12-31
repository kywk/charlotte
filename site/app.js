// Charlotte Official Site — Interactive Workbench & Theme / Locale Controller
// Uses strictly public synthetic walkthrough data from docs/architecture/workbench.md.

const STORAGE_THEME = "charlotte.site.theme";
const STORAGE_LOCALE = "charlotte.site.locale";

const I18N = {
  "zh-TW": {
    "page.title": "Charlotte｜事件調查工作台",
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
    "ctrl.toggle": "導覽選單",
    "ctrl.mobile": "行動版導覽",
    "ctrl.primary": "主要導覽",
    "ctrl.home": "Charlotte 首頁",
    "ctrl.theme": "外觀主題",
    "theme.system": "自動",
    "theme.light": "淺色",
    "theme.dark": "深色",
    "theme.prefix": "主題：",
    "hero.title": "從一筆報案找出故障線索",
    "hero.lead": "使用者回報申請送出失敗，畫面顯示 E-17，沒有案號。客服在 Charlotte 用事發時間和追蹤碼比對授權日誌，找出這次操作的呼叫路徑，判斷該請哪個團隊查證。",
    "hero.ctaPrimary": "開啟線上展示",
    "hero.ctaPreview": "預覽工作台",
    "cv.title": "交接時，確認三件事",
    "cv.s1t": "哪裡出錯？",
    "cv.s1d": "身分驗證服務回傳 ERR_KEY_EXPIRED。工程師可先核對驗章金鑰是否過期。",
    "cv.s2t": "該通知誰？",
    "cv.s2d": "客服先查責任目錄，核對驗證團隊的班表，確認值班人員並填寫原因後再送出站內通報。",
    "cv.s3t": "誰已接手？",
    "cv.s3d": "通報已送達或已讀，仍可能沒人接手。交班前，回到原案查看哪位值班工程師已認領通報。",
    "wb.title": "查查看，申請為何送出失敗？",
    "wb.openDemo": "開啟完整展示",
    "wb.roleSwitchAria": "切換操作角色",
    "wb.roleEngineer": "工程師",
    "wb.roleSupport": "客服",
    "wb.hint": "互動展示使用合成資料。在「工程師」的「案件詳情」切換到 3D，沿著呼叫圖從申請系統追到身分驗證。",
    "wb.navNew": "新增報案",
    "wb.features": "工作台功能",
    "wb.navWorkbench": "案件清單",
    "wb.navCase": "案件詳情",
    "wf.title": "從報案到修復驗證的七個步驟",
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
    "bd.title": "AI 建議與人員決策界線",
    "bd.c1t": "AI 只提假設，不自動發通知",
    "bd.c1d": "AI 不選擇收件人、不自動發送通報、不直接對外回覆；即使停用 AI 分析管道，人員仍可直接依事件證據查證。",
    "bd.c2t": "無證據不畫線，逾時不武斷歸責",
    "bd.c2d": "只有實際觀測到的呼叫才建立圖邊；僅有逾時證據、多候選同分或缺少合格值班人時，主動回退人工協調。",
    "bd.c3t": "角色資料投影與最小揭露",
    "bd.c3d": "客服只看核准的業務名稱與聯絡說明，工程師按權限查閱事件時間線、版本快照與程式位置，敏感線索不入網址。",
    "bd.c4t": "狀態分離與完整稽核軌跡",
    "bd.c4d": "送達、已讀、認領與主管裁定皆獨立留存；認領通報不改變案件承辦，所有設定與通報操作皆具稽核與保存控管。",
    "arch.title": "系統架構與整合",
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
    "qs.title": "快速開始",
    "qs.desc": "本機建置請使用 .tool-versions 指定的 Go 與 Node.js 版本。",
    "qs.cmdTitle": "執行 Go 測試並建置前端",
    "qs.copy": "複製指令",
    "qs.copied": "已複製",
    "qs.d1t": "設計規範",
    "qs.d2t": "工作台操作指南",
    "qs.d3t": "站點設定",
    "qs.d4t": "文件索引",
    "footer.copy": "Copyright 2026 yu-zhi.chen · 以 Apache License 2.0 授權",
    "footer.glossary": "領域詞彙",
  },
  en: {
    "page.title": "Charlotte | Incident investigation",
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
    "ctrl.toggle": "Navigation menu",
    "ctrl.mobile": "Mobile navigation",
    "ctrl.primary": "Primary navigation",
    "ctrl.home": "Charlotte Home",
    "ctrl.theme": "Appearance",
    "theme.system": "Auto",
    "theme.light": "Light",
    "theme.dark": "Dark",
    "theme.prefix": "Theme: ",
    "hero.title": "Find clues behind a failed request",
    "hero.lead": "A user reports that submitting an application returned E-17 instead of an application number. In Charlotte, support staff use the incident time and trace ID to find the call path in authorized logs and decide which team should investigate.",
    "hero.ctaPrimary": "Try Live Demo",
    "hero.ctaPreview": "Preview workbench",
    "cv.title": "Three checks for every handoff",
    "cv.s1t": "Where did it fail?",
    "cv.s1d": "The call graph shows that the identity service returned ERR_KEY_EXPIRED. An engineer can start by checking whether the signature verification key has expired.",
    "cv.s2t": "Who’s on call?",
    "cv.s2d": "Support staff check the service directory and the identity team’s schedule, confirm who’s on call and enter a reason before sending an in-app page.",
    "cv.s3t": "Who accepted the page?",
    "cv.s3d": "A page can be read and still go unclaimed. Before handing over a shift, check the original case to see which on-call engineer claimed it.",
    "wb.title": "Investigate a failed submission",
    "wb.openDemo": "Open full demo",
    "wb.roleSwitchAria": "Switch operator perspective",
    "wb.roleEngineer": "Engineer",
    "wb.roleSupport": "Support",
    "wb.hint": "This demo uses synthetic data. In the Engineer view, open Case details and select 3D to follow the call from the application system to the identity service.",
    "wb.navNew": "New case",
    "wb.features": "Workbench features",
    "wb.navWorkbench": "Case queue",
    "wb.navCase": "Case details",
    "wf.title": "Incident workflow in seven steps",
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
    "bd.title": "AI suggestions and human decisions",
    "bd.c1t": "AI proposes, never pages or replies",
    "bd.c1d": "AI never picks recipients, triggers pages, or messages customers. When AI is disabled, operators still verify directly from event evidence.",
    "bd.c2t": "No fabricated edges or timeout blame",
    "bd.c2d": "Only observed calls draw graph edges. Timeout-only evidence, tied candidates, or missing eligible responders fall back to manual handoff.",
    "bd.c3t": "Role-based data projection",
    "bd.c3d": "Support sees approved business names and contact briefs; engineers see timelines, snapshots, and code locations. Sensitive clues stay out of URLs.",
    "bd.c4t": "Separated states & full audit trail",
    "bd.c4d": "Delivery, read receipts, claim, and lead review are tracked independently. Claiming a page never changes case ownership.",
    "arch.title": "System architecture and integrations",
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
    "qs.title": "Quick Start",
    "qs.desc": "For a local build, use the Go and Node.js versions in .tool-versions.",
    "qs.cmdTitle": "Run Go tests and build the UI",
    "qs.copy": "Copy",
    "qs.copied": "Copied",
    "qs.d1t": "Design guidelines",
    "qs.d2t": "Workbench guide",
    "qs.d3t": "Configuration",
    "qs.d4t": "Documentation index",
    "footer.copy": "Copyright 2026 yu-zhi.chen · Licensed under Apache License 2.0",
    "footer.glossary": "Glossary",
  },
};

const state = { locale: "en", theme: "system", role: "engineer" };
const frame = document.querySelector(".wb-frame");
const tabs = [...document.querySelectorAll(".feature-tabs [role=tab]")];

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
  renderWorkbench();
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
  document.querySelector('meta[name="description"]').content = t("hero.lead");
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

function selectTab(tab) {
  for (const item of tabs) {
    item.tabIndex = item === tab ? 0 : -1;
    item.setAttribute("aria-selected", String(item === tab));
  }
  frame.parentElement.setAttribute("aria-labelledby", tab.id);
  frame.title = tab.textContent;
  const list = tab.parentElement;
  if (tab.offsetLeft < list.scrollLeft) list.scrollLeft = tab.offsetLeft;
  else if (tab.offsetLeft + tab.offsetWidth > list.scrollLeft + list.clientWidth)
    list.scrollLeft = tab.offsetLeft + tab.offsetWidth - list.clientWidth;
}

function renderWorkbench(path) {
  const tab = tabs.find(item => item.tabIndex === 0);
  selectTab(tab);
  if (!frame.hasAttribute("src")) return;
  frame.contentWindow.dispatchEvent(new CustomEvent("preview", { detail: { ...state, path } }));
}

function initPreview() {
  tabs.forEach((tab, i) => {
    tab.addEventListener("click", () => {
      selectTab(tab);
      renderWorkbench(tab.dataset.path);
    });
    tab.addEventListener("keydown", event => {
      const next = { ArrowLeft: (i + tabs.length - 1) % tabs.length,
        ArrowRight: (i + 1) % tabs.length, Home: 0, End: tabs.length - 1 }[event.key];
      if (next === undefined) return;
      event.preventDefault();
      tabs[next].focus({ preventScroll: true });
      tabs[next].click();
    });
  });
  const roles = document.querySelectorAll(".wb-role-switch button");
  roles.forEach(button => button.addEventListener("click", () => {
    state.role = button.id.slice(5);
    roles.forEach(item => item.setAttribute("aria-pressed", String(item === button)));
    renderWorkbench();
  }));
  frame.addEventListener("load", () => {
    const child = frame.contentWindow;
    child.addEventListener("preview-route", event => {
      const path = event.detail;
      const tab = tabs.find(item => item.dataset.path === path);
      selectTab(tab || (path.startsWith("/cases/") ? tabs[0] : tabs[1]));
    });
    renderWorkbench(tabs.find(item => item.tabIndex === 0).dataset.path);
  });
  frame.src = "./demo/?preview=1&theme=light&lang=" + state.locale + "#/cases/case-1042";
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

  document.querySelectorAll('.site-header a[href^="#"]').forEach((link) => {
    link.addEventListener("click", () => revealDetails(link.hash));
  });
  function revealDetails(hash) {
    const target = document.getElementById(hash.slice(1));
    if (target instanceof HTMLDetailsElement) target.open = true;
  }
  window.addEventListener("hashchange", () => revealDetails(location.hash));
  revealDetails(location.hash);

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
  window.matchMedia("(min-width: 1280px)").addEventListener("change", () => setDrawer(false));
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
  initPreview();
}

init();
