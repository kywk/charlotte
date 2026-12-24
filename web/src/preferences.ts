import { defineStore } from 'pinia'
import { shallowRef } from 'vue'
import { HttpError, json, request } from './api'
import { emptyFilters } from './desk'
import { useSession } from './session'

export const themes = { system: '跟隨系統', light: '淺色', dark: '深色' }
export type Theme = keyof typeof themes
// Mirrors the server's list. Number and summary share one cell and cannot be hidden.
export const columns = {
  number: '案號', summary: '摘要', priority: '優先級', owner: '承辦', status: '案件處理', progress: '自動調查', due: '期限',
}
export type Column = keyof typeof columns
export const fixedColumns: Column[] = ['number', 'summary']
export interface View { name: string; default: boolean; filters: Record<string, string> }
export interface Settings { theme: Theme; columns: Column[]; views: View[] }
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
  const theme = shallowRef<Theme>('system')
  const error = shallowRef('')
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
    if (!pending.value) theme.value = saved.theme
  }

  function load() {
    const { signal } = controller
    error.value = ''
    ready = read(signal).catch(() => {
      if (!signal.aborted) error.value = '無法讀取個人偏好，目前使用預設值，案件處理不受影響。'
    })
    return ready
  }

  /** Nothing of the previous identity survives. */
  function reset() {
    controller.abort()
    controller = new AbortController()
    data.value = pending.value = attempt = undefined
    theme.value = 'system'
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
      theme.value = next.theme
      pending.value = attempt = undefined
      return true
    } catch (cause) {
      if (signal.aborted) return false
      const status = cause instanceof HttpError ? cause.status : 0
      if (status === 412) {
        attempt = undefined
        await read(signal).catch(() => {})
        error.value = '偏好已在其他地方更新，已載入最新內容。按「重試」套用剛才的變更。'
      } else if (status === 422 || status === 400) {
        pending.value = undefined
        error.value = '偏好內容不符合規定，請檢查名稱與篩選。名稱 1 至 50 字且不可重複，最多 20 組。'
      } else if (status === 401 || status === 403) {
        error.value = '登入或權限已變更，偏好未儲存。'
        await session.verify()
      } else {
        error.value = '偏好未能儲存，請檢查連線後重試。'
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

  function setTheme(next: Theme) {
    theme.value = next
    const change = (current: Settings) => ({ ...current, theme: next })
    // Holds the choice even while the first read is unfinished or has failed.
    pending.value = change
    void update(change)
  }

  return { data, theme, error, busy, load, reset, update, retry, setTheme, ready: () => ready }
})
