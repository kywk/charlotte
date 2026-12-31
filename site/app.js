// Charlotte Official Site — Interactive Workbench & Theme / Locale Controller
// Uses strictly public synthetic walkthrough data from docs/architecture/workbench.md.

import { createI18n } from "./dogstack-i18n.js";

const STORAGE_THEME = "charlotte.site.theme";
const STORAGE_LOCALE = "charlotte.site.locale";

// The build writes the list of languages and the address of each pack into the page.
const { files, ...manifest } = JSON.parse(document.getElementById("locales").textContent);
const i18n = createI18n({
  manifest,
  async load(tag) {
    const response = await fetch(files[tag]);
    if (!response.ok) throw new Error(`Language pack ${tag}: ${response.status}`);
    return response.json();
  },
});
const t = i18n.t;

const state = { locale: manifest.default, theme: "system", role: "engineer" };
const frame = document.querySelector(".wb-frame");
const tabs = [...document.querySelectorAll(".feature-tabs [role=tab]")];

function updateThemeControls() {
  // Until a pack is here the words in the page are already right.
  if (!i18n.has("theme.system")) return;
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

const failure = document.getElementById("locale-failed");
let wanted;

// The words on the page stay until the new pack is complete.
async function applyLocale(value, persist = true) {
  wanted = value;
  try {
    await i18n.set(value);
  } catch {
    if (wanted === value) failure.hidden = false;
    return;
  }
  if (wanted !== value) return;
  failure.hidden = true;
  state.locale = value;
  document.documentElement.lang = value;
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
  document.querySelectorAll("[data-i18n-href]").forEach((el) => {
    el.href = t(el.getAttribute("data-i18n-href"));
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

async function init() {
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
    btn.addEventListener("click", () => applyLocale(btn.dataset.locale));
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

  document.getElementById("locale-retry").addEventListener("click", () => applyLocale(wanted));
  let saved;
  try {
    saved = localStorage.getItem(STORAGE_LOCALE);
  } catch {}
  await applyLocale(manifest.locales.some((item) => item.tag === saved) ? saved : manifest.default, false);
  document.documentElement.removeAttribute("data-pending");
  initPreview();
}

init();
