import { readonly, shallowRef } from 'vue'
import { en } from './en'
import { zhTW, type MessageKey, type Messages } from './zh-TW'

export type Locale = 'zh-TW' | 'en'
export type { MessageKey, Messages }

export const locales: Record<Locale, string> = {
  'zh-TW': '繁體中文',
  en: 'English',
}

const catalogs: Record<Locale, Messages> = {
  'zh-TW': zhTW,
  en,
}

const storageKey = 'charlotte.locale'
const current = shallowRef<Locale>('zh-TW')

export function normalizeLocale(raw: string | null | undefined): Locale {
  if (!raw) return 'zh-TW'
  const lower = raw.trim().toLowerCase()
  if (lower === 'en' || lower.startsWith('en-')) return 'en'
  return 'zh-TW'
}

function applyLang(next: Locale) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = next
  }
}

export function initLocale() {
  let saved: string | null = null
  try {
    if (typeof localStorage !== 'undefined') saved = localStorage.getItem(storageKey)
  } catch { /* Browser storage may be disabled. */ }
  const next = normalizeLocale(saved)
  current.value = next
  applyLang(next)
  return next
}

export function setLocale(next: Locale) {
  const valid = normalizeLocale(next)
  current.value = valid
  applyLang(valid)
  try {
    if (typeof localStorage !== 'undefined') localStorage.setItem(storageKey, valid)
  } catch { /* Keep this tab usable. */ }
}

export function t(key: MessageKey, params?: Record<string, string | number>): string {
  const template = catalogs[current.value][key] ?? zhTW[key]
  if (!params) return template
  return template.replace(/\{(\w+)\}/g, (_, name: string) =>
    name in params ? String(params[name]) : `{${name}}`)
}

export function useI18n() {
  return {
    locale: readonly(current),
    locales,
    setLocale,
    t,
  }
}
