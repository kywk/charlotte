<script setup lang="ts">
import { ElButton } from 'element-plus'
import type { RetryDraft } from './useRetry'

const draft = defineModel<RetryDraft>({ required: true })
defineProps<{ busy: boolean; gaps: string[]; runId?: string }>()
const emit = defineEmits<{ submit: [] }>()
</script>

<template>
  <form @submit.prevent="emit('submit')">
    <fieldset :disabled="busy">
      <label>缺漏來源
        <select v-model="draft.sourceId" required @change="draft.runId = runId || ''">
          <option value="">選擇重試來源</option>
          <option v-for="source in gaps" :key="source" :value="source">{{ source }}</option>
        </select>
      </label>
      <label>重試原因<textarea v-model.trim="draft.reason" required /></label>
      <ElButton native-type="submit" :disabled="busy || !draft.sourceId || !draft.reason">重試指定來源</ElButton>
    </fieldset>
  </form>
</template>

<style scoped src="../detail.css"></style>
