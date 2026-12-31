import { customRef, readonly, shallowRef, type Ref } from 'vue'
import { createI18n, type I18n, type Params } from './dogstack-i18n.js'
import type { MessageKey } from './keys'

export type { MessageKey }
declare global {
  interface Window { dogstackLocale: { readonly value: string; readonly locales: string[]; set(value: string): void } }
}

let i18n: I18n<MessageKey>
const locale = shallowRef('')
/** The language that could not be loaded. The one on screen stays. */
export const failed = shallowRef<string>()

/** Reads the chosen language. Nothing may be drawn before this settles. */
export function connect(options: Parameters<typeof createI18n>[0]) {
  i18n = createI18n<MessageKey>(options)
  i18n.subscribe(() => { locale.value = i18n.locale; failed.value = undefined })
  i18n.onError = () => {
    failed.value = window.dogstackLocale.value
    locale.value = i18n.locale
    // theme.js already announced the language that never came.
    document.documentElement.lang = i18n.locale
  }
  return i18n.start()
}

export async function setLocale(next: string) {
  try {
    await i18n.set(next)
    failed.value = undefined
  } catch { failed.value = next }
}

// Reading the ref is what makes a rendered text follow the language.
const current = () => { void locale.value; return i18n }
export const t = (key: MessageKey, params?: Params): string => current().t(key, params)
/** A sentence that the server wrote, by its code. Without a translation the original stays. */
export function said(original: string, code?: string, params?: Params): string {
  // An empty service means that the server does not know it. The original says so in its own words.
  return current().server(code, params?.service === '' ? { ...params, service: t('fault.unknownService') } : params, original)
}
export interface Phrase { code: string; params?: Params }
/** Sentences with their codes in the same order. A sentence without one has an empty code. */
export const saidAll = (originals?: string[], codes?: Phrase[]) =>
  (originals ?? []).map((text, i) => said(text, codes?.[i]?.code, codes?.[i]?.params))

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

export const dateFormat = (options: Intl.DateTimeFormatOptions) => (at: Date | number) => current().date(at, options)
export const count = (value: number) => current().number(value)

export function useI18n() {
  return { locale: readonly(locale), locales: i18n.locales, setLocale, t }
}
