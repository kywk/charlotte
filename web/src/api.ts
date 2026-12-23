// docs/architecture/openapi.yaml — auth, me, systems, teams, members
export const roles = {
  support: '客服', support_lead: '客服主管', engineer: '工程師',
  engineering_lead: '工程主管', reviewer: '審核人員', admin: '管理員',
}
type Role = keyof typeof roles
export const roleNames = (items: Role[]) => items.map(role => roles[role]).join('、')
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
    const problem = await response.json().catch(() => undefined)
    throw new HttpError(response.status, typeof problem?.code === 'string' ? problem.code : '')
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
  logout: () => request('/auth/logout', { method: 'POST' }),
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
