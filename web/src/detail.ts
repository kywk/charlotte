import { HttpError, json } from './api'
import type { Attachment } from './attachments'

export const statuses = {
  new: '新報案', queued: '待分派', working: '處理中', waiting: '待補資料',
  pending_reply: '待回覆', resolved: '已解決', closed: '已結案',
}
export const progress = {
  waiting_clues: '等待線索', searching: '搜尋中', awaiting_candidate: '等待確認候選',
  verifying: '查證中', analyzing: '分析中', completed: '分析完成', insufficient: '資料不足', failed: '調查失敗',
}
export const providerStates = {
  pending: '等待送件', unknown: '無法確認受理', running: '分析中',
  completed: '已完成', failed: '未完成', cancelled: '已取消',
}
export const actions = {
  assign: '分派', claim: '認領', transfer: '轉派', start: '開始處理', request_clues: '要求補件',
  submit_result: '提交處理結果並交接客服', return: '退回', resolve: '標記已解決',
  close: '結案', reopen: '重開', note: '記錄處理', reprioritize: '調整優先級',
}
export const fields = {
  traceId: '完整追蹤碼', tracePrefix: '追蹤碼前綴（6 或 8 碼）', errorCode: '錯誤碼', message: '錯誤訊息', callerAnswer: '來電者補充',
  occurredAt: '事發時間', originalTime: '原始時間', timeZone: '時區', screen: '操作畫面', reference: '參考編號', service: '服務',
}
export const repairs = { open: '已登記', investigating: '調查中', mitigated: '已緩解', fixed: '已修復' }
export type Action = keyof typeof actions
type Status = keyof typeof statuses
type Progress = keyof typeof progress
export type Clues = Partial<Record<keyof typeof fields, string>>
interface Assessment {
  summary: string
  preliminary: boolean
  aiAssisted?: boolean
  possibleSystem?: string
  questions?: string[]
  nextSteps: string[]
  suggestedReply?: string
}
export interface CaseDetail {
  record: {
    id: string; version: number; number: string; summary: string; priority: string
    status: Status; progress: Progress; receivedAt: string; updatedAt: string
    ownerId?: string; teamId?: string; systemId?: string; runId?: string
    firstReplyDue?: string; resolutionDue?: string
  }
  intake?: { description?: string; contact?: string; clues?: Clues; externalRef?: string; attachmentIds?: string[] }
  events: { at: string; actorId?: string; action: string; reason?: string; note?: string; from?: Status; to?: Status }[]
  nextStep: string
  allowedActions: string[]
  incidentIds?: string[]
  attachments: Attachment[]
  assessment?: Assessment
}
export const sourceStates = {
  complete: '完整', timeout: '逾時', unavailable: '無法使用',
  truncated: '已截斷', partial: '部分結果', unsupported: '不支援查詢',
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
  at?: string
  service?: string
  sourceIds?: string[]
  outcome?: 'ok' | 'error' | 'timeout' | 'unknown'
  origins?: { sourceId: string; index: string; documentId: string; originalTime: string }[]
  relatedIds?: string[]
  basis?: string
  deployment?: {
    status: 'complete' | 'ambiguous_version' | 'snapshot_not_ready'; commit: string; instance?: string; artifact?: string
    release?: string; startedAt: string; endedAt?: string
  }
  location?: { service: string; commit: string; snapshotRef: string; digest: string; file?: string; line?: number; symbol?: string }
}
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
  facts: Fact[]
  hypotheses: Hypothesis[]
  impact?: Fact
  gaps: string[]
  nextSteps: string[]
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
  analysis?: Analysis
  providerState?: keyof typeof providerStates
  selectedId?: string
  run: { id: string; caseId: string; revision: number; progress: Progress }
  candidates: { id: string; at: string; offsetSeconds: number; basis?: string[] }[]
  assessment?: Assessment
  nextStep: string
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
