import { categories, type Category } from './ops'

export const days = { Mon: '週一', Tue: '週二', Wed: '週三', Thu: '週四', Fri: '週五', Sat: '週六', Sun: '週日' }
type Day = keyof typeof days
const priorities = ['P1', 'P2', 'P3', 'P4'] as const
type Priority = typeof priorities[number]

interface Settings {
  windowsMinutes: number[]; maxCalls: number; maxRounds: number; totalSeconds: number; remindMinutes: number
  calendar: {
    timeZone: string; weeklySlots: string[]; holidays: string[]; pauseOnWaiting: boolean
    targets: { priority: Priority; firstMinutes: number; resolveMinutes: number }[]
  }
  destinationRefs?: string[]; recognitionEnabled?: boolean; knowledgeRef?: string
  retentionDays?: Partial<Record<Category, number>>
}
interface Site { id: string; kind: string; external?: boolean }
export interface PolicyView {
  version: number
  settings: Settings
  approved?: { destinations: Site[]; recognition: Site[]; embeddings: Site[]
    retention: { category: Category; minDays: number; maxDays: number }[] }
}

// One entry per input, so another administrator's change to a different input
// of the same setting survives a save.
export type Form = Record<string, string | number | boolean>

export const names: Record<string, string> = {
  timeZone: '時區', holidays: '假日', pause: '待補件時暫停計時', remindMinutes: '期限前提醒',
  windowsMinutes: '時間窗', maxCalls: '查詢次數上限', maxRounds: '補查輪數上限', totalSeconds: '查詢總時限',
  recognitionEnabled: '附件辨識', knowledgeRef: '向量模型',
  ...Object.fromEntries(Object.entries(days).map(([day, name]) => ['slot.' + day, name + '工作時段'])),
  ...Object.fromEntries(priorities.flatMap(p => [['first.' + p, p + ' 首次回應'], ['resolve.' + p, p + ' 處理']])),
  ...Object.fromEntries(Object.entries(categories).map(([key, { name }]) => ['retention.' + key, name + '保存天數'])),
}
export const nameOf = (key: string) => names[key] ?? '通知目的地 ' + key.slice('destination.'.length)

const split = (text: string) => text.split(/[\s,，、]+/).filter(Boolean)
const picked = (form: Form, prefix: string) => Object.keys(form).filter(key => key.startsWith(prefix) && form[key] !== '' && form[key] !== false)

export function toForm({ settings: s, approved }: PolicyView): Form {
  const form: Form = {
    timeZone: s.calendar.timeZone, holidays: s.calendar.holidays.join('\n'), pause: s.calendar.pauseOnWaiting,
    remindMinutes: s.remindMinutes, windowsMinutes: s.windowsMinutes.join(', '),
    maxCalls: s.maxCalls, maxRounds: s.maxRounds, totalSeconds: s.totalSeconds,
  }
  for (const day of Object.keys(days))
    form['slot.' + day] = s.calendar.weeklySlots.filter(slot => slot.startsWith(day)).map(slot => slot.slice(4)).join(', ')
  for (const { priority, firstMinutes, resolveMinutes } of s.calendar.targets) {
    form['first.' + priority] = firstMinutes
    form['resolve.' + priority] = resolveMinutes
  }
  if (!approved) return form
  form.recognitionEnabled = !!s.recognitionEnabled
  form.knowledgeRef = s.knowledgeRef ?? ''
  for (const id of [...approved.destinations.map(site => site.id), ...s.destinationRefs ?? []])
    form['destination.' + id] = !!s.destinationRefs?.includes(id)
  for (const key of Object.keys(categories) as Category[]) form['retention.' + key] = s.retentionDays?.[key] ?? ''
  return form
}

export const changedKeys = (form: Form, base: Form) => Object.keys({ ...base, ...form }).filter(key => (form[key] ?? false) !== (base[key] ?? false))

/** Only the settings that contain a changed input. Calendar, destinations and periods are replaced as a whole. */
export function toPatch(form: Form, base: Form): Partial<Settings> {
  const changed = changedKeys(form, base)
  const touched = (...prefixes: string[]) => changed.some(key => prefixes.some(prefix => key.startsWith(prefix)))
  const patch: Record<string, unknown> = {}
  for (const key of ['remindMinutes', 'maxCalls', 'maxRounds', 'totalSeconds', 'recognitionEnabled', 'knowledgeRef'])
    if (touched(key)) patch[key] = form[key]
  if (touched('windowsMinutes')) patch.windowsMinutes = split(String(form.windowsMinutes)).map(Number)
  if (touched('timeZone', 'holidays', 'pause', 'slot.', 'first.', 'resolve.')) patch.calendar = {
    timeZone: form.timeZone, pauseOnWaiting: form.pause, holidays: split(String(form.holidays)),
    weeklySlots: Object.keys(days).flatMap(day => split(String(form['slot.' + day])).map(slot => day + ' ' + slot)),
    targets: priorities.map(priority => ({
      priority, firstMinutes: form['first.' + priority], resolveMinutes: form['resolve.' + priority] })),
  }
  if (touched('destination.')) patch.destinationRefs = picked(form, 'destination.').map(key => key.slice(12))
  if (touched('retention.')) patch.retentionDays =
    Object.fromEntries(picked(form, 'retention.').map(key => [key.slice(10), form[key]]))
  return patch
}

const clock = '([01]\\d|2[0-3]):[0-5]\\d'
const slot = new RegExp('^' + clock + '-(' + clock + '|24:00)$')
function realDate(value: string) {
  const at = new Date(value + 'T00:00:00Z')
  return /^\d{4}-\d\d-\d\d$/.test(value) && !isNaN(+at) && at.toISOString().startsWith(value)
}

/** The reason an input cannot be saved, by input. */
export function problems(form: Form): Record<string, string> {
  const found: Record<string, string> = {}
  try {
    new Intl.DateTimeFormat('zh-TW', { timeZone: String(form.timeZone) })
  } catch {
    found.timeZone = '找不到這個時區。請填寫 Asia/Taipei 這類名稱。'
  }
  let open = false
  for (const day of Object.keys(days) as Day[]) {
    const slots = split(String(form['slot.' + day])).sort()
    open ||= slots.length > 0
    if (slots.some((value, i) => !slot.test(value) || value.slice(0, 5) >= value.slice(6) || i > 0 && value.slice(0, 5) < slots[i - 1]!.slice(6)))
      found['slot.' + day] = '請填寫 09:00-18:00 這類時段，結束須晚於開始，且時段不可重疊。'
  }
  if (!open) found['slot.Mon'] ??= '至少要有一段工作時間。'
  const wrong = split(String(form.holidays)).find(value => !realDate(value))
  if (wrong) found.holidays = '「' + wrong + '」不是有效日期。請填寫 2027-01-01 這類格式。'
  const windows = split(String(form.windowsMinutes)).map(Number)
  if (!windows.length || windows.length > 8 || windows.some((n, i) => !Number.isInteger(n) || n < 1 || n > 1440 || i > 0 && n <= windows[i - 1]!))
    found.windowsMinutes = '請填寫 1 到 8 個由小到大的分鐘數，每個不超過 1440。'
  return found
}

/** Categories whose data is deleted sooner than before, including those never deleted until now. */
export function shortened(form: Form, base: Form) {
  return (Object.keys(categories) as Category[]).flatMap(key => {
    const from = base['retention.' + key], to = form['retention.' + key]
    return typeof to === 'number' && (typeof from !== 'number' || to < from)
      ? [{ key, from: typeof from === 'number' ? from + ' 天' : '未設定', to: to + ' 天' }] : []
  })
}
