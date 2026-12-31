<script setup lang="ts">
import { reactive, shallowRef, triggerRef } from 'vue'
import { ElButton } from 'element-plus'
import { HttpError, outage } from './api'
import { write } from './desk'
import { channels, deliveryStates, noticeKinds, outcomes, time, type Delivery } from './ops'
import { useFeed } from './useFeed'

const filters = reactive({ state: '', channel: '' })
const { rows, cursor, busy, error, search, more } = useFeed<Delivery>('/deliveries')
const retrying = shallowRef('')
const notice = shallowRef('')
const failed = shallowRef('')

function load() {
  notice.value = failed.value = ''
  void search(filters)
}

function reason(item: Delivery) {
  if (item.state === 'cancelled') return '送出前已不符合條件，因此沒有送出'
  const last = item.attempts.at(-1)
  return item.state === 'failed' && !last ? '沒有送出紀錄' : ''
}
const outcome = (code?: string) => code ? outcomes[code] ?? '其他結果（' + code + '）' : '尚無結果'

async function retry(item: Delivery) {
  if (retrying.value) return
  retrying.value = item.id
  notice.value = failed.value = ''
  try {
    Object.assign(item, await write<Delivery>('/deliveries/' + encodeURIComponent(item.id) + '/retry', {}, AbortSignal.timeout(15000)))
    triggerRef(rows)
    notice.value = '已排入重試。稍後重新查詢即可查看結果。'
  } catch (cause) {
    const status = cause instanceof HttpError ? cause.status : 0
    failed.value = status === 409 ? '這筆投遞的狀態已變更，請重新查詢。'
      : status === 403 ? '目前的權限不能重試投遞。' : outage(cause) + '無法確認是否已排入重試，請重新查詢。'
  } finally {
    retrying.value = ''
  }
}
load()
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">投遞紀錄</h1></div>
  <section class="ds-panel desk">
    <form @submit.prevent="load">
      <fieldset :disabled="busy" class="filters">
        <label>狀態<select v-model="filters.state">
          <option value="">全部</option><option v-for="(name, key) in deliveryStates" :key="key" :value="key">{{ name }}</option>
        </select></label>
        <label>管道<select v-model="filters.channel">
          <option value="">全部</option><option v-for="(name, key) in channels" :key="key" :value="key">{{ name }}</option>
        </select></label>
        <ElButton native-type="submit">查詢</ElButton>
      </fieldset>
    </form>
    <p role="status">{{ notice }}</p>
    <p v-if="failed || error" role="alert">{{ failed || error }}</p>
    <p v-if="busy && !rows" role="status">正在讀取投遞紀錄…</p>
    <p v-else-if="rows && !rows.length">沒有符合條件的投遞紀錄。</p>
    <div v-if="rows?.length" class="records" tabindex="0" role="region" aria-label="投遞紀錄">
      <table>
        <thead><tr><th>通知</th><th>收件人</th><th>管道</th><th>狀態</th><th>每次嘗試</th></tr></thead>
        <tbody>
          <tr v-for="item in rows" :key="item.id">
            <th scope="row">{{ noticeKinds[item.kind] }}<div class="sub">更新於 {{ time(item.updatedAt) }}</div></th>
            <td data-label="收件人">{{ item.recipientId }}</td>
            <td data-label="管道">{{ channels[item.channel] }}<template v-if="item.destination"> · {{ item.destination }}</template></td>
            <td data-label="狀態">
              <strong :class="{ warn: item.state === 'failed' }">{{ deliveryStates[item.state] }}</strong>
              <div v-if="reason(item)">{{ reason(item) }}</div>
              <ElButton v-if="item.state === 'failed' && item.channel !== 'inbox'" size="small" :disabled="!!retrying"
                :aria-label="'重試寄給 ' + item.recipientId + ' 的「' + noticeKinds[item.kind] + '」'" @click="retry(item)">重試</ElButton>
            </td>
            <td data-label="每次嘗試">
              <ol v-if="item.attempts.length">
                <li v-for="attempt in item.attempts" :key="attempt.at">{{ time(attempt.at) }}　{{ outcome(attempt.outcome) }}</li>
              </ol>
              <template v-else>{{ item.channel === 'inbox' ? '站內通知不需外送' : '尚未嘗試' }}</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ElButton v-if="cursor" :disabled="busy" @click="more">載入更多</ElButton>
    <p class="sub">暫時失敗會自動重試，最多 5 次。重試前會再次確認目的地仍獲核准，且收件人仍可查看案件。</p>
  </section>
</template>

<style scoped src="./records.css"></style>
<style scoped>
ol { margin: 0; padding-left: 20px; }
</style>
