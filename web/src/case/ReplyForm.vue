<script setup lang="ts">
import { ElButton } from 'element-plus'
import { t } from '../i18n'
import type { ReplyDraft } from './useReply'

const draft = defineModel<ReplyDraft>({ required: true })
defineProps<{ busy: boolean; suggestion?: string }>()
const emit = defineEmits<{ submit: []; suggest: [] }>()

function useCurrentTime() {
  const now = new Date()
  draft.value.contactedAt = new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 23)
  draft.value.confirmed = false
}
</script>

<template>
  <section class="ds-panel">
    <h2 id="reply" tabindex="-1">{{ t('reply.title') }}</h2>
    <template v-if="suggestion">
      <p>{{ t('reply.suggestion', { text: suggestion }) }}</p>
      <ElButton :disabled="busy || !!draft.body.trim()" @click="emit('suggest')">{{ t('reply.use') }}</ElButton>
      <p v-if="draft.body.trim()">{{ t('reply.occupied') }}</p>
    </template>
    <form @submit.prevent="emit('submit')">
      <fieldset :disabled="busy">
        <label>{{ t('reply.body') }}<textarea v-model="draft.body" rows="5" required @input="draft.confirmed = false" /></label>
        <label>{{ t('reply.channel') }}<select v-model="draft.channel" @change="draft.confirmed = false">
          <option value="phone">{{ t('reply.phone') }}</option><option value="email">{{ t('reply.email') }}</option>
          <option value="external">{{ t('reply.external') }}</option><option value="in_person">{{ t('reply.person') }}</option>
        </select></label>
        <label>{{ t('reply.at') }}<input v-model="draft.contactedAt" type="datetime-local" step="any" required @input="draft.confirmed = false" /></label>
        <ElButton @click="useCurrentTime">{{ t('reply.now') }}</ElButton>
        <label><input v-model="draft.confirmed" type="checkbox" required /> {{ t('reply.confirmed') }}</label>
        <ElButton type="primary" native-type="submit" :disabled="busy || !draft.confirmed || !draft.body.trim()">{{ t('reply.submit') }}</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
