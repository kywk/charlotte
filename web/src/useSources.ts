import { said, t, useMessage } from './i18n'
import { onScopeDispose, shallowRef } from 'vue'
import { explain, json, refusal } from './api'
import { useSession } from './session'

export const fieldNames = [
  'timestamp', 'traceId', 'errorCode', 'service', 'eventId', 'reference', 'spanId',
  'parentSpanId', 'requestId', 'messageId', 'transactionId', 'correlationId',
  'instance', 'artifact', 'symbol', 'operation', 'outcome', 'message',
] as const

export interface SourceInput {
  name: string
  endpoint: string
  authMode: 'none' | 'basic' | 'bearer' | 'apiKey'
  credentialRef?: string
  enabled: boolean
  indices: string[]
  systemIds: string[]
  services?: string[]
  environment: string
  entry: boolean
  fields: Partial<Record<typeof fieldNames[number], string>>
  timeZone: string
  timeoutMs: number
  maxHits: number
  traceScope?: string
  correlationFields?: string[]
}

interface Row extends Pick<SourceInput, 'name' | 'enabled' | 'environment' | 'systemIds'> {
  id: string
  version: number
}
type Source = Row & SourceInput
interface Page { items: Row[]; nextCursor?: string }
interface Check { ok: boolean; message: string; messageCode?: string; elapsedMs?: number }

const path = '/log-sources'
const resource = (row: Row) => path + '/' + encodeURIComponent(row.id)

export function useSources() {
  const session = useSession()
  const controller = new AbortController()
  const signal = controller.signal
  onScopeDispose(() => controller.abort())
  const rows = shallowRef<Row[]>([])
  const editing = shallowRef<Source | null>()
  const busy = shallowRef(false)
  const error = useMessage()
  const notice = useMessage()
  let pending: { request: string; key: string } | undefined

  async function run(action: () => Promise<void>) {
    if (busy.value || signal.aborted) return
    busy.value = true
    error.value = notice.value = ''
    try {
      await action()
    } catch (cause) {
      if (signal.aborted) return
      const denied = refusal(cause) === 'denied'
      if (denied) {
        rows.value = []
        editing.value = undefined
      }
      error.value = () => explain(cause, {
        denied: t('sources.error.denied'),
        missing: t('sources.error.changed'), conflict: t('sources.error.changed'), stale: t('sources.error.changed'),
        invalid: t('sources.error.invalid'),
        other: t('sources.error.other'),
      })
      if (denied) await session.verify()
    } finally {
      busy.value = false
    }
  }

  function load() {
    return run(async () => {
      editing.value = undefined
      const items: Row[] = []
      let cursor: string | undefined
      do {
        const query = cursor ? '?' + new URLSearchParams({ cursor }) : ''
        const page: Page = await json(path + query, { signal })
        items.push(...page.items)
        cursor = page.nextCursor
      } while (cursor)
      rows.value = items
    })
  }

  function edit(row?: Row) {
    return run(async () => {
      editing.value = row ? await json<Source>(resource(row), { signal }) : null
    })
  }

  function write(input: SourceInput | { enabled: false }, row?: Row) {
    return run(async () => {
      const url = row ? resource(row) : path
      const body = JSON.stringify(input)
      const request = JSON.stringify([url, row?.version, body])
      if (pending?.request !== request) pending = { request, key: crypto.randomUUID() }
      const saved = await json<Source>(url, {
        signal, method: row ? 'PATCH' : 'POST', body,
        headers: {
          'Idempotency-Key': pending.key,
          ...(row && { 'If-Match': '"' + row.version + '"' }),
        },
      })
      pending = undefined
      rows.value = [saved, ...rows.value.filter(item => item.id !== saved.id)]
      editing.value = undefined
      notice.value = () => t('sources.saved', { name: saved.name })
    })
  }

  function disable(row: Row) {
    if (window.confirm(t('sources.disableConfirm', { name: row.name }))) return write({ enabled: false }, row)
  }

  function test(row: Row) {
    return run(async () => {
      const result = await json<Check>(resource(row) + '/test', {
        signal, method: 'POST', headers: { 'Idempotency-Key': crypto.randomUUID() },
      })
      const message = () => t(result.ok ? 'sources.testOk' : 'sources.testFailed', {
        name: row.name, message: said(result.message, result.messageCode),
        elapsed: result.elapsedMs == null ? '' : t('sources.elapsed', { n: result.elapsedMs }),
      })
      if (result.ok) notice.value = message
      else error.value = message
    })
  }

  void load()
  return {
    rows, editing, busy, error, notice, load, edit, disable, test,
    save: (input: SourceInput) => write(input, editing.value ?? undefined),
    cancel() {
      editing.value = undefined
      error.value = ''
    },
  }
}
