import { computed } from 'vue'
import { HttpError, json, refusal } from '../api'
import { incidentList, resource, type CaseDetail, type Incident, type Investigation } from '../detail'
import type { FaultGraph } from '../fault'
import { useSession } from '../session'
import { useDetail } from '../useDetail'

async function load(base: string, signal: AbortSignal) {
  const detail = await json<CaseDetail>(base, { signal })
  const { runId } = detail.record
  let incomplete = false
  async function optional<T>(request: Promise<T>) {
    try { return await request } catch (cause) {
      if (signal.aborted || refusal(cause) === 'denied') throw cause
      incomplete = true
    }
  }
  const runRequest = runId ? optional(json<Investigation>(resource(base + '/investigations', runId), { signal })) : undefined
  // The worker may finish between the case read and the investigation read.
  async function readGraph() {
    if (!runId || (detail.record.progress !== 'completed' && (await runRequest)?.run.progress !== 'completed')) return
    return optional(json<FaultGraph>(base + '/fault-graph', { signal }).catch(cause => {
      if (cause instanceof HttpError && cause.status === 404) return undefined
      throw cause
    }))
  }
  const [run, suggestions, linked, graph, similar] = await Promise.all([
    runRequest,
    optional(incidentList(base + '/incident-suggestions', signal)),
    Promise.all((detail.incidentIds ?? []).map(item => optional(json<Incident>(resource('/incidents', item), { signal })))),
    readGraph(),
    optional(json<{ count: number; impacts: { id: string; title: string; linked: boolean; cases: number; systems: number }[] }>(base + '/similar', { signal })),
  ])
  return {
    detail, run, similar, graph: graph?.runId === runId ? graph : undefined, incomplete,
    suggestions: suggestions?.filter(item => !detail.incidentIds?.includes(item.id)),
    linked: linked.filter((item): item is Incident => !!item),
  }
}

/** One case, what this person may do with it, and the one save its forms share. */
export function useCaseFile(id: () => string) {
  const session = useSession()
  const path = computed(() => resource('/cases', id()))
  const resets: ((refused?: boolean) => void)[] = []
  const file = useDetail(id, async signal => load(path.value, signal), refused => resets.forEach(reset => reset(refused)), {
    invalid_retest: '請提供未使用的完整追蹤碼，重測時間須晚於原操作且不可在未來。',
    missing_baseline: '原始故障已無法核對，請重新載入並確認調查範圍。',
    missing_prediction: '目前無可核對的原始研判，請重新載入。',
    reason_required: '站點規定這個動作須填理由，請填寫後再送出。',
    invalid_article: '請填寫所有欄位。標題 200 字、其他欄位各 4,000 字以內。',
    invalid_audience: '找不到指定的團隊，請核對團隊代碼。',
    case_not_resolved: '案件已不是已解決或結案，暫時無法提出案例。',
  })
  const record = computed(() => file.data.value?.detail.record)
  const run = computed(() => file.data.value?.run)
  const progress = computed(() => run.value?.run.progress ?? record.value?.progress)
  const active = computed(() => record.value?.status !== 'closed')
  const engineer = computed(() => !!session.user?.roles.some(role => role === 'engineer' || role === 'engineering_lead'))

  return {
    ...file, id, path, record, run, progress, active, engineer,
    canReply: computed(() => !!file.data.value?.detail.allowedActions.includes('reply')),
    canInvestigate: computed(() => active.value && session.canWrite && record.value?.status !== 'resolved'),
    canPropose: computed(() => session.canWrite && ['resolved', 'closed'].includes(record.value?.status ?? '')),
    running: computed(() => ['searching', 'verifying', 'analyzing'].includes(progress.value ?? '')),
    /** Runs when another case opens or access to this one ends. */
    onReset(reset: (refused?: boolean) => void) { resets.push(reset) },
  }
}
export type CaseFile = ReturnType<typeof useCaseFile>
