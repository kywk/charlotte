<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElButton } from 'element-plus'
import type { CauseVerdict } from '../detail'
import { useSession } from '../session'
import { useUnsaved } from '../useUnsaved'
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
  not_started: '尚未重測',
  checking: '正在查詢新操作的日誌。',
  observed_ok: '本次重測看見原異常服務成功回應。請再核對業務結果，單次成功無法證明全面恢復。',
  observed_error: '重測仍有錯誤或逾時，請工程人員繼續查證。',
  inconclusive: '證據不足，尚無法確認恢復。請核對重測操作、候選與缺漏來源。',
}
const verdicts = { matched: '原因吻合', different: '原因不同', uncertain: '尚無法判斷' }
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
    class="repair" aria-label="修復驗證">
    <h2>修復驗證</h2>
    <p role="status">{{ outcomes[check.status] }}</p>
    <details v-if="writable && check.canRetest">
      <summary>以新操作重測</summary>
      <p>請在修復後重做相同操作。送出會建立新版調查，沿用本案查詢額度及 AI 設定，原報案線索不變。</p>
      <form @submit.prevent="verify">
        <fieldset :disabled="busy">
          <label>重測追蹤碼<input v-model.trim="traceId" required maxlength="128" autocomplete="off" /></label>
          <label>重測時間（本機）<input v-model="at" type="datetime-local" step="1" required /></label>
          <ElButton native-type="submit" type="primary">查詢重測日誌</ElButton>
        </fieldset>
      </form>
    </details>
    <template v-if="engineer && check.predictedSystem">
      <h3>原始 AI 初判</h3>
      <p>{{ check.predictedSystem }} · {{ check.hypothesis }}</p>
      <div v-if="check.feedback" class="decision">
        <strong>{{ check.systemMatch ? '系統吻合' : '系統不同' }} · {{ verdicts[check.feedback.verdict] }}</strong>
        <p>工程核對　{{ check.feedback.system }} · {{ check.feedback.cause }}</p>
      </div>
      <details v-if="writable">
        <summary>{{ check.feedback ? '更正研判回饋' : '回饋實際原因' }}</summary>
        <form @submit.prevent="review">
          <fieldset :disabled="busy">
            <label>實際負責系統<input v-model.trim="system" maxlength="128" required /></label>
            <label>原因比對<select v-model="verdict" required>
              <option value="">請選擇</option>
              <option v-for="(name, key) in verdicts" :key="key" :value="key">{{ name }}</option>
            </select></label>
            <label>實際原因與查證結果<textarea v-model.trim="cause" maxlength="500" required /></label>
            <small>請勿填入個資、追蹤碼或原始日誌。回饋留在本案，不會送回模型。</small>
            <ElButton native-type="submit">儲存研判回饋</ElButton>
          </fieldset>
        </form>
      </details>
    </template>
  </section>
</template>

<style scoped src="../detail.css"></style>
<style scoped>
.repair { margin-bottom: 16px; overflow-wrap: anywhere; }
h3 { font-size: 16px; margin: 16px 0 4px; }
details { border-top: 1px solid var(--line); padding: 10px 0; }
summary { cursor: pointer; font-weight: 600; color: var(--accent); }
fieldset { display: grid; gap: 12px; max-width: 560px; margin-top: 12px; }
.decision { border-left: 3px solid var(--accent); padding: 10px; background: var(--tint); }
p { margin: 8px 0; }
</style>
