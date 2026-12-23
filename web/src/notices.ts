import { defineStore } from 'pinia'
import { shallowRef } from 'vue'
import { json } from './api'
import { write, type Page } from './desk'
import type { Notice } from './ops'

export const useNotices = defineStore('notices', () => {
  // Undefined until the first read of this session succeeds.
  const unread = shallowRef<number>()
  // The count covers the newest 200 notices.
  const older = shallowRef(false)
  const newest = shallowRef('')
  let reading: AbortController | undefined

  async function refresh() {
    reading?.abort()
    const { signal } = reading = new AbortController()
    try {
      const page = await json<Page<Notice>>('/notifications?limit=200', { signal })
      if (signal.aborted) return
      unread.value = page.items.filter(item => !item.read).length
      older.value = !!page.nextCursor
      newest.value = page.items[0]?.id ?? ''
    } catch {
      // Keep the last count. The session check reports a lost connection or sign-in.
    }
  }

  function reset() {
    reading?.abort()
    unread.value = undefined
    older.value = false
    newest.value = ''
  }

  // Not tied to a page, because opening the case leaves the list.
  async function mark(id: string) {
    const notice = await write<Notice>('/notifications/' + encodeURIComponent(id) + '/read', {}, AbortSignal.timeout(15000))
    void refresh()
    return notice
  }

  return { unread, older, newest, refresh, reset, mark }
})
