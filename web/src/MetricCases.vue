<script setup lang="ts">
import { computed, watch } from 'vue'
import { ElButton } from 'element-plus'
import type { Choice } from './api'
import { after, duration, label, punctuality, type Bucket, type MetricCase } from './metrics'
import { time } from './ops'
import { useFeed } from './useFeed'

const props = defineProps<{
  query: { from: string; to: string; bucket: Bucket; systemId: string; teamId: string }
  /** Limits the list to one bucket. Empty lists the whole range. */
  bucket: string
  count: number
  timeZone: string
  systems: Choice[]
  teams: Choice[]
}>()
const { rows, cursor, busy, error, search, more } = useFeed<MetricCase>('/metrics/cases')
const visible = computed(() => props.bucket ? rows.value?.filter(row => row.bucket === props.bucket) : rows.value)
const nameOf = (items: Choice[], id?: string) => items.find(item => item.id === id)?.name ?? id ?? '—'

async function load() {
  const { query, bucket } = props
  if (!bucket) return search({ ...query })
  // The site's time zone decides where a bucket starts, so read a day more on
  // each side and keep the cases that the server put in this bucket.
  const day = 86400000
  const from = Math.max(Date.parse(query.from), Date.parse(bucket) - day)
  const to = Math.min(Date.parse(query.to), Date.parse(after(bucket, query.bucket)) + day)
  await search({ ...query, from: new Date(from).toISOString(), to: new Date(to).toISOString(), limit: '200' })
  while (cursor.value && !error.value && props.bucket === bucket && props.query === query) await more()
}
watch(() => [props.query, props.bucket], load, { immediate: true })
</script>

<template>
  <p v-if="error" role="alert">{{ error }} <ElButton size="small" @click="load">重試</ElButton></p>
  <p role="status">{{ busy ? '正在讀取明細…' : visible ? '已列出 ' + visible.length + ' 件，共 ' + count + ' 件' : '' }}</p>
  <div v-if="visible?.length" class="records" tabindex="0" role="region" aria-label="案件明細">
    <table>
      <thead><tr><th>案件</th><th>受理時間</th><th>系統</th><th>團隊</th><th>首次回應</th><th>處理</th><th>處理時間</th><th>重開</th><th>關聯異常</th></tr></thead>
      <tbody>
        <tr v-for="row in visible" :key="row.caseId">
          <th scope="row"><RouterLink :to="'/cases/' + encodeURIComponent(row.caseId)">{{ row.number }}</RouterLink></th>
          <td data-label="受理時間">{{ time(row.receivedAt, timeZone) }}</td>
          <td data-label="系統">{{ nameOf(systems, row.systemId) }}</td>
          <td data-label="團隊">{{ nameOf(teams, row.teamId) }}</td>
          <td data-label="首次回應" :class="{ warn: row.firstReply === 'late' }">{{ punctuality[row.firstReply] }}</td>
          <td data-label="處理" :class="{ warn: row.resolution === 'late' }">{{ punctuality[row.resolution] }}</td>
          <td data-label="處理時間">{{ row.handlingMinutes === undefined ? '尚未解決' : duration(row.handlingMinutes) }}</td>
          <td data-label="重開">{{ row.reopened }} 次</td>
          <td data-label="關聯異常">{{ row.incidentIds.length }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <ElButton v-if="cursor && !bucket" :disabled="busy" @click="more">載入更多</ElButton>
</template>

<style scoped src="./records.css"></style>
