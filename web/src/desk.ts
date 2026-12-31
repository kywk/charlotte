import { t, useMessage } from './i18n'
import { defineStore } from 'pinia'
import { onScopeDispose, shallowRef } from 'vue'
import { explain, HttpError, json, refusal } from './api'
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
  summaryCode?: string
  priority: string
  status: keyof typeof statuses
  progress: keyof typeof progress
  ownerId?: string
  teamId?: string
  firstReplyDue?: string
  resolutionDue?: string
}
export interface Receipt { record: Summary; nextStep: string; nextStepCode?: string }
export interface BatchResult { caseId: string; status: number; code?: string }
export const clueLabels = {
  get traceId() { return t('clue.traceId') }, get tracePrefix() { return t('clue.tracePrefix') }, get errorCode() { return t('clue.errorCode') },
  get occurredAt() { return t('clue.occurredAt') }, get originalTime() { return t('clue.originalTime') }, get timeZone() { return t('clue.timeZone') },
  get screen() { return t('clue.page') }, get reference() { return t('clue.reference') }, get service() { return t('clue.service') },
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
  const error = useMessage()
  async function run(action: (signal: AbortSignal) => Promise<void>) {
    if (busy.value || controller.signal.aborted) return
    const refocus = keepFocus()
    busy.value = true
    error.value = ''
    try {
      await action(controller.signal)
    } catch (cause) {
      if (controller.signal.aborted) return
      const known = () => cause instanceof HttpError ? messages[cause.code] : undefined
      error.value = () => known() ?? explain(cause, {
        denied: t('error.denied'),
        missing: t('error.changed'), conflict: t('error.changed'), stale: t('error.changed'),
        invalid: t('error.clues'),
        other: t('error.keptInput'),
      })
      if (!known() && refusal(cause) === 'denied') await session.verify()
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
