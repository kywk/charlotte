import { t } from '../i18n'
import { computed, reactive, watch } from 'vue'
import { resource } from '../detail'
import type { CaseFile } from './useCaseFile'

const empty = () => ({ sourceId: '', reason: '', runId: '' })
export type RetryDraft = ReturnType<typeof empty>

/** Asks one source again when its answer was missing or cut short. */
export function useRetry(file: CaseFile) {
  const draft = reactive(empty())
  const gaps = computed(() => file.engineer.value ? [...new Set((file.run.value?.coverage ?? [])
    .flatMap(phase => phase.sources ?? [])
    .filter(source => source.status !== 'complete' || source.truncated)
    .map(source => source.sourceId))] : [])
  const open = computed(() => file.canInvestigate.value && !file.running.value && !!gaps.value.length)
  const dirty = computed(() => !!(draft.reason || draft.sourceId))
  const reset = () => { Object.assign(draft, empty()) }
  file.onReset(reset)

  const valid = () => draft.runId === file.record.value?.runId && gaps.value.includes(draft.sourceId)
  watch(file.data, value => {
    if (!value || !draft.runId || valid()) return
    reset()
    file.notice.value = before => before + t('retry.changed')
  })

  function submit() {
    const { sourceId, reason, runId } = draft
    if (!open.value || !reason.trim() || !valid() || runId !== file.run.value?.run.id) return
    void file.save(resource(file.path.value + '/investigations', runId) + '/retry',
      { sourceIds: [sourceId], reason }, file.record.value!.version, reset)
  }

  return { draft, gaps, open, dirty, submit }
}
