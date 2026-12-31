import { expect, test } from '@playwright/test'
import './locales'
import { after, axis, byBucket, duration, label, shownPercent, total, type Metric } from '../src/metrics'

test('byBucket 與 total 正確彙整首次回應與處理達標率', () => {
  const rows: Metric[] = [
    { bucket: '2026-12-01', measure: 'first_reply', cases: 10, incidents: 2, eligible: 8, onTime: 7 },
    { bucket: '2026-12-01', measure: 'resolution', cases: 10, incidents: 2, eligible: 5, onTime: 5, handlingMinutes: 300, resolved: 5, reopened: 1 },
    { bucket: '2026-12-02', measure: 'first_reply', cases: 4, incidents: 1, eligible: 4, onTime: 4 },
  ]
  const map = byBucket(rows)
  expect(map.get('2026-12-01')?.first).toEqual({ onTime: 7, eligible: 8, pending: 2 })
  expect(map.get('2026-12-01')?.resolution).toEqual({ onTime: 5, eligible: 5, pending: 5 })

  const all = total(map.values())
  expect(all.cases).toBe(14)
  expect(all.first).toEqual({ onTime: 11, eligible: 12, pending: 2 })
  expect(all.minutes).toBe(300)
  expect(all.resolved).toBe(5)
  expect(all.reopened).toBe(1)
})

test('shownPercent 無條件捨去避免未全數達標顯示 100%，duration 格式化小時與分鐘', () => {
  expect(shownPercent(99.99)).toBe('99.9%')
  expect(shownPercent(100)).toBe('100%')
  expect(duration(45)).toBe('45 分')
  expect(duration(60)).toBe('1 小時')
  expect(duration(125)).toBe('2 小時 5 分')
})

test('axis、after 與 label 依時區補齊空白日／週／月區間', () => {
  expect(after('2026-12-31', 'day')).toBe('2027-01-01')
  expect(after('2026-12-01', 'month')).toBe('2027-01-01')
  expect(axis(['2026-12-03'], 'day', new Date('2026-12-01T00:00:00Z'), new Date('2026-12-04T00:00:00Z'), 'UTC')).toEqual([
    '2026-12-01', '2026-12-02', '2026-12-03',
  ])
  expect(label('2026-12-01', 'month')).toBe('2026/12')
  expect(label('2026-12-07', 'week')).toBe('12/7 起')
  expect(label('2026-12-07', 'day')).toBe('12/7')
})
