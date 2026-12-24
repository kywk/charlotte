import { HttpError, outage } from './api'
import type { Clues } from './desk'

// docs/architecture/openapi.yaml — attachments, jobs
export interface Attachment {
  id: string
  name: string
  mediaType: string
  bytes: number
  state: keyof typeof attachmentStates
  removable?: boolean
}
export interface Ticket {
  id: string
  state: 'pending' | 'running' | 'completed' | 'failed' | 'cancelled' | 'unknown'
  reason?: string
  clues?: Clues
  method?: keyof typeof methods
  createdAt?: string
}

export interface Provider {
  id: string
  method: keyof typeof methods
  external: boolean
}

export const maxBytes = 10 << 20
export const accepted = '.png,.jpg,.jpeg,.pdf,.txt,.log,image/png,image/jpeg,application/pdf,text/plain'
export const attachmentStates = {
  scanning: '掃描中', available: '可使用', blocked: '已封鎖', expired: '已過保存期限',
}
export const mediaTypes: Record<string, string> = {
  'image/png': 'PNG 圖片', 'image/jpeg': 'JPEG 圖片', 'application/pdf': 'PDF', 'text/plain': '文字',
}
export const methods = { ocr: 'OCR 文字辨識', multimodal: '多模態模型' }

const problems: Record<string, string> = {
  too_large: '檔案超過 10 MB，請縮小後再上傳。',
  unsupported_media: '只接受 PNG、JPEG、PDF 與 UTF-8 文字檔。',
  invalid_upload: '無法讀取這個檔案，請重新選擇。',
  attachment_limit: '附件已達 20 個上限。',
  attachments_unavailable: '附件服務暫時無法使用。可先用文字受理，稍後再試。',
  case_closed: '案件已結案，無法再變更附件。',
  not_ready: '檔案仍在掃描，完成後才能使用。',
  blocked: '檔案未通過掃描，已封鎖。',
  expired: '檔案已過保存期限，無法使用。',
  recognition_disabled: '尚未啟用附件辨識。請改用人工輸入。',
  provider_required: '請先選擇辨識服務。沒有服務可選時，請換一種方式，或改用人工輸入。',
  provider_not_authorized: '這種辨識方式尚未核准。請換一種方式，或改用人工輸入。',
  external_not_allowed: '這項服務在外部。勾選同意後才能送出，或改用人工輸入。',
}

const outcomes: Record<string, string> = {
  timeout: '辨識逾時，無法確認對方是否收到，系統不會自動重送。',
  connection_lost: '連線中斷，無法確認對方是否收到，系統不會自動重送。',
  provider_error: '辨識服務發生錯誤，無法確認結果，系統不會自動重送。',
  worker_interrupted: '辨識中斷，無法確認結果，系統不會自動重送。',
  unreachable: '無法連上辨識服務，檔案未送出。',
  rejected: '辨識服務拒絕了這個檔案。',
  invalid_response: '辨識服務的回覆無法使用。',
  content_changed: '檔案內容與上傳時不符，已停止辨識。',
  no_text: '沒有辨識到文字。',
  text_too_long: '文字超過 8,192 字，無法整理成線索。',
  stale: '權限、核准或附件狀態已變更，辨識已取消。',
}

export function problem(cause: unknown) {
  const { status, code } = cause instanceof HttpError ? cause : { status: 0, code: '' }
  return problems[code] ?? ([401, 403].includes(status) ? '權限不足，請確認登入身分。'
    : status === 404 ? '附件不存在或已無權存取。'
    : outage(cause) + '無法確認結果，請重試。')
}

export function outcome(ticket: Ticket) {
  return (outcomes[ticket.reason ?? ''] ?? '辨識未完成。') + '請改用人工輸入，表單可照常受理。'
}

export function size(bytes: number) {
  return bytes < 1024 ? bytes + ' B' : bytes < 1 << 20 ? Math.ceil(bytes / 1024) + ' KB' : (bytes / (1 << 20)).toFixed(1) + ' MB'
}

// Runs step with growing pauses until it returns true or the signal aborts.
export async function poll(signal: AbortSignal, step: () => Promise<boolean>) {
  for (let delay = 1000; ; delay = Math.min(delay * 1.5, 8000)) {
    await new Promise<void>((resolve, reject) => {
      const stop = () => { clearTimeout(timer); reject(signal.reason) }
      const timer = setTimeout(() => { signal.removeEventListener('abort', stop); resolve() }, delay)
      if (signal.aborted) stop()
      else signal.addEventListener('abort', stop, { once: true })
    })
    if (await step()) return
  }
}
