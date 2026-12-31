import { t } from './i18n'

// docs/architecture/openapi.yaml — knowledge
export const articleStates = { get proposed() { return t('article.status.proposed') }, get approved() { return t('article.status.approved') }, get rejected() { return t('article.status.rejected') }, get withdrawn() { return t('article.status.withdrawn') } }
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

export const audienceText = (items: string[] = []) => items.includes('*') ? t('article.everyone') : items.join(t('list.separator'))
