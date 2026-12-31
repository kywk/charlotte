import { t, useMessage } from './i18n'
import { computed, onScopeDispose, shallowRef } from 'vue'
import { HttpError, json, refusal, request } from './api'
import { fileName, maxBytes, poll, problem, type Attachment } from './attachments'
import { useSession } from './session'

interface Upload { key: string; owner: string; file: File; error?: () => string; retry: boolean }
const transfer = 120000

// One draft or case at a time. Selecting another one stops all pending work.
export function useAttachments(field: 'draftId' | 'caseId') {
  const session = useSession()
  const items = shallowRef<Attachment[]>([])
  const uploads = shallowRef<Upload[]>([])
  const error = useMessage()
  const uploading = computed(() => uploads.value.some(item => !item.error))
  let controller = new AbortController()
  let sending = false
  let watching = false

  async function denied(cause: unknown) {
    if (refusal(cause) === 'denied') await session.verify()
  }

  function put(item: Attachment) {
    items.value = items.value.some(old => old.id === item.id)
      ? items.value.map(old => old.id === item.id ? item : old) : [...items.value, item]
  }

  function reset(next: Attachment[] = []) {
    controller.abort()
    controller = new AbortController()
    sending = watching = false
    items.value = next
    uploads.value = []
    error.value = ''
    void follow()
  }

  function merge(next: Attachment[]) {
    items.value = next
    void follow()
  }

  async function refresh(id: string, signal: AbortSignal) {
    const item = await json<Attachment>('/attachments/' + encodeURIComponent(id), { signal })
    if (!signal.aborted) put(item)
  }

  async function follow() {
    const { signal } = controller
    const scanning = () => items.value.filter(item => item.state === 'scanning')
    if (watching || !scanning().length) return
    watching = true
    try {
      await poll(signal, async () => {
        try {
          await Promise.all(scanning().map(item => refresh(item.id, signal)))
          if (!signal.aborted) error.value = ''
        } catch (cause) {
          if (signal.aborted) throw cause
          error.value = () => t('files.error.refresh')
          if (cause instanceof HttpError && [401, 403, 404].includes(cause.status)) {
            error.value = () => problem(cause)
            await denied(cause)
            return true
          }
        }
        return !scanning().length
      })
    } catch {
      // Only an abort ends up here.
    } finally {
      if (!signal.aborted) watching = false
    }
  }

  function change(key: string, fields: Partial<Upload>) {
    uploads.value = uploads.value.map(item => item.key === key ? { ...item, ...fields } : item)
  }

  async function send() {
    if (sending) return
    const { signal } = controller
    sending = true
    for (let next; !signal.aborted && (next = uploads.value.find(item => !item.error));) {
      const { key, owner, file } = next
      const body = new FormData()
      body.append(field, owner)
      body.append('file', file)
      try {
        const item = await json<Attachment>('/attachments', {
          method: 'POST', signal, body, headers: { 'Idempotency-Key': key },
        }, transfer)
        if (signal.aborted) return
        uploads.value = uploads.value.filter(item => item.key !== key)
        put(item)
        void follow()
      } catch (cause) {
        if (signal.aborted) return
        // The same key makes a retry safe when the answer was lost.
        change(key, { error: () => problem(cause), retry: !(cause instanceof HttpError) || cause.status >= 500 })
        await denied(cause)
      }
    }
    if (!signal.aborted) sending = false
  }

  function add(files: File[], owner: string) {
    uploads.value = [...uploads.value, ...files.map(file => ({
      key: crypto.randomUUID(), owner, file, retry: false,
      error: file.size > maxBytes ? () => problem(new HttpError(413, 'too_large')) : file.size ? undefined : () => t('files.error.empty'),
    }))]
    void send()
  }

  function retry(key: string) {
    change(key, { error: undefined })
    void send()
  }

  function dismiss(key: string) {
    uploads.value = uploads.value.filter(item => item.key !== key)
  }

  async function download(item: Attachment) {
    const { signal } = controller
    error.value = ''
    try {
      const response = await request('/attachments/' + encodeURIComponent(item.id) + '/content', { signal }, transfer)
      const url = URL.createObjectURL(await response.blob())
      const link = document.createElement('a')
      link.href = url
      link.download = item.name
      link.click()
      setTimeout(() => URL.revokeObjectURL(url), 60000)
    } catch (cause) {
      if (signal.aborted) return
      await denied(cause)
      if (cause instanceof HttpError && [409, 410].includes(cause.status)) await refresh(item.id, signal).catch(() => {})
      if (!signal.aborted) error.value = () => fileName(item) + '　' + problem(cause)
    }
  }

  async function remove(item: Attachment) {
    if (!window.confirm(t('files.deleteConfirm', { name: fileName(item) }))) return
    const { signal } = controller
    error.value = ''
    try {
      await request('/attachments/' + encodeURIComponent(item.id), {
        method: 'DELETE', signal, headers: { 'Idempotency-Key': crypto.randomUUID() },
      })
    } catch (cause) {
      if (signal.aborted) return
      // Already gone, for example because an earlier answer was lost.
      if (!(cause instanceof HttpError && cause.status === 404)) {
        await denied(cause)
        if (!signal.aborted) error.value = () => fileName(item) + '　' + problem(cause)
        return
      }
    }
    if (!signal.aborted) items.value = items.value.filter(old => old.id !== item.id)
  }

  onScopeDispose(() => controller.abort())
  return { items, uploads, uploading, error, reset, merge, add, retry, dismiss, download, remove }
}
