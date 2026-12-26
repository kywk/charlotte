import { onScopeDispose, shallowRef } from 'vue'
import { json } from './api'

export function useCaseCounts() {
  const counts = shallowRef<Record<string, number>>()
  const uncounted = shallowRef(false)
  let lastCountQuery = ''
  let counting: AbortController | undefined
  onScopeDispose(() => counting?.abort())

  /** The numbers follow the filters. The list does not wait for them. */
  async function count(applied: URLSearchParams) {
    counting?.abort()
    counting = new AbortController()
    const { signal } = counting
    const params = new URLSearchParams(applied)
    params.delete('view')
    const query = params.toString()
    if (query !== lastCountQuery) {
      counts.value = undefined
      uncounted.value = false
      lastCountQuery = query
    }
    try {
      const next = await json<Record<string, number>>('/cases/summary?' + query, { signal })
      if (signal.aborted) return
      counts.value = next
      uncounted.value = false
    } catch {
      if (signal.aborted) return
      counts.value = undefined
      uncounted.value = true
    }
  }

  return { counts, uncounted, count }
}
