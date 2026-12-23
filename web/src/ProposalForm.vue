<script setup lang="ts">
import { computed } from 'vue'
import { ElButton } from 'element-plus'
import { api } from './api'
import { audiences, type Proposal } from './knowledge'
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
      <p><strong>請勿填入個人資料，也不要貼上 AI 推測。</strong>只寫已由人員查證的內容，送出後由審核人員確認。</p>
      <label>標題<input v-model.trim="proposal.title" maxlength="200" required></label>
      <label>症狀<textarea v-model.trim="proposal.symptoms" rows="3" maxlength="4000" required /></label>
      <label>已確認原因<textarea v-model.trim="proposal.confirmedCause" rows="3" maxlength="4000" required /></label>
      <label>解決方式<textarea v-model.trim="proposal.solution" rows="3" maxlength="4000" required /></label>
      <fieldset class="share">
        <legend>分享團隊</legend>
        <label><input v-model="proposal.everyone" type="checkbox"> 租戶內所有承辦團隊</label>
        <template v-if="!proposal.everyone">
          <label v-for="team in teams" :key="team.id"><input v-model="proposal.teams" type="checkbox" :value="team.id"> {{ team.name }}</label>
          <p v-if="error" role="alert">{{ error }} <ElButton @click="run()">重新載入</ElButton></p>
          <label class="others">其他團隊代碼（選填，以逗號分隔）<input v-model="proposal.others"></label>
        </template>
      </fieldset>
      <p v-if="!chosen.length">請至少選擇一個分享團隊。</p>
      <ElButton type="primary" native-type="submit" :disabled="busy || !chosen.length">送出審核</ElButton>
      <ElButton :disabled="busy" @click="emit('cancel')">取消</ElButton>
    </fieldset>
  </form>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.share { margin: 12px 0; }
.share legend { padding: 0; font-weight: 600; }
.share label { margin: 6px 0; font-weight: 400; }
</style>
