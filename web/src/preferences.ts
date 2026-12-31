import { t, useMessage } from './i18n'
import { defineStore } from 'pinia'
import { shallowRef } from 'vue'
import { json, refusal, request } from './api'
import { emptyFilters } from './desk'
import { useSession } from './session'

// Mirrors the server's list. Number and summary share one cell and cannot be hidden.
export const columns = {
  get number() { return t('column.number') }, get summary() { return t('column.summary') }, get priority() { return t('common.priority') }, get owner() { return t('common.assignee') }, get status() { return t('common.status') }, get progress() { return t('common.progress') }, get due() { return t('cases.deadline') },
}
export type Column = keyof typeof columns
export const fixedColumns: Column[] = ['number', 'summary']
export interface View { name: string; default: boolean; filters: Record<string, string> }
// The interface requires `theme` but the theme belongs to the browser (theme.ts), so the stored value is sent back as read.
export interface Settings { theme: string; columns: Column[]; views: View[] }
type Saved = Settings & { version: number }
type Filters = ReturnType<typeof emptyFilters>

const local = (value: string) => {
  const at = new Date(value)
  return new Date(at.getTime() - at.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
}
/** Free-text search may hold a case number or trace code, so a view never carries it. */
export function viewFilters(filters: Filters) {
  return Object.fromEntries(Object.entries(filters).filter(([key, value]) => key !== 'q' && value)
    .map(([key, value]) => [key, key === 'from' || key === 'to' ? new Date(value).toISOString() : value]))
}
export function formFilters(view: View): Filters {
  const filters = { ...emptyFilters(), ...view.filters }
  return { ...filters, from: filters.from && local(filters.from), to: filters.to && local(filters.to) }
}

export const usePreferences = defineStore('preferences', () => {
  const session = useSession()
  // Undefined until this session's preferences have been read.
  const data = shallowRef<Saved>()
  const error = useMessage()
  const busy = shallowRef(false)
  // The change that was not saved, so that it can be applied again.
  const pending = shallowRef<(current: Settings) => Settings>()
  let controller = new AbortController()
  let attempt: { signature: string; key: string } | undefined
  let ready = Promise.resolve()
  // Changes are saved one at a time, each on top of the one before.
  let queue: Promise<unknown> = Promise.resolve()

  async function read(signal: AbortSignal) {
    const saved = await json<Saved>('/me/preferences', { signal })
    if (signal.aborted) return
    data.value = saved
  }

  function load() {
    const { signal } = controller
    error.value = ''
    ready = read(signal).catch(() => {
      if (!signal.aborted) error.value = () => t('prefs.error.read')
    })
    return ready
  }

  /** Nothing of the previous identity survives. */
  function reset() {
    controller.abort()
    controller = new AbortController()
    data.value = pending.value = attempt = undefined
    error.value = ''
    busy.value = false
    ready = queue = Promise.resolve()
  }

  function update(change: (current: Settings) => Settings) {
    const { signal } = controller
    const turn = Promise.all([ready, queue]).then(() => signal.aborted ? false : send(change, signal))
    queue = turn
    return turn
  }

  async function send(change: (current: Settings) => Settings, signal: AbortSignal) {
    const saved = data.value
    if (!saved) return false
    busy.value = true
    error.value = ''
    pending.value = change
    try {
      const { version, ...settings } = saved
      const body = JSON.stringify(change(settings))
      const signature = version + body
      // The same content keeps its key, so a lost answer is not a conflict with itself.
      if (attempt?.signature !== signature) attempt = { signature, key: crypto.randomUUID() }
      const response = await request('/me/preferences', {
        method: 'PUT', signal, body, headers: { 'Idempotency-Key': attempt.key, 'If-Match': '"' + version + '"' },
      })
      const next: Saved = await response.json()
      if (signal.aborted) return false
      data.value = next
      pending.value = attempt = undefined
      return true
    } catch (cause) {
      if (signal.aborted) return false
      const kind = refusal(cause)
      if (kind === 'stale') {
        attempt = undefined
        await read(signal).catch(() => {})
        error.value = () => t('prefs.error.stale')
      } else if (kind === 'invalid') {
        pending.value = undefined
        error.value = () => t('prefs.error.invalid')
      } else if (kind === 'denied') {
        error.value = () => t('prefs.error.denied')
        await session.verify()
      } else {
        error.value = () => t('prefs.error.other')
      }
      return false
    } finally {
      if (!signal.aborted) busy.value = false
    }
  }

  async function retry() {
    const change = pending.value
    if (!data.value) await load()
    if (change) await update(change)
  }

  return { data, error, busy, load, reset, update, retry, ready: () => ready }
})
