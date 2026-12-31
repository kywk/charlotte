<script setup lang="ts">
import { reactive, shallowRef, triggerRef } from 'vue'
import { ElButton } from 'element-plus'
import { HttpError, outage } from './api'
import { write } from './desk'
import { channels, deliveryStates, noticeKinds, outcomes, time, type Delivery } from './ops'
import { t, useMessage } from './i18n'
import { useFeed } from './useFeed'

const filters = reactive({ state: '', channel: '' })
const { rows, cursor, busy, error, search, more } = useFeed<Delivery>('/deliveries')
const retrying = shallowRef('')
const notice = useMessage()
const failed = useMessage()

function load() {
  notice.value = failed.value = ''
  void search(filters)
}

function reason(item: Delivery) {
  if (item.state === 'cancelled') return t('deliveries.outcome.cancelled')
  const last = item.attempts.at(-1)
  return item.state === 'failed' && !last ? t('deliveries.outcome.none') : ''
}
const outcome = (code?: string) => code ? outcomes[code] ?? t('deliveries.outcome.other', { code }) : t('deliveries.outcome.pending')

async function retry(item: Delivery) {
  if (retrying.value) return
  retrying.value = item.id
  notice.value = failed.value = ''
  try {
    Object.assign(item, await write<Delivery>('/deliveries/' + encodeURIComponent(item.id) + '/retry', {}, AbortSignal.timeout(15000)))
    triggerRef(rows)
    notice.value = () => t('deliveries.queued')
  } catch (cause) {
    const status = cause instanceof HttpError ? cause.status : 0
    failed.value = () => status === 409 ? t('deliveries.stale')
      : status === 403 ? t('deliveries.denied') : t('deliveries.unknown', { outage: outage(cause) })
  } finally {
    retrying.value = ''
  }
}
load()
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">{{ t('nav.deliveries') }}</h1></div>
  <section class="ds-panel desk">
    <form @submit.prevent="load">
      <fieldset :disabled="busy" class="filters">
        <label>{{ t('deliveries.state') }}<select v-model="filters.state">
          <option value="">{{ t('common.all') }}</option><option v-for="(name, key) in deliveryStates" :key="key" :value="key">{{ name }}</option>
        </select></label>
        <label>{{ t('deliveries.channel') }}<select v-model="filters.channel">
          <option value="">{{ t('common.all') }}</option><option v-for="(name, key) in channels" :key="key" :value="key">{{ name }}</option>
        </select></label>
        <ElButton native-type="submit">{{ t('common.query') }}</ElButton>
      </fieldset>
    </form>
    <p role="status">{{ notice }}</p>
    <p v-if="failed || error" role="alert">{{ failed || error }}</p>
    <p v-if="busy && !rows" role="status">{{ t('deliveries.loading') }}</p>
    <p v-else-if="rows && !rows.length">{{ t('deliveries.empty') }}</p>
    <div v-if="rows?.length" class="records" tabindex="0" role="region" :aria-label="t('nav.deliveries')">
      <table>
        <thead><tr><th>{{ t('nav.notifications') }}</th><th>{{ t('deliveries.recipient') }}</th><th>{{ t('deliveries.channel') }}</th><th>{{ t('deliveries.state') }}</th><th>{{ t('deliveries.attempts') }}</th></tr></thead>
        <tbody>
          <tr v-for="item in rows" :key="item.id">
            <th scope="row">{{ noticeKinds[item.kind] }}<div class="sub">{{ t('deliveries.updated', { at: time(item.updatedAt) }) }}</div></th>
            <td :data-label="t('deliveries.recipient')">{{ item.recipientId }}</td>
            <td :data-label="t('deliveries.channel')">{{ channels[item.channel] }}<template v-if="item.destination"> · {{ item.destination }}</template></td>
            <td :data-label="t('deliveries.state')">
              <strong :class="{ warn: item.state === 'failed' }">{{ deliveryStates[item.state] }}</strong>
              <div v-if="reason(item)">{{ reason(item) }}</div>
              <ElButton v-if="item.state === 'failed' && item.channel !== 'inbox'" size="small" :disabled="!!retrying"
                :aria-label="t('deliveries.retryNamed', { id: item.recipientId, kind: noticeKinds[item.kind] })" @click="retry(item)">{{ t('app.retry') }}</ElButton>
            </td>
            <td :data-label="t('deliveries.attempts')">
              <ol v-if="item.attempts.length">
                <li v-for="attempt in item.attempts" :key="attempt.at">{{ time(attempt.at) }}　{{ outcome(attempt.outcome) }}</li>
              </ol>
              <template v-else>{{ item.channel === 'inbox' ? t('deliveries.inbox') : t('deliveries.untried') }}</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ElButton v-if="cursor" :disabled="busy" @click="more">{{ t('common.more') }}</ElButton>
    <p class="sub">{{ t('deliveries.note') }}</p>
  </section>
</template>

<style scoped src="./records.css"></style>
<style scoped>
ol { margin: 0; padding-left: 20px; }
</style>
