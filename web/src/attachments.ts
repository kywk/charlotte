import { said, t } from './i18n'
import { explain, HttpError } from './api'
import type { Clues } from './desk'

// docs/architecture/openapi.yaml — attachments, jobs
export interface Attachment {
  id: string
  name: string
  nameCode?: string
  mediaType: string
  bytes: number
  state: keyof typeof attachmentStates
  removable?: boolean
}
export const fileName = (item: Attachment) => said(item.name, item.nameCode)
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
  get scanning() { return t('files.state.scanning') }, get available() { return t('files.state.available') }, get blocked() { return t('files.state.blocked') }, get expired() { return t('files.state.expired') },
}
export const mediaTypes: Record<string, string> = {
  get 'image/png'() { return t('files.type.png') }, get 'image/jpeg'() { return t('files.type.jpeg') }, 'application/pdf': 'PDF', get 'text/plain'() { return t('files.type.text') },
}
export const methods = { get ocr() { return t('files.method.ocr') }, get multimodal() { return t('files.method.multimodal') } }

const problems: Record<string, string> = {
  get too_large() { return t('files.error.tooLarge') },
  get unsupported_media() { return t('files.error.type') },
  get invalid_upload() { return t('files.error.unreadable') },
  get attachment_limit() { return t('files.error.limit') },
  get attachments_unavailable() { return t('files.error.service') },
  get case_closed() { return t('files.error.closed') },
  get not_ready() { return t('files.error.scanning') },
  get blocked() { return t('files.error.blocked') },
  get expired() { return t('files.error.expired') },
  get recognition_disabled() { return t('files.error.disabled') },
  get provider_required() { return t('files.error.provider') },
  get provider_not_authorized() { return t('files.error.method') },
  get external_not_allowed() { return t('files.error.external') },
}

const outcomes: Record<string, string> = {
  get timeout() { return t('files.outcome.timeout') },
  get connection_lost() { return t('files.outcome.lost') },
  get provider_error() { return t('files.outcome.provider') },
  get worker_interrupted() { return t('files.outcome.interrupted') },
  get unreachable() { return t('files.outcome.unreachable') },
  get rejected() { return t('files.outcome.rejected') },
  get invalid_response() { return t('files.outcome.response') },
  get content_changed() { return t('files.outcome.changed') },
  get no_text() { return t('files.outcome.noText') },
  get text_too_long() { return t('files.outcome.long') },
  get stale() { return t('files.outcome.stale') },
}

export function problem(cause: unknown) {
  return (cause instanceof HttpError ? problems[cause.code] : undefined) ?? explain(cause, {
    denied: t('error.denied'),
    missing: t('files.error.missing'),
    other: t('files.error.other'),
  })
}

export function outcome(ticket: Ticket) {
  return t('files.outcome.manual', { reason: (outcomes[ticket.reason ?? ''] ?? t('files.outcome.other')) })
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
