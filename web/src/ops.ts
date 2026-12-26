export const noticeKinds = {
  fault_page: '故障通報', incident_fixed: '系統異常已修復', case_assigned: '案件指派', deadline_soon: '期限將至', deadline_overdue: '期限已過',
}
export interface Notice {
  id: string; at: string; kind: keyof typeof noticeKinds; title: string; caseId?: string; incidentId?: string; read: boolean
}

export const channels = { inbox: '站內', email: 'Email', webhook: 'Webhook' }
export const deliveryStates = { pending: '等待投遞', delivered: '已送達', failed: '投遞失敗', cancelled: '已取消' }
export const outcomes: Record<string, string> = {
  delivered: '對方已接收',
  timeout: '對方未在時限內回應',
  unreachable: '無法連線到目的地',
  unavailable: '對方暫時無法接收',
  rejected: '對方拒絕，請核對部署端的目的地設定',
  tls_required: '郵件主機未提供加密連線，因此沒有送出',
  no_address: '收件人沒有設定 Email，請先補上',
  invalid_address: '收件人的 Email 格式不正確，請先修正',
}
export interface Delivery {
  id: string; notificationId: string; kind: keyof typeof noticeKinds; recipientId: string
  channel: keyof typeof channels; destination?: string; state: keyof typeof deliveryStates
  attempts: { at: string; finishedAt?: string; outcome?: string }[]
  updatedAt: string
}

export interface Audit { id: string; at: string; actorId?: string; action: string; resourceId?: string; result: string }
const auditActions: Record<string, string> = {
  login: '登入', logout: '登出', createMember: '新增成員', updateMember: '修改成員',
  'POST /intake/parse': '辨識貼上的報案內容',
  'POST /drafts': '建立草稿', 'PUT /drafts/{id}': '更新草稿', 'DELETE /drafts/{id}': '刪除草稿',
  'POST /cases': '受理案件', 'POST /cases/{id}/actions': '更新案件處理', 'POST /cases/{id}/replies': '記錄回覆',
  'POST /cases/batch-assign': '批次分派案件',
  'POST /cases/{id}/investigations': '補件或確認候選', 'POST /cases/{id}/investigations/{runId}/retry': '重試日誌來源',
  'POST /attachments': '上傳附件', 'GET /attachments/{id}/content': '下載附件', 'DELETE /attachments/{id}': '刪除附件', 'POST /attachments/{id}/recognitions': '辨識附件',
  'POST /incidents': '登記系統異常', 'PATCH /incidents/{id}': '更新修復進度',
  'POST /incidents/{id}/cases': '關聯案件與系統異常', 'DELETE /incidents/{id}/cases/{caseId}': '解除案件與系統異常的關聯',
  'POST /knowledge': '提出案例', 'POST /knowledge/{id}/reviews': '審核案例',
  'POST /notifications/{id}/read': '將通知標為已讀', 'POST /deliveries/{id}/retry': '重試投遞',
  'PATCH /settings': '修改站點設定',
  'POST /log-sources': '新增日誌來源', 'PATCH /log-sources/{id}': '修改日誌來源', 'POST /log-sources/{id}/test': '測試日誌來源連線',
  'mcp:case_summary': '外部工具讀取案件摘要', 'mcp:case_candidates': '外部工具讀取調查候選',
  'mcp:case_timeline': '外部工具讀取事件時間線', 'mcp:source_evidence': '外部工具讀取單筆證據',
  'mcp:search_cases_knowledge': '外部工具查詢歷史案例', 'mcp:unknown': '外部工具要求未提供的功能',
}
export function auditAction(code: string) {
  const [prefix, category] = code.split(':')
  if (prefix === 'retention' && category && category in categories)
    return '依保存期限清除' + categories[category as Category].name
  return auditActions[code.replace(' /api/v1/', ' /')] ?? '其他操作（' + code + '）'
}
const auditResults: Record<string, string> = { success: '成功', denied: '已拒絕', failed: '未完成', error: '未完成' }
export const auditResult = (code: string) => auditResults[code] ?? '其他結果（' + code + '）'

export const categories = {
  draft: { name: '草稿', from: '最後更新' },
  attachment: { name: '附件', from: '上傳' },
  contact: { name: '聯絡資訊', from: '結案' },
  evidence: { name: '日誌證據', from: '結案' },
  analysis: { name: '分析結果', from: '結案' },
  case: { name: '整件案件（含附件、調查與通知）', from: '結案' },
  knowledge: { name: '歷史案例', from: '審核' },
  proposal: { name: '未審核的提案', from: '提出' },
  audit: { name: '稽核紀錄', from: '操作' },
}
export type Category = keyof typeof categories

// One site formatter at a time. Switching tenants never grows a cache of zones.
const options = { dateStyle: 'short', timeStyle: 'medium', hourCycle: 'h23' } as const
const local = new Intl.DateTimeFormat('zh-TW', options)
let site: { zone: string; formatter: Intl.DateTimeFormat } | undefined

export function time(value: string, timeZone?: string) {
  const at = Date.parse(value)
  if (Number.isNaN(at)) return 'Invalid Date'
  if (timeZone === undefined) return local.format(at)
  if (site?.zone !== timeZone) {
    site = { zone: timeZone, formatter: new Intl.DateTimeFormat('zh-TW', { ...options, timeZone }) }
  }
  return site.formatter.format(at)
}
