import { count, t } from './i18n'

export const buckets = { get day() { return t('metrics.day') }, get week() { return t('metrics.week') }, get month() { return t('metrics.month') } }
export type Bucket = keyof typeof buckets
export interface Metric {
  bucket: string; measure: 'first_reply' | 'resolution'
  cases: number; incidents: number; eligible: number; onTime: number
  handlingMinutes?: number; reopened?: number; resolved?: number
}
export interface MetricPage { paging?: { correct:number; wrong:number; undecided:number; unsent:number; p90Seconds:number|null }; items: Metric[]; nextCursor?: string; from: string; to: string; timeZone: string }
export const punctuality = { get on_time() { return t('metrics.onTime') }, get late() { return t('metrics.late') }, get not_due() { return t('metrics.notDue') } }
export interface MetricCase {
  caseId: string; number: string; bucket: string; systemId?: string; teamId: string; receivedAt: string
  incidentIds: string[]; reopened: number; handlingMinutes?: number
  firstReply: keyof typeof punctuality; resolution: keyof typeof punctuality
}
export interface Span { cases: number; incidents: number; first: Rate; resolution: Rate; minutes: number; resolved: number; reopened: number }
interface Rate { onTime: number; eligible: number; pending: number }

const empty = (): Span => ({ cases: 0, incidents: 0, first: { onTime: 0, eligible: 0, pending: 0 },
  resolution: { onTime: 0, eligible: 0, pending: 0 }, minutes: 0, resolved: 0, reopened: 0 })

export function byBucket(rows: Metric[]) {
  const spans = new Map<string, Span>()
  for (const row of rows) {
    const span = spans.get(row.bucket) ?? empty()
    spans.set(row.bucket, span)
    const rate = { onTime: row.onTime, eligible: row.eligible, pending: row.cases - row.eligible }
    if (row.measure === 'first_reply') Object.assign(span, { cases: row.cases, incidents: row.incidents, first: rate })
    else Object.assign(span, { resolution: rate, minutes: row.handlingMinutes ?? 0, resolved: row.resolved ?? 0, reopened: row.reopened ?? 0 })
  }
  return spans
}

/** Incidents are left out, because one that spans two buckets is counted in both. */
export function total(spans: Iterable<Span>) {
  const all = empty()
  for (const span of spans) {
    for (const key of ['cases', 'minutes', 'resolved', 'reopened'] as const) all[key] += span[key]
    for (const key of ['first', 'resolution'] as const)
      for (const part of ['onTime', 'eligible', 'pending'] as const) all[key][part] += span[key][part]
  }
  return all
}

export const percent = ({ onTime, eligible }: Rate) => eligible ? onTime / eligible * 100 : undefined
// Rounded down, so that 100% always means every case.
export const shownPercent = (value: number) => Math.floor(value * 10 + 1e-9) / 10 + '%'
export const average = ({ minutes, resolved }: Span) => resolved ? minutes / resolved : undefined
export function duration(minutes: number) {
  const n = Math.round(minutes)
  return n < 60 ? t('time.minutes', { n }) : t('metrics.hours', { n: count(Math.floor(n / 60)), rest: (n % 60 ? t('time.andMinutes', { n: n % 60 }) : '') })
}

// Bucket keys are plain dates, so they are stepped in UTC.
const date = (at: Date) => at.toISOString().slice(0, 10)
export function after(key: string, bucket: Bucket) {
  const at = new Date(key + 'T00:00:00Z')
  if (bucket === 'month') at.setUTCMonth(at.getUTCMonth() + 1)
  else at.setUTCDate(at.getUTCDate() + (bucket === 'week' ? 7 : 1))
  return date(at)
}
function start(at: Date, bucket: Bucket, timeZone: string) {
  // Swedish writes dates the way bucket keys do.
  const day = new Date(new Intl.DateTimeFormat('sv-SE', { timeZone }).format(at) + 'T00:00:00Z')
  if (bucket === 'week') day.setUTCDate(day.getUTCDate() - (day.getUTCDay() + 6) % 7)
  if (bucket === 'month') day.setUTCDate(1)
  return date(day)
}

/** Every bucket of the range. The server omits those without cases. */
export function axis(keys: string[], bucket: Bucket, from: Date, to: Date, timeZone: string) {
  const last = [start(new Date(+to - 1), bucket, timeZone), ...keys].sort().at(-1)!
  const all = [[start(from, bucket, timeZone), ...keys].sort()[0]!]
  while (all.at(-1)! < last) all.push(after(all.at(-1)!, bucket))
  return all
}
export function label(key: string, bucket: Bucket) {
  const [year, month, day] = key.split('-').map(Number)
  return bucket === 'month' ? year + '/' + month : month + '/' + day + (bucket === 'week' ? t('metrics.weekFrom') : '')
}
