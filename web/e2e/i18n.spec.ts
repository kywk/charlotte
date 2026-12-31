import { expect, test } from '@playwright/test'
import { en } from '../src/i18n/en'
import { zhTW, type MessageKey } from '../src/i18n/zh-TW'
import { fill, mergeLabels, t, useMessage } from '../src/i18n'

const keys = Object.keys(zhTW) as MessageKey[]

test('中英文文案鍵一致、沒有空白值，代入欄位相同', () => {
  expect(Object.keys(en).sort()).toEqual([...keys].sort())
  const params = (text: string) => [...new Set([...text.matchAll(/\{(\w+)/g)].map(match => match[1]))].sort()
  for (const key of keys) {
    expect(zhTW[key].trim(), 'zh-TW ' + key).not.toBe('')
    expect(en[key].trim(), 'en ' + key).not.toBe('')
    expect(params(en[key]), key).toEqual(params(zhTW[key]))
  }
})

test('英文文案沒有殘留中文或全形標點', () => {
  expect(keys.filter(key => /[\u3000-\u303f\u3400-\u9fff\uff00-\uffef]/.test(en[key]))).toEqual([])
})

test('代入數值並依數量選擇單複數', () => {
  expect(fill(en['knowledge.count'], { n: 1 })).toBe('1 article')
  expect(fill(en['knowledge.count'], { n: 0 })).toBe('0 articles')
  expect(fill(en['knowledge.count'], { n: 12 })).toBe('12 articles')
  expect(fill('{a}{b}', { a: '{b}' })).toBe('{b}{b}')
  expect(t('find.title', { words: 'E-17' })).toBe('搜尋「E-17」')
})

test('訊息可接續前一則，標籤合併後仍逐次讀取', () => {
  const message = useMessage()
  message.value = 'a'
  message.value = before => before + 'b'
  message.value = before => before + 'c'
  expect(message.value).toBe('abc')
  message.value = ''
  expect(message.value).toBe('')

  let word = 'one'
  const labels = mergeLabels({ get first() { return word } }, { second: 'x' })
  word = 'two'
  expect({ ...labels }).toEqual({ first: 'two', second: 'x' })
})
