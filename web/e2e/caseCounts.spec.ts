import { expect, test } from '@playwright/test'
import './locales'
import { effectScope } from 'vue'
import { useCaseCounts } from '../src/caseCounts'

test('各分類共用相同查詢範圍，過期或離頁後的回應不能覆蓋新數量', async () => {
  const scope = effectScope()
  const { count, counts, uncounted } = scope.run(useCaseCounts)!
  const original = globalThis.fetch
  const requests: { url: string; signal?: AbortSignal | null; finish: (response: Response) => void }[] = []
  globalThis.fetch = (url, init) => new Promise<Response>(finish => {
    requests.push({ url: String(url), signal: init?.signal, finish })
  })
  try {
    const query = new URLSearchParams('teamId=a&view=urgent')
    const first = count(query)
    expect(query.get('view')).toBe('urgent')
    expect(requests[0].url).toBe('/api/v1/cases/summary?teamId=a')
    requests[0].finish(Response.json({ all: 8 }))
    await first
    const refresh = count(query)
    expect(counts.value?.all).toBe(8)
    query.set('teamId', 'b')
    const next = count(query)
    expect(counts.value).toBeUndefined()
    expect(requests[1].signal?.aborted).toBe(true)
    requests[2].finish(Response.json({ all: 2 }))
    await next
    requests[1].finish(Response.json({}, { status: 503 }))
    await refresh
    expect(uncounted.value).toBe(false)
    expect(counts.value?.all).toBe(2)
    const pending = count(query)
    scope.stop()
    expect(requests[3].signal?.aborted).toBe(true)
    requests[3].finish(Response.json({ all: 9 }))
    await pending
    expect(counts.value?.all).toBe(2)
  } finally {
    scope.stop()
    globalThis.fetch = original
  }
})
