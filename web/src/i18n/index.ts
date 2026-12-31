import { customRef, readonly, shallowRef, type Ref } from 'vue'
import { en } from './en'
import { zhTW, type MessageKey, type Messages } from './zh-TW'

export type Locale = 'zh-TW' | 'en'
export type { MessageKey, Messages }
declare global {
  interface Window { dogstackLocale: { readonly value: Locale; set(value: Locale): void } }
}

export const locales: Record<Locale, string> = {
  'zh-TW': '繁體中文',
  en: 'English',
}
const catalogs: Record<Locale, Messages> = { 'zh-TW': zhTW, en }

// public/theme.js owns the choice, its storage and <html lang>. This only lets the screen follow it.
const current = shallowRef<Locale>(typeof window === 'undefined' ? 'zh-TW' : window.dogstackLocale.value)
if (typeof window !== 'undefined') window.addEventListener('dogstack:locale', () => { current.value = window.dogstackLocale.value })
export const setLocale = (next: Locale) => window.dogstackLocale.set(next)

type Params = Record<string, string | number | undefined>

/** `{n}` is replaced by a value. `{n|case|cases}` picks the first word for exactly one, and the second otherwise. */
export function fill(template: string, params: Params) {
  return template.replace(/\{(\w+)(?:\|([^|}]*)\|([^}]*))?\}/g, (whole, name: string, one?: string, many?: string) => {
    if (!(name in params)) return whole
    return many === undefined ? String(params[name] ?? '') : String(params[name]) === '1' ? one! : many
  })
}

export function t(key: MessageKey, params?: Params): string {
  const template = catalogs[current.value][key]
  return params ? fill(template, params) : template
}

/** Words given as a function follow a change of language while they are on screen. They receive what was shown before. */
type Words = string | ((before: string) => string)
export function useMessage() {
  let read = () => ''
  return customRef((track, trigger) => ({
    get() { track(); return read() },
    set(words: Words) {
      const before = read
      read = typeof words === 'string' ? () => words : words.length ? () => words(before()) : words as () => string
      trigger()
    },
  })) as Ref<string, Words>
}

/** Joins label sets without fixing their language, which a spread would do. */
export function mergeLabels<A extends object, B extends object>(a: A, b: B) {
  return Object.defineProperties({}, { ...Object.getOwnPropertyDescriptors(a), ...Object.getOwnPropertyDescriptors(b) }) as A & B
}

const tags: Record<Locale, string> = { 'zh-TW': 'zh-TW', en: 'en-US' }
/** One formatter per language. Building one per cell is what makes long lists slow. */
export function dateFormat(options: Intl.DateTimeFormatOptions) {
  const made: Partial<Record<Locale, Intl.DateTimeFormat>> = {}
  return (at: Date | number) => (made[current.value] ??= new Intl.DateTimeFormat(tags[current.value], options)).format(at)
}
export const count = (value: number) => value.toLocaleString(tags[current.value])

export function useI18n() {
  return { locale: readonly(current), locales, setLocale, t }
}
