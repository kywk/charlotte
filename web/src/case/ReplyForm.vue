<script setup lang="ts">
import { ElButton } from 'element-plus'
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
    <h2 id="reply" tabindex="-1">客服回覆</h2>
    <template v-if="suggestion">
      <p>建議回覆草稿，尚未送出　{{ suggestion }}</p>
      <ElButton :disabled="busy || !!draft.body.trim()" @click="emit('suggest')">帶入建議回覆</ElButton>
      <p v-if="draft.body.trim()">已有回覆內容，清空後才能帶入建議。</p>
    </template>
    <form @submit.prevent="emit('submit')">
      <fieldset :disabled="busy">
        <label>實際回覆內容<textarea v-model="draft.body" rows="5" required @input="draft.confirmed = false" /></label>
        <label>聯絡管道<select v-model="draft.channel" @change="draft.confirmed = false">
          <option value="phone">電話</option><option value="email">電子郵件</option>
          <option value="external">外部系統</option><option value="in_person">當面</option>
        </select></label>
        <label>實際聯絡時間<input v-model="draft.contactedAt" type="datetime-local" step="any" required @input="draft.confirmed = false" /></label>
        <ElButton @click="useCurrentTime">帶入目前時間</ElButton>
        <label><input v-model="draft.confirmed" type="checkbox" required /> 已實際聯絡並確認回覆內容</label>
        <ElButton type="primary" native-type="submit" :disabled="busy || !draft.confirmed || !draft.body.trim()">記錄回覆</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
