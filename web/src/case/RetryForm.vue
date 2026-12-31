<script setup lang="ts">
import { ElButton } from 'element-plus'
import { t } from '../i18n'
import type { RetryDraft } from './useRetry'

const draft = defineModel<RetryDraft>({ required: true })
defineProps<{ busy: boolean; gaps: string[]; runId?: string }>()
const emit = defineEmits<{ submit: [] }>()
</script>

<template>
  <form @submit.prevent="emit('submit')">
    <fieldset :disabled="busy">
      <label>{{ t('retry.title') }}
        <select v-model="draft.sourceId" required @change="draft.runId = runId || ''">
          <option value="">{{ t('retry.source') }}</option>
          <option v-for="source in gaps" :key="source" :value="source">{{ source }}</option>
        </select>
      </label>
      <label>{{ t('retry.reason') }}<textarea v-model.trim="draft.reason" required /></label>
      <ElButton native-type="submit" :disabled="busy || !draft.sourceId || !draft.reason">{{ t('retry.submit') }}</ElButton>
    </fieldset>
  </form>
</template>

<style scoped src="../detail.css"></style>
