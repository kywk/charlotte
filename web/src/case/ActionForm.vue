<script setup lang="ts">
import { ElButton } from 'element-plus'
import { actions, type Action } from '../detail'
import { assigns, type ActionDraft } from './useCaseAction'

const draft = defineModel<ActionDraft>({ required: true })
defineProps<{ available: Action[]; busy: boolean }>()
const emit = defineEmits<{ submit: [] }>()
</script>

<template>
  <section class="ds-panel">
    <h2>案件操作</h2>
    <form @submit.prevent="emit('submit')">
      <fieldset :disabled="busy">
        <p v-if="draft.action && !available.includes(draft.action)" role="alert">原操作已無法執行，請重新選擇。</p>
        <label>操作<select v-model="draft.action" required>
          <option value="">選擇操作</option>
          <option v-for="key in available" :key="key" :value="key">{{ actions[key] }}</option>
        </select></label>
        <template v-if="assigns(draft.action)">
          <label>團隊代碼<input v-model.trim="draft.teamId" required /></label>
          <label>承辦人識別碼（選填）<input v-model.trim="draft.ownerId" /></label>
        </template>
        <label v-if="draft.action === 'reprioritize'">優先級<select v-model="draft.priority">
          <option v-for="n in 4" :key="n">P{{ n }}</option>
        </select></label>
        <label>原因或處理結果<textarea v-model.trim="draft.reason" :required="['close','reopen','return'].includes(draft.action)" /></label>
        <ElButton type="primary" native-type="submit" :disabled="busy || !draft.action || !available.includes(draft.action)">確認操作</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
