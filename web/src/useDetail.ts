import { t, useMessage } from './i18n'
import { computed, shallowRef, watch } from 'vue'
import { explain, HttpError, json, refusal } from './api'
import { useSession } from './session'
import { keepFocus } from './focus'

export function useDetail<T>(key: () => string, load: (signal: AbortSignal) => Promise<T>, reset: (refused?: boolean) => void,
  messages: Record<string, string> = {}) {
  const session = useSession()
  const data = shallowRef<T>()
  const busy = shallowRef(false)
  const error = useMessage()
  const notice = useMessage()
  const savedMessage = computed(() => t('detail.saved'))
  watch(notice, (message, _, cleanup) => {
    if (message !== savedMessage.value) return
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
      const known = () => cause instanceof HttpError ? messages[cause.code] ?? messages[cause.status] : undefined
      const kind = refusal(cause)
      // A refusal with its own message leaves the resource readable.
      if (!known() && (kind === 'denied' || kind === 'missing')) {
        clear(true)
        error.value = () => t('detail.gone')
        if (kind === 'denied') await session.verify()
      } else {
        error.value = () => known() ?? explain(cause, {
          conflict: t('detail.conflict'),
          invalid: t('detail.invalid'),
          other: t('detail.other'),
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
        notice.value = () => savedMessage.value
      } catch (cause) {
        if (signal.aborted || !(cause instanceof HttpError) || cause.status !== 412) throw cause
        keys.delete(signature)
        notice.value = () => t('detail.stale')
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
