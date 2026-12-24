import { defineStore } from 'pinia'
import { onScopeDispose, shallowRef } from 'vue'
import { HttpError, json, outage } from './api'
import { useSession } from './session'
import { keepFocus } from './focus'

import { progress, statuses } from './detail'
import type { Attachment } from './attachments'

export { progress, statuses }
export const priorities = ['P1', 'P2', 'P3', 'P4']
export interface Page<T> { items: T[]; nextCursor?: string }
export interface Summary {
  id: string
  number: string
  version: number
  summary: string
  priority: string
  status: keyof typeof statuses
  progress: keyof typeof progress
  ownerId?: string
  teamId?: string
  firstReplyDue?: string
  resolutionDue?: string
}
export interface Receipt { record: Summary; nextStep: string }
export interface BatchResult { caseId: string; status: number; code?: string }
export const clueLabels = {
  traceId: '完整追蹤碼', tracePrefix: '追蹤碼前綴', errorCode: '錯誤碼',
  occurredAt: '事發時間', originalTime: '原始時間', timeZone: '時區',
  screen: '畫面', reference: '參考編號', service: '服務',
}
export type Clues = Partial<Record<keyof typeof clueLabels | 'message', string>>
export interface Intake {
  systemId?: string
  description?: string
  priority?: string
  contact?: string
  externalRef?: string
  attachmentIds?: string[]
  clues?: Clues
}
export interface Draft { id: string; version: number; input: Intake; attachments: Attachment[] }

export function write<T>(path: string, payload: unknown, signal: AbortSignal,
  options: { key?: string; version?: number; method?: string } = {}) {
  return json<T>(path, {
    method: options.method ?? 'POST', signal, body: JSON.stringify(payload),
    headers: {
      'Idempotency-Key': options.key ?? crypto.randomUUID(),
      ...(options.version !== undefined && { 'If-Match': '"' + options.version + '"' }),
    },
  })
}

export function useOperation(messages: Partial<Record<string, string>> = {}) {
  const session = useSession()
  const controller = new AbortController()
  onScopeDispose(() => controller.abort())
  const busy = shallowRef(false)
  const error = shallowRef('')
  async function run(action: (signal: AbortSignal) => Promise<void>) {
    if (busy.value || controller.signal.aborted) return
    const refocus = keepFocus()
    busy.value = true
    error.value = ''
    try {
      await action(controller.signal)
    } catch (cause) {
      if (controller.signal.aborted) return
      const status = cause instanceof HttpError ? cause.status : 0
      const known = cause instanceof HttpError && messages[cause.code]
      if (known) {
        error.value = known
      } else if (status === 401 || status === 403) {
        error.value = '權限不足，請確認登入身分。'
        await session.verify()
      } else if ([404, 409, 412].includes(status)) {
        error.value = '資料已變更或無法存取，請重新載入確認。'
      } else if ([400, 422].includes(status)) {
        error.value = '請檢查輸入格式及線索是否一致。'
      } else {
        error.value = outage(cause) + '無法確認操作結果，輸入內容已保留，請以相同內容重試。'
      }
    } finally {
      busy.value = false
      void refocus()
    }
  }
  return { busy, error, run }
}

export const emptyFilters = () => ({
  q: '', systemId: '', teamId: '', ownerId: '', priority: '', progress: '', caseStatus: '', due: '', from: '', to: '',
})

// Keep only navigation state in memory. The app resets it on any identity or scope change.
export const useDesk = defineStore('desk', {
  state: () => ({
    // What was typed but not sent when a page was left, held for the way back.
    intake: undefined as { form: Intake & { clues: Clues }; draftId?: string } | undefined,
    replies: {} as Record<string, string>,
    filters: emptyFilters(), team: '', quick: '', lastCase: '', lastNumber: '', defaulted: false,
    // Submitting the same words again counts up, so the page searches again.
    search: '', searches: 0,
  }),
})
