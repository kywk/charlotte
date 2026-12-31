import type { Coverage } from './detail'
import type { Phrase } from './i18n'
export interface FaultNode {
  id: string; service?: string; environment?: string; operationId?: string
  role: string; outcome: string; startedAt?: string; endedAt?: string
  attempt?: string; errorCode?: string; statusCode?: string; evidenceIds?: string[]; version?: string
}
export interface FaultGraph {
  supportPath?: string[]
  runId: string; revision: number; nodes: FaultNode[]; gaps: string[]; gapCodes?: Phrase[]; coverage: Coverage[]
  edges: { from: string; to: string; kind: string; basis: string; evidenceIds: string[] }[]
  candidates: { targetAttemptId: string; role: string; confidence: string; ruleVersion: string
    support?: string[]; against?: string[]; gaps?: string[]; gapCodes?: Phrase[] }[]
}
