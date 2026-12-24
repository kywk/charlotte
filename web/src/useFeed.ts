import { onScopeDispose, shallowRef } from 'vue'
import { HttpError, json, outage } from './api'
import type { Page } from './desk'
import { useSession } from './session'

// A list read page by page. More pages keep the filters of the first one, and
// a new search replaces a read that has not finished.
export function useFeed<T>(path: string) {
  const session = useSession()
  const rows = shallowRef<T[]>()
  const cursor = shallowRef('')
  const busy = shallowRef(false)
  const error = shallowRef('')
  let controller = new AbortController()
  let applied: Record<string, string> = {}
  onScopeDispose(() => controller.abort())

  async function read(more: boolean) {
    controller.abort()
    const { signal } = controller = new AbortController()
    busy.value = true
    error.value = ''
    try {
      const query = new URLSearchParams({ ...applied, ...(more && { cursor: cursor.value }) })
      const page = await json<Page<T>>(path + '?' + query, { signal })
      if (signal.aborted) return
      rows.value = more ? [...rows.value ?? [], ...page.items] : page.items
      cursor.value = page.nextCursor ?? ''
    } catch (cause) {
      if (signal.aborted) return
      const status = cause instanceof HttpError ? cause.status : 0
      if (status === 401 || status === 403) {
        rows.value = undefined
        error.value = '無權讀取資料，請確認目前權限。'
        await session.verify()
      } else {
        error.value = status === 400 ? '無法套用查詢條件，請確認後重新查詢。' : outage(cause) + '暫時無法讀取，請稍後重試。'
      }
    } finally {
      if (!signal.aborted) busy.value = false
    }
  }

  function search(filters: Record<string, string> = {}) {
    applied = Object.fromEntries(Object.entries(filters).filter(([, value]) => value))
    cursor.value = ''
    return read(false)
  }

  return { rows, cursor, busy, error, search, more: () => read(true) }
}
