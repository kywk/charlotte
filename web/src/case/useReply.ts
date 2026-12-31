import { t } from '../i18n'
import { computed, reactive, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { useDesk } from '../desk'
import type { CaseFile } from './useCaseFile'

const empty = () => ({ body: '', confirmed: false, channel: 'phone', contactedAt: '' })
export type ReplyDraft = ReturnType<typeof empty>

export function useReply(file: CaseFile) {
  const desk = useDesk()
  const draft = reactive(empty())
  const open = computed(() => file.active.value && file.canReply.value)
  const dirty = computed(() => !!(draft.body || draft.contactedAt))
  const reset = () => { Object.assign(draft, empty()) }
  file.onReset(refused => {
    if (refused) delete desk.replies[file.id()]
    reset()
  })

  watch(file.data, (value, old) => {
    // What was confirmed must be the version on screen.
    if (value?.detail.record.version !== old?.detail.record.version) draft.confirmed = false
    const kept = desk.replies[file.id()]
    if (!value || !kept || !open.value || draft.body) return
    draft.body = kept
    delete desk.replies[file.id()]
    file.notice.value = () => t('reply.restored')
  })

  // A reply takes the longest to write. It is kept in memory when another page is opened.
  function keep() {
    if (draft.body.trim()) desk.replies[file.id()] = draft.body
  }
  onBeforeRouteLeave(keep)
  onBeforeRouteUpdate(keep)

  /** Never replaces what someone has typed. */
  function suggest(body?: string) {
    if (!body || draft.body.trim()) return
    draft.body = body
    draft.confirmed = false
  }

  function submit() {
    if (!draft.confirmed || !draft.body.trim()) return
    void file.save(file.path.value + '/replies', {
      ...draft, contactedAt: new Date(draft.contactedAt).toISOString(),
    }, file.record.value!.version, reset)
  }

  return { draft, open, dirty, suggest, submit }
}
