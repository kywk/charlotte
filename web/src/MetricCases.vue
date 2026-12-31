<script setup lang="ts">
import { computed, watch } from 'vue'
import { ElButton } from 'element-plus'
import type { Choice } from './api'
import { after, duration, label, punctuality, type Bucket, type MetricCase } from './metrics'
import { time } from './ops'
import { t } from './i18n'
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
  <p v-if="error" role="alert">{{ error }} <ElButton size="small" @click="load">{{ t('app.retry') }}</ElButton></p>
  <p role="status">{{ busy ? t('metrics.loadingCases') : visible ? t('metrics.listed', { shown: visible.length, count }) : '' }}</p>
  <div v-if="visible?.length" class="records" tabindex="0" role="region" :aria-label="t('metrics.cases')">
    <table>
      <thead><tr><th>{{ t('metrics.case') }}</th><th>{{ t('metrics.receivedAt') }}</th><th>{{ t('common.system') }}</th><th>{{ t('common.team') }}</th><th>{{ t('common.firstReply') }}</th><th>{{ t('common.resolution') }}</th><th>{{ t('metrics.time') }}</th><th>{{ t('action.reopen') }}</th><th>{{ t('metrics.linked') }}</th></tr></thead>
      <tbody>
        <tr v-for="row in visible" :key="row.caseId">
          <th scope="row"><RouterLink :to="'/cases/' + encodeURIComponent(row.caseId)">{{ row.number }}</RouterLink></th>
          <td :data-label="t('metrics.receivedAt')">{{ time(row.receivedAt, timeZone) }}</td>
          <td :data-label="t('common.system')">{{ nameOf(systems, row.systemId) }}</td>
          <td :data-label="t('common.team')">{{ nameOf(teams, row.teamId) }}</td>
          <td :data-label="t('common.firstReply')" :class="{ warn: row.firstReply === 'late' }">{{ punctuality[row.firstReply] }}</td>
          <td :data-label="t('common.resolution')" :class="{ warn: row.resolution === 'late' }">{{ punctuality[row.resolution] }}</td>
          <td :data-label="t('metrics.time')">{{ row.handlingMinutes === undefined ? t('metrics.unresolved') : duration(row.handlingMinutes) }}</td>
          <td :data-label="t('action.reopen')">{{ t('metrics.times', { count: row.reopened }) }}</td>
          <td :data-label="t('metrics.linked')">{{ row.incidentIds.length }}</td>
        </tr>
      </tbody>
    </table>
  </div>
  <ElButton v-if="cursor && !bucket" :disabled="busy" @click="more">{{ t('common.more') }}</ElButton>
</template>

<style scoped src="./records.css"></style>
