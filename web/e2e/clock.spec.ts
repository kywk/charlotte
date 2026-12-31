import { expect, test } from '@playwright/test'
import './locales'
import { countdown, exact, soon } from '../src/clock'
import { time } from '../src/ops'

test('期限倒數保留分鐘、跨日與一小時邊界', () => {
  const now = Date.parse('2026-12-31T23:59:00Z')
  for (const [minutes, label, urgent] of [
    [-61, '逾期 1 時 1 分', false], [0, '剩 0 分', true],
    [60, '剩 1 時', true], [61, '剩 1 時 1 分', false], [1500, '剩 1 天 1 時', false],
  ] as const) {
    const due = new Date(now + minutes * 60000).toISOString()
    expect(countdown(due, now)).toBe(label)
    expect(soon(due, now)).toBe(urgent)
  }
})

test('交替檢視站點與本機時間時保留各自時區和秒數', () => {
  const value = '2026-12-31T16:00:01Z'
  for (const timeZone of ['Asia/Taipei', undefined, 'UTC', 'Asia/Taipei']) {
    expect(time(value, timeZone)).toBe(new Date(value).toLocaleString('zh-TW', {
      dateStyle: 'short', timeStyle: 'medium', hourCycle: 'h23', timeZone,
    }))
  }
  expect(exact(value)).toBe(new Date(value).toLocaleString('zh-TW', { hour12: false }))
  expect(exact()).toBe('未設定')
})
