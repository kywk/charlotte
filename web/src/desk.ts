import { defineStore } from 'pinia'
import { onScopeDispose, shallowRef } from 'vue'
import { HttpError, json } from './api'
import { useSession } from './session'

export const statuses = {
  new: '新受理', queued: '待處理', working: '處理中', waiting: '待補資料',
  pending_reply: '待回覆', resolved: '已解決', closed: '已結案',
}
export const progress = {
  waiting_clues: '等待線索', searching: '搜尋中', awaiting_candidate: '等待確認候選',
  verifying: '查證中', analyzing: '分析中', completed: '分析完成',
  insufficient: '資料不足', failed: '調查失敗',
}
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
export interface Draft { id: string; version: number; input: Intake }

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

export function useOperation() {
  const session = useSession()
  const controller = new AbortController()
  onScopeDispose(() => controller.abort())
  const busy = shallowRef(false)
  const error = shallowRef('')
  async function run(action: (signal: AbortSignal) => Promise<void>) {
    if (busy.value || controller.signal.aborted) return
    busy.value = true
    error.value = ''
    try {
      await action(controller.signal)
    } catch (cause) {
      if (controller.signal.aborted) return
      const status = cause instanceof HttpError ? cause.status : 0
      if (status === 401 || status === 403) {
        error.value = '權限不足，請確認登入身分。'
        await session.verify()
      } else if ([404, 409, 412].includes(status)) {
        error.value = '資料已變更或無法存取，請重新載入確認。'
      } else if ([400, 422].includes(status)) {
        error.value = '請檢查輸入格式及線索是否一致。'
      } else {
        error.value = '無法確認操作結果，請以相同內容重試。'
      }
    } finally {
      busy.value = false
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
    filters: emptyFilters(), team: '', quick: '', lastCase: '', lastNumber: '',
  }),
})
