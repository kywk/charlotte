// docs/architecture/openapi.yaml — knowledge
export const articleStates = { proposed: '待審核', approved: '已核准', rejected: '已駁回', withdrawn: '已撤回' }
export const caution = '歷史案例只供查證方向，不代表本案原因相同。'
export interface Article {
  id: string
  version: number
  title: string
  status: keyof typeof articleStates
  symptoms?: string
  confirmedCause?: string
  solution?: string
  audiences?: string[]
  caseId?: string
  reviewedAt?: string
  reviewReason?: string
  expiresAt?: string
}
export const emptyProposal = () => ({
  open: false, title: '', symptoms: '', confirmedCause: '', solution: '', everyone: false, teams: [] as string[], others: '',
})
export type Proposal = ReturnType<typeof emptyProposal>

export function audiences(proposal: Proposal) {
  if (proposal.everyone) return ['*']
  return [...new Set([...proposal.teams, ...proposal.others.split(/[\s,，、]+/).filter(Boolean)])]
}

export const audienceText = (items: string[] = []) => items.includes('*') ? '租戶內所有承辦團隊' : items.join('、')
