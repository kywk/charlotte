import { t, useMessage } from './i18n'
import { onScopeDispose, shallowRef } from 'vue'
import { explain, json, refusal } from './api'
import type { Page } from './desk'
import { useSession } from './session'

// A list read page by page. More pages keep the filters of the first one, and
// a new search replaces a read that has not finished.
export function useFeed<T>(path: string) {
  const session = useSession()
  const rows = shallowRef<T[]>()
  const cursor = shallowRef('')
  const busy = shallowRef(false)
  const error = useMessage()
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
      const denied = refusal(cause) === 'denied'
      if (denied) rows.value = undefined
      error.value = () => explain(cause, {
        denied: t('feed.denied'),
        invalid: t('feed.invalid'),
        other: t('feed.other'),
      })
      if (denied) await session.verify()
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
