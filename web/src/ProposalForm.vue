<script setup lang="ts">
import { computed } from 'vue'
import { ElButton } from 'element-plus'
import { api } from './api'
import { audiences, type Proposal } from './knowledge'
import { t } from './i18n'
import { useResource } from './useResource'

const proposal = defineModel<Proposal>({ required: true })
const { busy = false } = defineProps<{ busy?: boolean }>()
const emit = defineEmits<{ submit: []; cancel: [] }>()
const { data: teams, error, run } = useResource(api.teams)
const chosen = computed(() => audiences(proposal.value))
</script>

<template>
  <form autocomplete="off" aria-labelledby="proposal" @submit.prevent="emit('submit')">
    <fieldset :disabled="busy">
      <p><strong>{{ t('proposal.privacy') }}</strong>{{ t('proposal.hint') }}</p>
      <label>{{ t('proposal.title') }}<input v-model.trim="proposal.title" maxlength="200" required></label>
      <label>{{ t('article.symptoms') }}<textarea v-model.trim="proposal.symptoms" rows="3" maxlength="4000" required /></label>
      <label>{{ t('article.cause') }}<textarea v-model.trim="proposal.confirmedCause" rows="3" maxlength="4000" required /></label>
      <label>{{ t('article.solution') }}<textarea v-model.trim="proposal.solution" rows="3" maxlength="4000" required /></label>
      <fieldset class="share">
        <legend>{{ t('article.teams') }}</legend>
        <label><input v-model="proposal.everyone" type="checkbox"> {{ t('article.everyone') }}</label>
        <template v-if="!proposal.everyone">
          <label v-for="team in teams" :key="team.id"><input v-model="proposal.teams" type="checkbox" :value="team.id"> {{ team.name }}</label>
          <p v-if="error" role="alert">{{ error }} <ElButton @click="run()">{{ t('app.reload') }}</ElButton></p>
          <label class="others">{{ t('proposal.others') }}<input v-model="proposal.others"></label>
        </template>
      </fieldset>
      <p v-if="!chosen.length">{{ t('proposal.noTeam') }}</p>
      <ElButton type="primary" native-type="submit" :disabled="busy || !chosen.length">{{ t('proposal.submit') }}</ElButton>
      <ElButton :disabled="busy" @click="emit('cancel')">{{ t('common.cancel') }}</ElButton>
    </fieldset>
  </form>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.share { margin: 12px 0; }
.share legend { padding: 0; font-weight: 600; }
.share label { margin: 6px 0; font-weight: 400; }
</style>
