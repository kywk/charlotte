<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElButton } from 'element-plus'
import type { CauseVerdict } from '../detail'
import { useSession } from '../session'
import { useUnsaved } from '../useUnsaved'
import { t } from '../i18n'
import type { CaseFile } from './useCaseFile'

const session = useSession()
const props = defineProps<{ file: CaseFile }>()
const { record, run, path, busy, canInvestigate, engineer, running, data } = props.file
const check = computed(() => run.value?.repair)
const writable = computed(() => engineer.value && canInvestigate.value && !running.value &&
  (!record.value?.ownerId || record.value.ownerId === session.user?.userId || session.user?.roles.includes('engineering_lead')) &&
  (data.value?.detail.allowedActions.includes('submit_result') ||
   (record.value?.status === 'pending_reply' && data.value?.detail.allowedActions.includes('note'))))
const outcomes = {
  get not_started() { return t('repair.status.not_started') },
  get checking() { return t('repair.status.checking') },
  get observed_ok() { return t('repair.status.observed_ok') },
  get observed_error() { return t('repair.status.observed_error') },
  get inconclusive() { return t('repair.status.inconclusive') },
}
const verdicts = { get matched() { return t('repair.verdict.matched') }, get different() { return t('repair.verdict.different') }, get uncertain() { return t('repair.verdict.uncertain') } }
const traceId = ref('')
const at = ref('')
const system = ref('')
const cause = ref('')
const verdict = ref<CauseVerdict | ''>('')
function clearReview() {
  system.value = cause.value = verdict.value = ''
}
function clearTrace() { traceId.value = at.value = '' }
watch([() => check.value?.baselineRunId, () => check.value?.baselineRound], () => { clearTrace(); clearReview() })
useUnsaved(() => !!(traceId.value || at.value || cause.value || verdict.value || system.value))

function verify() {
  if (!record.value || !writable.value || !at.value || !traceId.value) return
  const occurredAt = new Date(at.value)
  if (!Number.isFinite(occurredAt.getTime())) return
  void props.file.save(path.value + '/repair-checks',
    { traceId: traceId.value, occurredAt: occurredAt.toISOString() }, record.value.version, clearTrace)
}
function review() {
  const baselineRunId = check.value?.baselineRunId
  if (!record.value || !writable.value || !baselineRunId || !verdict.value) return
  void props.file.save(path.value + '/analysis-feedback',
    { baselineRunId, baselineRound: check.value?.baselineRound, system: system.value, cause: cause.value, verdict: verdict.value }, record.value.version, clearReview)
}
</script>

<template>
  <section v-if="check && (check.status !== 'not_started' || (writable && (check.canRetest || check.predictedSystem)) || check.feedback)"
    class="ds-panel repair" :aria-label="t('repair.title')">
    <h2>{{ t('repair.title') }}</h2>
    <p role="status">{{ outcomes[check.status] }}</p>
    <details v-if="writable && check.canRetest">
      <summary>{{ t('repair.retest') }}</summary>
      <p>{{ t('repair.hint') }}</p>
      <form @submit.prevent="verify">
        <fieldset :disabled="busy">
          <label>{{ t('repair.trace') }}<input v-model.trim="traceId" required maxlength="128" autocomplete="off" /></label>
          <label>{{ t('repair.time') }}<input v-model="at" type="datetime-local" step="1" required /></label>
          <ElButton native-type="submit" type="primary">{{ t('repair.submit') }}</ElButton>
        </fieldset>
      </form>
    </details>
    <template v-if="engineer && check.predictedSystem">
      <h3>{{ t('repair.original') }}</h3>
      <p>{{ check.predictedSystem }} · {{ check.hypothesis }}</p>
      <div v-if="check.feedback" class="decision">
        <strong>{{ check.systemMatch ? t('repair.systemMatch') : t('repair.systemDiffers') }} · {{ verdicts[check.feedback.verdict] }}</strong>
        <p>{{ t('repair.checked', { system: check.feedback.system, cause: check.feedback.cause }) }}</p>
      </div>
      <details v-if="writable">
        <summary>{{ check.feedback ? t('repair.correct') : t('repair.feedback') }}</summary>
        <form @submit.prevent="review">
          <fieldset :disabled="busy">
            <label>{{ t('repair.system') }}<input v-model.trim="system" maxlength="128" required /></label>
            <label>{{ t('repair.compare') }}<select v-model="verdict" required>
              <option value="">{{ t('common.choose') }}</option>
              <option v-for="(name, key) in verdicts" :key="key" :value="key">{{ name }}</option>
            </select></label>
            <label>{{ t('repair.cause') }}<textarea v-model.trim="cause" maxlength="500" required /></label>
            <small>{{ t('repair.privacy') }}</small>
            <ElButton native-type="submit">{{ t('repair.save') }}</ElButton>
          </fieldset>
        </form>
      </details>
    </template>
  </section>
</template>

<style scoped src="../detail.css"></style>
<style scoped>
.repair { overflow-wrap: anywhere; }
h3 { font-size: 15px; margin: 16px 0 4px; }
details { border-top: 1px solid var(--line); padding: 10px 0; }
summary { cursor: pointer; font-weight: 600; color: var(--accent); }
fieldset { display: grid; gap: 12px; max-width: 560px; margin-top: 12px; }
.decision { border-radius: 8px; padding: 10px 12px; background: var(--tint); }
p { margin: 8px 0; }
</style>
