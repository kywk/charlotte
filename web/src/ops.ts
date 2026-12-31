import { dateFormat, t } from './i18n'

export const noticeKinds = {
  get fault_page() { return t('notice.fault_page') }, get incident_fixed() { return t('notice.incident_fixed') }, get case_assigned() { return t('notice.case_assigned') }, get deadline_soon() { return t('notice.deadline_soon') }, get deadline_overdue() { return t('notice.deadline_overdue') },
}
export interface Notice {
  id: string; at: string; kind: keyof typeof noticeKinds; title: string; caseId?: string; incidentId?: string; read: boolean
}

export const channels = { get inbox() { return t('channel.inbox') }, email: 'Email', webhook: 'Webhook' }
export const deliveryStates = { get pending() { return t('delivery.pending') }, get delivered() { return t('delivery.delivered') }, get failed() { return t('delivery.failed') }, get cancelled() { return t('delivery.cancelled') } }
export const outcomes: Record<string, string> = {
  get delivered() { return t('delivery.outcome.delivered') },
  get timeout() { return t('delivery.outcome.timeout') },
  get unreachable() { return t('delivery.outcome.unreachable') },
  get unavailable() { return t('delivery.outcome.unavailable') },
  get rejected() { return t('delivery.outcome.rejected') },
  get tls_required() { return t('delivery.outcome.tls') },
  get no_address() { return t('delivery.outcome.noAddress') },
  get invalid_address() { return t('delivery.outcome.badAddress') },
}
export interface Delivery {
  id: string; notificationId: string; kind: keyof typeof noticeKinds; recipientId: string
  channel: keyof typeof channels; destination?: string; state: keyof typeof deliveryStates
  attempts: { at: string; finishedAt?: string; outcome?: string }[]
  updatedAt: string
}

export interface Audit { id: string; at: string; actorId?: string; action: string; resourceId?: string; result: string }
const auditActions: Record<string, string> = {
  get login() { return t('audit.op.login') }, get logout() { return t('audit.op.logout') }, get createMember() { return t('audit.op.createMember') }, get updateMember() { return t('audit.op.updateMember') },
  get 'POST /intake/parse'() { return t('audit.op.parse') },
  get 'POST /drafts'() { return t('audit.op.createDraft') }, get 'PUT /drafts/{id}'() { return t('audit.op.updateDraft') }, get 'DELETE /drafts/{id}'() { return t('audit.op.deleteDraft') },
  get 'POST /cases'() { return t('audit.op.createCase') }, get 'POST /cases/{id}/actions'() { return t('audit.op.updateCase') }, get 'POST /cases/{id}/replies'() { return t('audit.op.reply') },
  get 'POST /cases/batch-assign'() { return t('audit.op.batchAssign') },
  get 'POST /cases/{id}/investigations'() { return t('audit.op.investigate') }, get 'POST /cases/{id}/investigations/{runId}/retry'() { return t('audit.op.retrySource') },
  get 'POST /attachments'() { return t('audit.op.upload') }, get 'GET /attachments/{id}/content'() { return t('audit.op.download') }, get 'DELETE /attachments/{id}'() { return t('audit.op.deleteFile') }, get 'POST /attachments/{id}/recognitions'() { return t('audit.op.recognize') },
  get 'POST /incidents'() { return t('audit.op.createIncident') }, get 'PATCH /incidents/{id}'() { return t('audit.op.updateIncident') },
  get 'POST /incidents/{id}/cases'() { return t('audit.op.linkCase') }, get 'DELETE /incidents/{id}/cases/{caseId}'() { return t('audit.op.unlinkCase') },
  get 'POST /knowledge'() { return t('audit.op.propose') }, get 'POST /knowledge/{id}/reviews'() { return t('audit.op.review') },
  get 'POST /notifications/{id}/read'() { return t('audit.op.readNotice') }, get 'POST /deliveries/{id}/retry'() { return t('audit.op.retryDelivery') },
  get 'PATCH /settings'() { return t('audit.op.settings') },
  get 'POST /log-sources'() { return t('audit.op.createSource') }, get 'PATCH /log-sources/{id}'() { return t('audit.op.updateSource') }, get 'POST /log-sources/{id}/test'() { return t('audit.op.testSource') },
  get 'mcp:case_summary'() { return t('audit.op.mcpSummary') }, get 'mcp:case_candidates'() { return t('audit.op.mcpCandidates') },
  get 'mcp:case_timeline'() { return t('audit.op.mcpTimeline') }, get 'mcp:source_evidence'() { return t('audit.op.mcpEvidence') },
  get 'mcp:search_cases_knowledge'() { return t('audit.op.mcpKnowledge') }, get 'mcp:unknown'() { return t('audit.op.mcpUnknown') },
}
export function auditAction(code: string) {
  const [prefix, category] = code.split(':')
  if (prefix === 'retention' && category && category in categories)
    return t('audit.op.retention', { name: categories[category as Category].name })
  return auditActions[code.replace(' /api/v1/', ' /')] ?? t('audit.op.other', { code })
}
const auditResults: Record<string, string> = { get success() { return t('audit.result.success') }, get denied() { return t('audit.result.denied') }, get failed() { return t('audit.result.failed') }, get error() { return t('audit.result.failed') } }
export const auditResult = (code: string) => auditResults[code] ?? t('audit.result.other', { code })

export const categories = {
  draft: { get name() { return t('retention.draft') }, get from() { return t('retention.from.updated') } },
  attachment: { get name() { return t('case.attachments') }, get from() { return t('retention.from.uploaded') } },
  contact: { get name() { return t('case.contactInfo') }, get from() { return t('retention.from.closed') } },
  evidence: { get name() { return t('retention.evidence') }, get from() { return t('retention.from.closed') } },
  analysis: { get name() { return t('evidence.analysis') }, get from() { return t('retention.from.closed') } },
  case: { get name() { return t('retention.case') }, get from() { return t('retention.from.closed') } },
  knowledge: { get name() { return t('retention.knowledge') }, get from() { return t('retention.from.reviewed') } },
  proposal: { get name() { return t('retention.proposal') }, get from() { return t('retention.from.proposed') } },
  audit: { get name() { return t('nav.audit') }, get from() { return t('retention.from.action') } },
}
export type Category = keyof typeof categories

// One site formatter at a time. Switching tenants never grows a cache of zones.
const options = { year: 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' } as const
const local = dateFormat(options)
let site: { zone: string; formatter: ReturnType<typeof dateFormat> } | undefined

export function time(value: string, timeZone?: string) {
  const at = Date.parse(value)
  if (Number.isNaN(at)) return 'Invalid Date'
  if (timeZone === undefined) return local(at)
  if (site?.zone !== timeZone) {
    site = { zone: timeZone, formatter: dateFormat({ ...options, timeZone }) }
  }
  return site.formatter(at)
}
