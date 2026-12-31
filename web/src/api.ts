import { t } from './i18n'

// docs/architecture/openapi.yaml — auth, me, systems, teams, members
export const roles = {
  get support() { return t('role.support') }, get support_lead() { return t('role.support_lead') }, get engineer() { return t('role.engineer') },
  get engineering_lead() { return t('role.engineering_lead') }, get reviewer() { return t('role.reviewer') }, get admin() { return t('role.admin') },
}
type Role = keyof typeof roles
export const roleNames = (items: Role[]) => items.map(role => roles[role]).join(t('list.separator'))
export interface Login { tenant: string; username: string; password: string }
export interface Session {
  tenantId: string
  userId: string
  roles: Role[]
  teamIds: string[]
  permissions: string[]
}
export interface Member {
  id: string
  principalId: string
  version: number
  roles: Role[]
  teamIds: string[]
  active: boolean
}
export interface Choice { id: string; name: string }
interface Page<T> { items: T[]; nextCursor?: string }

export class HttpError extends Error {
  constructor(readonly status: number, readonly code = '') { super(String(status)) }
}

/** Words for a request that got no usable answer, or nothing when the server did answer it. */
export function outage(cause: unknown) {
  if (cause instanceof HttpError) return [502, 503, 504].includes(cause.status) ? t('outage.unavailable') : ''
  if (cause instanceof DOMException && cause.name === 'TimeoutError') return t('outage.timeout')
  return cause instanceof TypeError ? t('outage.offline') : ''
}

type Refusal = 'denied' | 'missing' | 'conflict' | 'stale' | 'invalid'
const refusals: Record<number, Refusal> = {
  400: 'invalid', 401: 'denied', 403: 'denied', 404: 'missing', 409: 'conflict', 412: 'stale', 422: 'invalid',
}

/** Why a request failed, or nothing when the server gave no reason a screen can act on. */
export function refusal(cause: unknown): Refusal | undefined {
  return cause instanceof HttpError ? refusals[cause.status] : undefined
}

/** The screen's own words for this failure. Those for `other` follow what is known about an outage. */
export function explain(cause: unknown, words: Partial<Record<Refusal, string>> & { other: string }) {
  const kind = refusal(cause)
  return (kind && words[kind]) ?? outage(cause) + words.other
}

export async function request(path: string, init: RequestInit = {}, timeout = 15000) {
  const response = await fetch('/api/v1' + path, {
    credentials: 'same-origin', cache: 'no-store',
    ...init,
    signal: init.signal ? AbortSignal.any([init.signal, AbortSignal.timeout(timeout)]) : AbortSignal.timeout(timeout),
    headers: {
      ...(init.method && { 'X-Charlotte-CSRF': '1' }),
      ...(typeof init.body === 'string' && { 'Content-Type': 'application/json' }),
      ...init.headers,
    },
  })
  if (!response.ok) {
    const problem: { code?: string } = await response.json().catch(() => ({}))
    throw new HttpError(response.status, problem.code)
  }
  return response
}

export async function json<T>(path: string, init?: RequestInit, timeout?: number): Promise<T> {
  return (await request(path, init, timeout)).json()
}

async function list<T>(path: string, signal: AbortSignal) {
  const items: T[] = []
  let cursor: string | undefined
  do {
    const query = cursor ? '?' + new URLSearchParams({ cursor }) : ''
    const page: Page<T> = await json(path + query, { signal })
    items.push(...page.items)
    cursor = page.nextCursor
  } while (cursor)
  return items
}

export const api = {
  me: () => json<Session>('/me'),
  login: (data: Login) => json<Session>('/auth/login', { method: 'POST', body: JSON.stringify(data) }),
  ldap: (data: Login) => json<Session>('/auth/ldap', { method: 'POST', body: JSON.stringify(data) }),
  // keepalive: leaving the page at once must not cancel it and keep the session alive.
  logout: () => request('/auth/logout', { method: 'POST', keepalive: true }),
  callback: (code: string, state: string) =>
    json<Session>('/auth/oidc/callback?' + new URLSearchParams({ code, state })),
  systems: (signal: AbortSignal) => list<Choice>('/systems', signal),
  teams: (signal: AbortSignal) => list<Choice>('/teams', signal),
  members: (signal: AbortSignal) => list<Member>('/members', signal),
  async disable(member: Member, signal: AbortSignal) {
    const path = '/members/' + encodeURIComponent(member.id)
    const response = await request(path, { signal })
    const current: Member = await response.json()
    const tag = response.headers.get('ETag')
    if (!tag || current.version !== member.version || current.principalId !== member.principalId)
      throw new HttpError(412)
    return json<Member>(path, {
      method: 'PATCH',
      signal,
      headers: { 'If-Match': tag, 'Idempotency-Key': crypto.randomUUID() },
      body: JSON.stringify({ active: false }),
    })
  },
}
