<script setup lang="ts">
import { nextTick, reactive, useTemplateRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { resource } from './detail'
import { exact } from './clock'
import { articleStates, audienceText, type Article } from './knowledge'
import { useDetail } from './useDetail'
import { t } from './i18n'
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
    get self_review() { return t('article.error.selfReview') },
    get invalid_transition() { return t('article.error.transition') },
    get deidentification_required() { return t('article.error.deidentify') },
    get 400() { return t('article.error.reason') },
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
  if (decision === 'withdraw' && !window.confirm(t('article.withdrawConfirm', { title: article.title }))) return
  void save(resource('/knowledge', article.id) + '/reviews', {
    decision, reason: review.reason, ...(decision === 'approve' && { deidentified: true }),
  }, article.version, () => {
    review.reason = ''
    emit('changed')
  })
}
</script>

<template>
  <section class="ds-panel" :aria-label="t('article.region')">
    <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
    <p v-if="error" role="alert">{{ error }} <ElButton :disabled="busy" @click="reload()">{{ t('app.reload') }}</ElButton></p>
    <p v-if="busy && !data" role="status">{{ t('article.loading') }}</p>
    <template v-if="data">
      <small>{{ articleStates[data.status] }}</small>
      <h2 ref="heading" tabindex="-1">{{ data.title }}</h2>
      <p class="caution">{{ t('article.caution') }}</p>
      <dl>
        <dt>{{ t('article.symptoms') }}</dt><dd>{{ data.symptoms }}</dd>
        <dt>{{ t('article.cause') }}</dt><dd>{{ data.confirmedCause }}</dd>
        <dt>{{ t('article.solution') }}</dt><dd>{{ data.solution }}</dd>
        <dt>{{ t('article.teams') }}</dt><dd>{{ audienceText(data.audiences) }}</dd>
        <template v-if="data.expiresAt">
          <dt>{{ t('article.deadline') }}</dt><dd>{{ t('article.deadlineAt', { at: exact(data.expiresAt) }) }}</dd>
        </template>
        <template v-if="data.reviewedAt">
          <dt>{{ t('article.reviewedAt') }}</dt><dd>{{ exact(data.reviewedAt) }}</dd>
        </template>
        <template v-if="data.reviewReason"><dt>{{ t('article.reviewReason') }}</dt><dd>{{ data.reviewReason }}</dd></template>
      </dl>
      <RouterLink v-if="data.caseId" :to="'/cases/' + encodeURIComponent(data.caseId)">{{ t('article.source') }}</RouterLink>
      <form v-if="session.canReview && ['proposed', 'approved'].includes(data.status)" :aria-label="t('article.review')" @submit.prevent>
        <fieldset :disabled="busy">
          <h3>{{ data.status === 'proposed' ? t('article.reviewHeading') : t('article.withdraw') }}</h3>
          <label v-if="data.status === 'proposed'">
            <input v-model="review.deidentified" type="checkbox"> {{ t('article.deidentified') }}
          </label>
          <label>{{ t('article.reason') }}<textarea v-model.trim="review.reason" rows="3" maxlength="4000" required /></label>
          <template v-if="data.status === 'proposed'">
            <ElButton type="primary" :disabled="busy || !review.reason || !review.deidentified" @click="decide('approve')">{{ t('article.approve') }}</ElButton>
            <ElButton :disabled="busy || !review.reason" @click="decide('reject')">{{ t('article.reject') }}</ElButton>
            <p>{{ t('article.approveHint') }}</p>
          </template>
          <ElButton v-else type="danger" plain :disabled="busy || !review.reason" @click="decide('withdraw')">{{ t('article.withdrawAction') }}</ElButton>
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
