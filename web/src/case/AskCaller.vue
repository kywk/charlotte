<script setup lang="ts">
import { computed } from 'vue'
import { ElButton } from 'element-plus'
import type { Clues } from '../detail'
import type { SupplementDraft } from './useSupplement'

const props = defineProps<{ clues?: Clues; questions?: string[]; draft: SupplementDraft; busy: boolean; waiting: boolean }>()
const emit = defineEmits<{ submit: [] }>()
const prompts = computed(() => {
  const answered = props.clues ?? {}
  const items: { key: keyof Clues; text: string }[] = []
  if (!answered.occurredAt) items.push({ key: 'occurredAt', text: '大約在什麼時間操作？' })
  if (!answered.errorCode && !answered.tracePrefix) items.push({ key: 'errorCode', text: '畫面上的錯誤代碼是什麼？' })
  if (!answered.traceId) items.push({ key: 'traceId', text: '有完整追蹤碼嗎？' })
  return items
})
const ready = computed(() => {
  const values = { ...props.clues, ...props.draft.clues }
  return Object.values(props.draft.clues).some(Boolean) &&
    (values.traceId || (values.occurredAt && (values.tracePrefix || values.errorCode)))
})
function submit() {
  if (!ready.value || props.busy || props.draft.candidateId) return
  if (!props.draft.reason.trim()) props.draft.reason = '依來電者補充的操作資訊繼續調查'
  emit('submit')
}
</script>

<template>
  <section v-if="questions?.length || waiting" aria-label="詢問報案人" class="ask">
    <h2>{{ questions?.length ? 'AI 建議追問' : '補齊調查線索' }}</h2>
    <p v-for="q in questions" :key="q">待補問　{{ q }}</p>
    <form @submit.prevent="submit">
      <fieldset :disabled="busy || !!draft.candidateId">
        <p v-if="waiting">系統提示　完整追蹤碼即可查詢，或提供操作時間搭配錯誤碼或追蹤碼前綴。</p>
        <p v-else>核對後再補件。只記錄與操作有關的資訊，請勿索取密碼或驗證碼。</p>
        <div class="answers">
          <label v-for="prompt in prompts" :key="prompt.key">{{ prompt.text }}
            <input v-model.trim="draft.clues[prompt.key]" :type="prompt.key === 'occurredAt' ? 'datetime-local' : 'text'" />
          </label>
          <label v-if="questions?.length">來電者的回答<input v-model.trim="draft.clues.callerAnswer" maxlength="300" /></label>
        </div>
        <ElButton type="primary" native-type="submit" :disabled="!ready">確認補件並繼續調查</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
<style scoped>
.ask { margin-bottom: 16px; }
.answers { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,220px),1fr)); gap: 12px; margin-bottom: 12px; }
</style>
