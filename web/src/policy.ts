import { t } from './i18n'
import { roles } from './api'
import { statuses } from './detail'
import { categories, type Category } from './ops'

export const days = { get Mon() { return t('day.Mon') }, get Tue() { return t('day.Tue') }, get Wed() { return t('day.Wed') }, get Thu() { return t('day.Thu') }, get Fri() { return t('day.Fri') }, get Sat() { return t('day.Sat') }, get Sun() { return t('day.Sun') } }
type Day = keyof typeof days
const priorities = ['P1', 'P2', 'P3', 'P4'] as const
type Priority = typeof priorities[number]

type Status = keyof typeof statuses
type Role = keyof typeof roles
interface Rule { from: Status; to: Status; roles: Role[]; reasonRequired?: boolean }
interface Settings {
  transitions: Rule[]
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

// Every move that some action of a case makes. A saved rule for another pair is kept and shown too.
const moves = ['new>queued', 'new>working', 'new>waiting', 'queued>working', 'working>queued', 'working>waiting',
  'working>pending_reply', 'working>resolved', 'waiting>working', 'pending_reply>working', 'pending_reply>resolved',
  'resolved>closed', 'closed>working']
export const moveName = (move: string) => move.split('>').map(status => statuses[status as Status]).join(' → ')
export const movesOf = (form: Form) => Object.keys(form).filter(key => key.startsWith('reason.')).map(key => key.slice(7))

const names: Record<string, string> = {
  get timeZone() { return t('clue.timeZone') }, get holidays() { return t('policy.holidays') }, get pause() { return t('policy.pause') }, get remindMinutes() { return t('policy.remind') },
  get windowsMinutes() { return t('policy.windows') }, get maxCalls() { return t('policy.maxCalls') }, get maxRounds() { return t('policy.maxRounds') }, get totalSeconds() { return t('policy.totalSeconds') },
  get recognitionEnabled() { return t('policy.recognition') }, get knowledgeRef() { return t('policy.knowledgeRef') },
}
export const nameOf = (key: string) => names[key] ?? partOf(key) ?? t('policy.destination', { id: key.slice('destination.'.length) })

function partOf(key: string) {
  const [kind, move, role] = key.split('.')
  if (kind === 'slot') return t('policy.slot', { day: days[move as Day] })
  if (kind === 'first') return t('policy.first', { p: move })
  if (kind === 'resolve') return t('policy.resolve', { p: move })
  if (kind === 'retention') return t('policy.retention', { name: categories[move as Category].name })
  if (kind === 'reason') return t('policy.needsReason', { move: moveName(move!) })
  if (kind === 'role') return moveName(move!) + ' ' + roles[role as Role]
}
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
  // Without a rule every role may make the move.
  for (const move of new Set([...moves, ...s.transitions.map(rule => rule.from + '>' + rule.to)])) {
    const rule = s.transitions.find(item => item.from + '>' + item.to === move)
    form['reason.' + move] = !!rule?.reasonRequired
    for (const role of Object.keys(roles) as Role[]) form['role.' + move + '.' + role] = rule?.roles.includes(role) ?? true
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

/** Only the settings that contain a changed input. Calendar, rules, destinations and periods are replaced as a whole. */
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
  if (touched('role.', 'reason.')) patch.transitions = movesOf(form).flatMap(move => {
    const [from, to] = move.split('>')
    const allowed = Object.keys(roles).filter(role => form['role.' + move + '.' + role])
    const reasonRequired = !!form['reason.' + move]
    return reasonRequired || allowed.length < Object.keys(roles).length ? [{ from, to, roles: allowed, reasonRequired }] : []
  })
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
    new Intl.DateTimeFormat(undefined, { timeZone: String(form.timeZone) })
  } catch {
    found.timeZone = t('policy.error.zone')
  }
  let open = false
  for (const day of Object.keys(days) as Day[]) {
    const slots = split(String(form['slot.' + day])).sort()
    open ||= slots.length > 0
    if (slots.some((value, i) => !slot.test(value) || value.slice(0, 5) >= value.slice(6) || i > 0 && value.slice(0, 5) < slots[i - 1]!.slice(6)))
      found['slot.' + day] = t('policy.error.slot')
  }
  if (!open) found['slot.Mon'] ??= t('policy.error.noSlot')
  const wrong = split(String(form.holidays)).find(value => !realDate(value))
  if (wrong) found.holidays = t('policy.error.date', { value: wrong })
  const windows = split(String(form.windowsMinutes)).map(Number)
  if (!windows.length || windows.length > 8 || windows.some((n, i) => !Number.isInteger(n) || n < 1 || n > 1440 || i > 0 && n <= windows[i - 1]!))
    found.windowsMinutes = t('policy.error.windows')
  return found
}

/** Categories whose data is deleted sooner than before, including those never deleted until now. */
export function shortened(form: Form, base: Form) {
  return (Object.keys(categories) as Category[]).flatMap(key => {
    const from = base['retention.' + key], to = form['retention.' + key]
    return typeof to === 'number' && (typeof from !== 'number' || to < from)
      ? [{ key, from: typeof from === 'number' ? t('policy.days', { count: from }) : t('common.unset'), to: t('policy.days', { count: to }) }] : []
  })
}
