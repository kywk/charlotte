import { expect, test } from '@playwright/test'
import './locales'
import { changedKeys, problems, shortened, toForm, toPatch, type PolicyView } from '../src/policy'

const sampleView: PolicyView = {
  version: 3,
  settings: {
    transitions: [{ from: 'closed', to: 'working', roles: ['support_lead', 'admin'], reasonRequired: true }],
    windowsMinutes: [5, 15, 60],
    maxCalls: 32,
    maxRounds: 5,
    totalSeconds: 15,
    remindMinutes: 30,
    calendar: {
      timeZone: 'Asia/Taipei',
      weeklySlots: ['Mon 09:00-18:00', 'Tue 09:00-18:00'],
      holidays: ['2027-01-01'],
      pauseOnWaiting: true,
      targets: [
        { priority: 'P1', firstMinutes: 15, resolveMinutes: 240 },
        { priority: 'P2', firstMinutes: 30, resolveMinutes: 480 },
        { priority: 'P3', firstMinutes: 60, resolveMinutes: 1440 },
        { priority: 'P4', firstMinutes: 240, resolveMinutes: 2880 },
      ],
    },
    destinationRefs: ['hook-1'],
    recognitionEnabled: false,
    knowledgeRef: '',
    retentionDays: { case: 365, draft: 30 },
  },
  approved: {
    destinations: [{ id: 'hook-1', kind: 'webhook' }, { id: 'mail-1', kind: 'email' }],
    recognition: [],
    embeddings: [],
    retention: [],
  },
}

test('toForm、changedKeys 與 toPatch 僅送出變更區段', () => {
  const base = toForm(sampleView)
  expect(changedKeys(base, base)).toEqual([])
  expect(toPatch(base, base)).toEqual({})

  const next = { ...base, remindMinutes: 45, 'destination.mail-1': true }
  expect(changedKeys(next, base).sort()).toEqual(['destination.mail-1', 'remindMinutes'])
  expect(toPatch(next, base)).toEqual({
    remindMinutes: 45,
    destinationRefs: ['hook-1', 'mail-1'],
  })
})

test('problems 偵測無效時區、重疊時段、無工作時間、假日期與遞減時間窗', () => {
  const base = toForm(sampleView)
  expect(problems(base)).toEqual({})

  const bad = {
    ...base,
    timeZone: 'Mars/Olympus',
    'slot.Mon': '09:00-12:00, 11:30-15:00',
    holidays: '2027-02-30',
    windowsMinutes: '15, 5',
  }
  const found = problems(bad)
  expect(found.timeZone).toBeTruthy()
  expect(found['slot.Mon']).toBeTruthy()
  expect(found.holidays).toBeTruthy()
  expect(found.windowsMinutes).toBeTruthy()

  const noSlots = { ...base, 'slot.Mon': '', 'slot.Tue': '' }
  expect(problems(noSlots)['slot.Mon']).toBeTruthy()
})

test('shortened 僅標出縮短或新設保存天數的類別', () => {
  const base = toForm(sampleView)
  const next = { ...base, 'retention.case': 180, 'retention.draft': 60, 'retention.audit': 90 }
  expect(shortened(next, base)).toEqual([
    { key: 'case', from: '365 天', to: '180 天' },
    { key: 'audit', from: '未設定', to: '90 天' },
  ])
})
