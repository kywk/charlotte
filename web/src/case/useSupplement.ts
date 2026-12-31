import { t } from '../i18n'
import { computed, reactive, watch } from 'vue'
import type { Clues } from '../detail'
import type { CaseFile } from './useCaseFile'

const empty = () => ({ clues: {} as Clues, reason: '', candidateId: '', previousRunId: '' })
export type SupplementDraft = ReturnType<typeof empty>

/** More clues, or the choice of a candidate. Either one starts a new run. */
export function useSupplement(file: CaseFile) {
  const draft = reactive(empty())
  const dirty = computed(() => !!(draft.reason || draft.candidateId || Object.values(draft.clues).some(Boolean)))
  const reset = () => { Object.assign(draft, empty()) }
  file.onReset(reset)

  // A candidate belongs to the run it was chosen from.
  const valid = () => draft.previousRunId === file.record.value?.runId && file.progress.value === 'awaiting_candidate' &&
    !!file.run.value?.candidates.some(candidate => candidate.id === draft.candidateId)
  watch(file.data, value => {
    if (!value || !draft.candidateId || valid()) return
    draft.candidateId = draft.previousRunId = ''
    file.notice.value = before => before + t('supplement.expired')
  })

  function submit() {
    const { candidateId, previousRunId, reason } = draft
    const record = file.record.value
    if (!file.canInvestigate.value || !record || !reason.trim()) return
    const endpoint = file.path.value + '/investigations'
    if (candidateId) {
      if (!valid()) {
        file.error.value = () => t('supplement.changed')
        return
      }
      void file.save(endpoint, { previousRunId, candidateId, reason }, record.version, reset)
      return
    }
    const clues = Object.fromEntries(Object.entries(draft.clues).filter(([, value]) => value))
    if (!Object.keys(clues).length) {
      file.error.value = () => t('supplement.empty')
      return
    }
    if (clues.occurredAt) clues.occurredAt = new Date(clues.occurredAt).toISOString()
    void file.save(endpoint, { reason, previousRunId: record.runId, clues }, record.version, reset)
  }

  return { draft, dirty, submit }
}
