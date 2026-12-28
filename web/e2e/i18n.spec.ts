import { expect, test } from '@playwright/test'
import { en } from '../src/i18n/en'
import { zhTW } from '../src/i18n/zh-TW'
import { normalizeLocale, setLocale, t, useI18n } from '../src/i18n'

test('en 與 zh-TW 語系字典鍵完全對齊且無空白值', () => {
  const zhKeys = Object.keys(zhTW).sort()
  const enKeys = Object.keys(en).sort()
  expect(enKeys).toEqual(zhKeys)
  for (const key of zhKeys as (keyof typeof zhTW)[]) {
    expect(zhTW[key].trim().length, `zh-TW missing ${key}`).toBeGreaterThan(0)
    expect(en[key].trim().length, `en missing ${key}`).toBeGreaterThan(0)
  }
})

test('setLocale 切換語系、參數插值與無效值退回 zh-TW', () => {
  const { locale } = useI18n()
  expect(normalizeLocale('en-US')).toBe('en')
  expect(normalizeLocale('EN')).toBe('en')
  expect(normalizeLocale('zh-Hant-TW')).toBe('zh-TW')
  expect(normalizeLocale(undefined)).toBe('zh-TW')

  setLocale('en')
  expect(locale.value).toBe('en')
  expect(t('login.heading')).toBe('Sign in to Workbench')
  expect(t('denied.title', { subject: 'cases' })).toBe('No permission to view cases')

  setLocale('zh-TW')
  expect(locale.value).toBe('zh-TW')
  expect(t('login.heading')).toBe('登入工作台')
  expect(t('denied.title', { subject: '案件資料' })).toBe('無權讀取案件資料')
})
