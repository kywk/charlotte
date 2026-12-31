import { t, said, type Phrase } from './i18n'
import type { Params } from './i18n/dogstack-i18n.js'
import { HttpError, json } from './api'
import type { Attachment } from './attachments'

export const statuses = {
  get new() { return t('status.new') }, get queued() { return t('status.queued') }, get working() { return t('status.working') }, get waiting() { return t('status.waiting') },
  get pending_reply() { return t('status.pending_reply') }, get resolved() { return t('status.resolved') }, get closed() { return t('status.closed') },
}
export const progress = {
  get waiting_clues() { return t('progress.waiting_clues') }, get searching() { return t('progress.searching') }, get awaiting_candidate() { return t('progress.awaiting_candidate') },
  get verifying() { return t('progress.verifying') }, get analyzing() { return t('progress.analyzing') }, get completed() { return t('progress.completed') }, get insufficient() { return t('progress.insufficient') }, get failed() { return t('progress.failed') },
}
export const providerStates = {
  get pending() { return t('provider.state.pending') }, get unknown() { return t('provider.state.unknown') }, get running() { return t('progress.analyzing') },
  get completed() { return t('provider.state.completed') }, get failed() { return t('provider.state.failed') }, get cancelled() { return t('provider.state.cancelled') },
}
export const actions = {
  get assign() { return t('action.assign') }, get claim() { return t('action.claim') }, get transfer() { return t('action.transfer') }, get start() { return t('action.start') }, get request_clues() { return t('action.request_clues') },
  get submit_result() { return t('action.submit_result') }, get return() { return t('action.return') }, get resolve() { return t('action.resolve') },
  get close() { return t('action.close') }, get reopen() { return t('action.reopen') }, get note() { return t('action.note') }, get reprioritize() { return t('action.reprioritize') },
}
export const fields = {
  get traceId() { return t('clue.traceId') }, get tracePrefix() { return t('clue.tracePrefixHint') }, get errorCode() { return t('clue.errorCode') }, get message() { return t('clue.message') }, get callerAnswer() { return t('clue.callerAnswer') },
  get occurredAt() { return t('clue.occurredAt') }, get originalTime() { return t('clue.originalTime') }, get timeZone() { return t('clue.timeZone') }, get screen() { return t('clue.screen') }, get reference() { return t('clue.reference') }, get service() { return t('clue.service') },
}
export const repairs = { get open() { return t('incident.status.open') }, get investigating() { return t('incident.status.investigating') }, get mitigated() { return t('incident.status.mitigated') }, get fixed() { return t('incident.status.fixed') } }
export type Action = keyof typeof actions
type Status = keyof typeof statuses
type Progress = keyof typeof progress
export type Clues = Partial<Record<keyof typeof fields, string>>
interface Assessment {
  summary: string
  summaryCode?: string
  summaryParams?: Params
  preliminary: boolean
  aiAssisted?: boolean
  possibleSystem?: string
  questions?: string[]
  nextSteps: string[]
  nextStepCodes?: Phrase[]
  suggestedReply?: string
  suggestedReplyCode?: string
}
export interface CaseDetail {
  record: {
    id: string; version: number; number: string; summary: string; summaryCode?: string; priority: string
    status: Status; progress: Progress; receivedAt: string; updatedAt: string
    ownerId?: string; teamId?: string; systemId?: string; runId?: string
    firstReplyDue?: string; resolutionDue?: string
  }
  intake?: { description?: string; contact?: string; clues?: Clues; externalRef?: string; attachmentIds?: string[] }
  events: { at: string; actorId?: string; action: string; reason?: string; note?: string; from?: Status; to?: Status
    reasonCode?: string; noteCode?: string; noteParams?: Params }[]
  nextStep: string
  nextStepCode?: string
  allowedActions: string[]
  incidentIds?: string[]
  attachments: Attachment[]
  assessment?: Assessment
}
export const sourceStates = {
  get complete() { return t('coverage.complete') }, get timeout() { return t('source.state.timeout') }, get unavailable() { return t('source.state.unavailable') },
  get truncated() { return t('source.state.truncated') }, get partial() { return t('source.state.partial') }, get unsupported() { return t('source.state.unsupported') },
}
export interface SourceStatus {
  sourceId: string
  status: keyof typeof sourceStates
  hits: number | null
  elapsedMs?: number
  truncated?: boolean
  from: string
  to: string
}
export interface Coverage {
  phase: 'candidate_search' | 'downstream'
  coverage: 'complete' | 'partial' | 'unknown'
  candidateCount: number
  canAutoSelect: boolean
  sources?: SourceStatus[]
}
export interface Evidence {
  id: string
  kind: 'event' | 'link' | 'location' | 'deployment'
  summary: string
  summaryCode?: string
  summaryParams?: Params
  at?: string
  service?: string
  sourceIds?: string[]
  outcome?: 'ok' | 'error' | 'timeout' | 'unknown'
  origins?: { sourceId: string; index: string; documentId: string; originalTime: string }[]
  relatedIds?: string[]
  basis?: string
  basisCode?: string
  basisParams?: Params
  deployment?: {
    status: 'complete' | 'ambiguous_version' | 'snapshot_not_ready'; commit: string; instance?: string; artifact?: string
    release?: string; startedAt: string; endedAt?: string
  }
  location?: { service: string; commit: string; snapshotRef: string; digest: string; file?: string; line?: number; symbol?: string }
}
/** What the server wrote about a piece of evidence, in the language on screen. */
export const told = (item: Evidence) => said(item.summary, item.summaryCode, item.summaryParams)
export const grounds = (item: Evidence) => said(item.basis ?? '', item.basisCode, item.basisParams)
export interface Fact {
  statement: string
  evidenceIds: string[]
}
export interface Hypothesis {
  cause: string
  suspectedSystem: string
  confidence: '高' | '中' | '低' | '證據不足'
  basis: string
  support: string[]
  against: string[]
  counterpoint?: string
}
export interface Analysis {
  summary: string
  summaryCode?: string
  facts: Fact[]
  hypotheses: Hypothesis[]
  impact?: Fact
  gaps: string[]
  gapCodes?: Phrase[]
  nextSteps: string[]
  nextStepCodes?: Phrase[]
  questions?: string[]
  suggestedReply: string
}
export type CauseVerdict = 'matched' | 'different' | 'uncertain'
export interface Repair {
  canRetest?: boolean
  status: 'not_started' | 'checking' | 'observed_ok' | 'observed_error' | 'inconclusive'
  baselineRunId?: string
  baselineRound?: number
  predictedSystem?: string
  hypothesis?: string
  feedback?: { baselineRunId: string; baselineRound: number; system: string; cause: string; verdict: CauseVerdict }
  systemMatch?: boolean
}
export interface Investigation {
  repair?: Repair
  coverage: Coverage[]
  evidence?: Evidence[]
  gaps?: string[]
  gapCodes?: Phrase[]
  analysis?: Analysis
  providerState?: keyof typeof providerStates
  selectedId?: string
  run: { id: string; caseId: string; revision: number; progress: Progress }
  candidates: { id: string; at: string; offsetSeconds: number; basis?: string[]; basisCodes?: Phrase[] }[]
  assessment?: Assessment
  nextStep: string
  nextStepCode?: string
}
export interface Incident {
  id: string; version: number; title: string; status: keyof typeof repairs; caseIds: string[]
  description?: string; cause?: string; progress?: string; suggestedReply?: string
}

export function resource(base: string, id: string) {
  if (!/^[\w.-]{1,128}$/.test(id) || id === '.' || id === '..') throw new HttpError(400)
  return base + '/' + encodeURIComponent(id)
}

export async function incidentList(path: string, signal: AbortSignal) {
  const items: Incident[] = []
  let cursor: string | undefined
  do {
    const query = '?' + new URLSearchParams({ limit: '200', ...(cursor && { cursor }) })
    const page: { items: Incident[]; nextCursor?: string } = await json(path + query, { signal })
    items.push(...page.items)
    cursor = page.nextCursor
  } while (cursor)
  return items
}
