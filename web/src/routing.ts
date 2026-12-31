export interface Rule { environment: string; kind: 'operation'|'service'|'system'|'fallback'; key: string; team: string; start: string; end: string }
export interface Shift { team: string; member: string; level: number; zone: string; start: string; end: string; substitute: boolean }
export interface Directory { version: number; rules: Rule[]; shifts: Shift[]; schedules: Record<string, number[]> }
export interface Preview { runId: string; revision: number; version: number; caseVersion: number; target: string
  team: string; role: string; roleCode?: string; validUntil: string; minutes: number[]; manual: boolean; token: string }
export interface PageRecord {
  id: string; caseId: string; team: string; state: 'pending'|'waiting'|'manual'|'claimed'|'cancelled'
  version: number; level: number; confirmedAt: string; claimedBy?: string; claimedAt?: string
  correct?: boolean; received: boolean; incidentId?: string; sent: boolean
}
