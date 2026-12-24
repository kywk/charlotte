import { computed, reactive } from 'vue'
import { actions, type Action } from '../detail'
import type { CaseFile } from './useCaseFile'

const empty = () => ({ action: '' as Action | '', reason: '', teamId: '', ownerId: '', priority: 'P3' })
export type ActionDraft = ReturnType<typeof empty>
export const assigns = (action: string) => ['assign', 'transfer'].includes(action)

export function useCaseAction(file: CaseFile) {
  const draft = reactive(empty())
  const available = computed(() => Object.keys(actions)
    .filter(key => file.data.value?.detail.allowedActions.includes(key)) as Action[])
  const dirty = computed(() => !!(draft.action || draft.reason))
  const reset = () => { Object.assign(draft, empty()) }
  file.onReset(reset)

  function submit() {
    const { action, reason, teamId, ownerId, priority } = draft
    if (!action || !available.value.includes(action)) return
    void file.save(file.path.value + '/actions', {
      action, reason: reason || undefined, ...(assigns(action) && { teamId, ownerId: ownerId || undefined }),
      ...(action === 'reprioritize' && { priority }),
    }, file.record.value!.version, reset)
  }

  return { draft, available, dirty, submit }
}
