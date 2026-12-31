<script setup lang="ts">
import { ElButton } from 'element-plus'
import { actions, type Action } from '../detail'
import { t } from '../i18n'
import { assigns, type ActionDraft } from './useCaseAction'

const draft = defineModel<ActionDraft>({ required: true })
defineProps<{ available: Action[]; busy: boolean }>()
const emit = defineEmits<{ submit: [] }>()
</script>

<template>
  <section class="ds-panel">
    <h2>{{ t('action.title') }}</h2>
    <form @submit.prevent="emit('submit')">
      <fieldset :disabled="busy">
        <p v-if="draft.action && !available.includes(draft.action)" role="alert">{{ t('action.gone') }}</p>
        <label>{{ t('action.label') }}<select v-model="draft.action" required>
          <option value="">{{ t('action.choose') }}</option>
          <option v-for="key in available" :key="key" :value="key">{{ actions[key] }}</option>
        </select></label>
        <template v-if="assigns(draft.action)">
          <label>{{ t('action.team') }}<input v-model.trim="draft.teamId" required /></label>
          <label>{{ t('action.owner') }}<input v-model.trim="draft.ownerId" /></label>
        </template>
        <label v-if="draft.action === 'reprioritize'">{{ t('common.priority') }}<select v-model="draft.priority">
          <option v-for="n in 4" :key="n">P{{ n }}</option>
        </select></label>
        <label>{{ t('action.reason') }}<textarea v-model.trim="draft.reason" :required="['close','reopen','return'].includes(draft.action)" /></label>
        <ElButton type="primary" native-type="submit" :disabled="busy || !draft.action || !available.includes(draft.action)">{{ t('action.submit') }}</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
