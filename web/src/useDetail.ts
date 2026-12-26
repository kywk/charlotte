import { shallowRef, watch } from 'vue'
import { explain, HttpError, json, refusal } from './api'
import { useSession } from './session'
import { keepFocus } from './focus'

export function useDetail<T>(key: () => string, load: (signal: AbortSignal) => Promise<T>, reset: (refused?: boolean) => void,
  messages: Record<string, string> = {}) {
  const session = useSession()
  const data = shallowRef<T>()
  const busy = shallowRef(false)
  const error = shallowRef('')
  const notice = shallowRef('')
  const savedMessage = '已儲存。'
  watch(notice, (message, _, cleanup) => {
    if (message !== savedMessage) return
    const timer = window.setTimeout(() => { notice.value = '' }, 3000)
    cleanup(() => clearTimeout(timer))
  }, { flush: 'sync' })
  let controller: AbortController
  let quiet: AbortController | undefined
  const keys = new Map<string, string>()

  function clear(refused?: boolean) {
    data.value = undefined
    keys.clear()
    reset(refused)
  }

  async function execute(task: (signal: AbortSignal) => Promise<void>) {
    if (busy.value) return
    // What this reads is newer than a background read that has not finished.
    quiet?.abort()
    const { signal } = controller
    const refocus = keepFocus()
    busy.value = true
    error.value = notice.value = ''
    try {
      await task(signal)
    } catch (cause) {
      if (signal.aborted) return
      const known = cause instanceof HttpError ? messages[cause.code] ?? messages[cause.status] : undefined
      const kind = refusal(cause)
      // A refusal with its own message leaves the resource readable.
      if (!known && (kind === 'denied' || kind === 'missing')) {
        clear(true)
        error.value = '資料不存在或已無權存取。'
        if (kind === 'denied') await session.verify()
      } else {
        error.value = known ?? explain(cause, {
          conflict: '目前狀態不允許此操作，請重新載入確認。',
          invalid: '請確認欄位內容與操作條件。',
          other: '無法確認最新狀態，請重新載入或以相同內容重試。',
        })
      }
    } finally {
      if (!signal.aborted) {
        busy.value = false
        void refocus()
      }
    }
  }

  async function read(signal: AbortSignal) {
    const result = await load(signal)
    if (!signal.aborted) data.value = result
  }

  function reload() { return execute(read) }

  /** A background read. Controls stay usable, and only a failure is shown. */
  async function refresh() {
    if (busy.value || !data.value) return
    quiet?.abort()
    quiet = new AbortController()
    const signal = AbortSignal.any([controller.signal, quiet.signal])
    try {
      await read(signal)
    } catch {
      if (!signal.aborted) await reload()
    }
  }

  function save(path: string, payload: unknown, version: number | undefined, done: (result: unknown) => void, method = 'POST') {
    return execute(async signal => {
      const body = JSON.stringify(payload)
      const signature = JSON.stringify([method, path, version, body])
      const id = keys.get(signature) ?? crypto.randomUUID()
      keys.set(signature, id)
      try {
        const result = await json(path, {
          method, signal, body,
          headers: { 'Idempotency-Key': id, ...(version !== undefined && { 'If-Match': '"' + version + '"' }) },
        })
        if (signal.aborted) return
        keys.delete(signature)
        done(result)
        notice.value = savedMessage
      } catch (cause) {
        if (signal.aborted || !(cause instanceof HttpError) || cause.status !== 412) throw cause
        keys.delete(signature)
        notice.value = '版本已變更，未送出內容已保留。請核對最新資料後再送出。'
      }
      try {
        // The page stays in place until the saved version arrives.
        await read(signal)
      } catch (cause) {
        data.value = undefined
        throw cause
      }
    })
  }

  watch(key, (_, __, cleanup) => {
    controller = new AbortController()
    cleanup(() => controller.abort())
    busy.value = false
    clear()
    void reload()
  }, { immediate: true })

  return { data, busy, error, notice, savedMessage, reload, refresh, save }
}
