<script setup lang="ts">
import { nextTick, reactive, useTemplateRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { resource } from './detail'
import { articleStates, audienceText, caution, type Article } from './knowledge'
import { useDetail } from './useDetail'
import { useSession } from './session'

const { id } = defineProps<{ id: string }>()
const emit = defineEmits<{ changed: [] }>()
const session = useSession()
const heading = useTemplateRef('heading')
const review = reactive({ reason: '', deidentified: false })
let opened = ''

const { data, busy, error, notice, savedMessage, reload, save } = useDetail(() => id,
  signal => json<Article>(resource('/knowledge', id), { signal }),
  () => Object.assign(review, { reason: '', deidentified: false }), {
    self_review: '不能審核自己提出的案例，請由其他審核人員處理。',
    invalid_transition: '案例狀態已變更，請重新載入確認。',
    deidentification_required: '核准前請先勾選「已確認去識別化」。',
    400: '請填寫 4,000 字以內的理由。',
  })

watch(data, async value => {
  // What was confirmed must be the text on screen, so a reload asks again.
  review.deidentified = false
  if (!value || opened === value.id) return
  opened = value.id
  await nextTick()
  heading.value?.focus()
})

function decide(decision: 'approve' | 'reject' | 'withdraw') {
  const article = data.value
  if (!article || !review.reason || decision === 'approve' && !review.deidentified) return
  if (decision === 'withdraw' && !window.confirm('確定撤回「' + article.title + '」？撤回後立即無法搜尋，且不能恢復。')) return
  void save(resource('/knowledge', article.id) + '/reviews', {
    decision, reason: review.reason, ...(decision === 'approve' && { deidentified: true }),
  }, article.version, () => {
    review.reason = ''
    emit('changed')
  })
}
</script>

<template>
  <section class="ds-panel" aria-label="案例內容">
    <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
    <p v-if="error" role="alert">{{ error }} <ElButton :disabled="busy" @click="reload()">重新載入</ElButton></p>
    <p v-if="busy && !data" role="status">正在讀取案例…</p>
    <template v-if="data">
      <small>{{ articleStates[data.status] }}</small>
      <h2 ref="heading" tabindex="-1">{{ data.title }}</h2>
      <p class="caution">{{ caution }}</p>
      <dl>
        <dt>症狀</dt><dd>{{ data.symptoms }}</dd>
        <dt>已確認原因</dt><dd>{{ data.confirmedCause }}</dd>
        <dt>解決方式</dt><dd>{{ data.solution }}</dd>
        <dt>分享團隊</dt><dd>{{ audienceText(data.audiences) }}</dd>
        <template v-if="data.expiresAt">
          <dt>審核期限</dt><dd>{{ new Date(data.expiresAt).toLocaleString('zh-TW', { hour12: false }) }}，逾期未審核會自動刪除</dd>
        </template>
        <template v-if="data.reviewedAt">
          <dt>審核時間</dt><dd>{{ new Date(data.reviewedAt).toLocaleString('zh-TW', { hour12: false }) }}</dd>
        </template>
        <template v-if="data.reviewReason"><dt>審核理由</dt><dd>{{ data.reviewReason }}</dd></template>
      </dl>
      <RouterLink v-if="data.caseId" :to="'/cases/' + encodeURIComponent(data.caseId)">查看來源案件</RouterLink>
      <form v-if="session.canReview && ['proposed', 'approved'].includes(data.status)" aria-label="審核案例" @submit.prevent>
        <fieldset :disabled="busy">
          <h3>{{ data.status === 'proposed' ? '審核' : '撤回' }}</h3>
          <label v-if="data.status === 'proposed'">
            <input v-model="review.deidentified" type="checkbox"> 已確認去識別化
          </label>
          <label>理由（必填）<textarea v-model.trim="review.reason" rows="3" maxlength="4000" required /></label>
          <template v-if="data.status === 'proposed'">
            <ElButton type="primary" :disabled="busy || !review.reason || !review.deidentified" @click="decide('approve')">核准分享</ElButton>
            <ElButton :disabled="busy || !review.reason" @click="decide('reject')">駁回</ElButton>
            <p>核准前須確認內容沒有個人資料與可識別的編號。</p>
          </template>
          <ElButton v-else type="danger" plain :disabled="busy || !review.reason" @click="decide('withdraw')">撤回案例</ElButton>
        </fieldset>
      </form>
    </template>
  </section>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.caution { padding: 8px 12px; border-radius: 8px; background: var(--soft); color: var(--muted); }
dl { margin: 0 0 12px; }
dt { margin-top: 12px; color: var(--muted); }
dd { margin: 0; white-space: pre-line; overflow-wrap: anywhere; }
h3 { margin: 24px 0 0; font-size: 15px; }
</style>
