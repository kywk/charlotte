<script setup lang="ts">
import { computed } from 'vue'
import { ElButton } from 'element-plus'
import type { Clues } from '../detail'
import { t } from '../i18n'
import type { SupplementDraft } from './useSupplement'

const props = defineProps<{ clues?: Clues; questions?: string[]; draft: SupplementDraft; busy: boolean; waiting: boolean }>()
const emit = defineEmits<{ submit: [] }>()
const prompts = computed(() => {
  const answered = props.clues ?? {}
  const items: { key: keyof Clues; text: string }[] = []
  if (!answered.occurredAt) items.push({ key: 'occurredAt', text: t('ask.when') })
  if (!answered.errorCode && !answered.tracePrefix) items.push({ key: 'errorCode', text: t('ask.code') })
  if (!answered.traceId) items.push({ key: 'traceId', text: t('ask.trace') })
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
  <section v-if="questions?.length || waiting" :aria-label="t('ask.region')" class="ds-panel ask">
    <h2>{{ questions?.length ? t('ask.ai') : t('ask.clues') }}</h2>
    <p v-for="q in questions" :key="q">{{ t('ask.question', { q }) }}</p>
    <form @submit.prevent="submit">
      <fieldset :disabled="busy || !!draft.candidateId">
        <p v-if="waiting">{{ t('ask.hintWaiting') }}</p>
        <p v-else>{{ t('ask.hintSafe') }}</p>
        <div class="answers">
          <label v-for="prompt in prompts" :key="prompt.key">{{ prompt.text }}
            <input v-model.trim="draft.clues[prompt.key]" :type="prompt.key === 'occurredAt' ? 'datetime-local' : 'text'" />
          </label>
          <label v-if="questions?.length">{{ t('ask.answer') }}<input v-model.trim="draft.clues.callerAnswer" maxlength="300" /></label>
        </div>
        <ElButton type="primary" native-type="submit" :disabled="!ready">{{ t('ask.submit') }}</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
<style scoped>
.answers { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,220px),1fr)); gap: 12px; margin-bottom: 12px; }
</style>
