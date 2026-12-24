<script setup lang="ts">
import { computed, nextTick, reactive, shallowRef, useTemplateRef } from 'vue'
import { ElButton } from 'element-plus'
import { api, json } from './api'
import MetricCases from './MetricCases.vue'
import TrendChart from './TrendChart.vue'
import { after, average, axis, buckets, byBucket, duration, label, none, percent, shownPercent, total, type Bucket, type Metric, type MetricPage, type Span } from './metrics'
import { useResource } from './useResource'

const filters = reactive({ systemId: '', teamId: '', days: '30', from: '', to: '', bucket: 'day' as Bucket })
const wrong = shallowRef('')
const chosen = shallowRef('')
const heading = useTemplateRef('heading')

async function load(signal: AbortSignal) {
  const { systemId, teamId, bucket, days } = filters
  // The site decides when a day starts, so only days and dates are sent.
  const span = days ? { days } : { from: filters.from, to: after(filters.to, 'day') }
  const rows: Metric[] = []
  let cursor = ''
  let page: MetricPage
  do {
    const search = new URLSearchParams(Object.entries({ systemId, teamId, bucket, ...span, limit: '200', cursor }).filter(([, value]) => value))
    page = await json<MetricPage>('/metrics?' + search, { signal })
    rows.push(...page.items)
    cursor = page.nextCursor ?? ''
  } while (cursor)
  // The details get the instants that the totals used, so they add up.
  const { from, to, timeZone } = page
  const query = { systemId, teamId, bucket, from, to }
  const spans = byBucket(rows)
  const keys = axis([...spans.keys()], bucket, new Date(from), new Date(to), timeZone)
  return { paging: page.paging, query, timeZone, spans, keys, labels: keys.map(key => label(key, bucket)), all: total(spans.values()) }
}
const { data, busy, error, run } = useResource(load)
const { data: scope, error: scopeError } = useResource(async signal => {
  const [systems, teams] = await Promise.all([api.systems(signal), api.teams(signal)])
  return { systems, teams }
})

function submit() {
  const days = filters.days ? 1 : (Date.parse(filters.to) - Date.parse(filters.from)) / 86400000 + 1
  wrong.value = days < 1 ? '結束日期不可早於起始日期。' : days > 366 ? '期間不可超過 366 天。' : ''
  if (wrong.value) return
  chosen.value = ''
  void run()
}

const values = (read: (span: Span) => number | undefined, missing?: number) =>
  data.value!.keys.map(key => {
    const span = data.value!.spans.get(key)
    return span ? read(span) : missing
  })
const charts = computed(() => data.value && [
  { title: '案件與異常數', format: (n: number) => n.toLocaleString(), series: [
    { name: '案件', color: 'var(--series-1)', values: values(s => s.cases, 0) },
    { name: '異常', color: 'var(--series-2)', values: values(s => s.incidents, 0) }] },
  { title: '按時率', format: (n: number) => shownPercent(n), max: 100, series: [
    { name: '首次回應', color: 'var(--series-3)', values: values(s => percent(s.first)) },
    { name: '處理', color: 'var(--series-4)', values: values(s => percent(s.resolution)) }] },
  { title: '平均處理時間', format: (n: number) => n < 600 ? Math.round(n) + ' 分' : Math.round(n / 60).toLocaleString() + ' 時', series: [
    { name: '平均處理時間', color: 'var(--series-4)', values: values(average) }] },
  { title: '重開次數', format: (n: number) => n.toLocaleString(), series: [
    { name: '重開次數', color: 'var(--series-4)', values: values(s => s.reopened, 0) }] },
])
const rows = computed(() => data.value ? data.value.keys.flatMap((key, i) => {
  const span = data.value!.spans.get(key)
  return span ? [{ key, name: data.value!.labels[i]!, span }] : []
}).reverse() : [])
const rate = (value: Span['first']) => value.eligible ? shownPercent(percent(value)!) + '（' + value.onTime + '／' + value.eligible + '）' : none
const mean = (span: Span) => span.resolved ? duration(average(span)!) : none

async function show(key: string) {
  chosen.value = key
  await nextTick()
  heading.value?.focus()
}
</script>

<template>
  <small>METRICS</small>
  <h1>統計</h1>
  <section class="desk">
    <form @submit.prevent="submit">
      <fieldset :disabled="busy" class="filters">
        <label>期間<select v-model="filters.days">
          <option value="7">最近 7 天</option><option value="30">最近 30 天</option><option value="90">最近 90 天</option><option value="">自訂</option>
        </select></label>
        <template v-if="!filters.days">
          <label>起始日期<input v-model="filters.from" type="date" required></label>
          <label>結束日期<input v-model="filters.to" type="date" required></label>
        </template>
        <label>區間<select v-model="filters.bucket"><option v-for="(name, key) in buckets" :key="key" :value="key">{{ name }}</option></select></label>
        <label>系統<select v-model="filters.systemId">
          <option value="">全部</option><option v-for="item in scope?.systems" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select></label>
        <label>團隊<select v-model="filters.teamId">
          <option value="">全部</option><option v-for="item in scope?.teams" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select></label>
        <ElButton type="primary" native-type="submit">查詢</ElButton>
      </fieldset>
    </form>
    <p v-if="wrong || error || scopeError" role="alert">{{ wrong || error || '無法讀取系統與團隊，請重新整理頁面。' }}</p>
    <p class="sub">依受理時間計入，只含你可查看的系統與團隊。日期與區間都以站點時區<template v-if="data">（{{ data.timeZone }}）</template>劃分。</p>
    <p v-if="busy" role="status">正在計算…</p>
  </section>
  <div v-if="data" :class="{ stale: busy }">
    <section v-if="data.paging">
      <h2>值班通報</h2>
      <p>正確 {{ data.paging.correct }} · 錯派 {{ data.paging.wrong }} · 未裁定 {{ data.paging.undecided }} · 未投遞 {{ data.paging.unsent }}</p>
      <p>受理至首次正確通報 P90　{{ data.paging.p90Seconds == null ? '尚無已裁定資料' : Math.round(data.paging.p90Seconds)+' 秒' }}</p>
    </section>
    <section aria-label="期間合計">
      <dl class="tiles">
        <div><dt>案件</dt><dd>{{ data.all.cases.toLocaleString() }} 件</dd></div>
        <div v-for="[name, value] in ([['首次回應按時率', data.all.first], ['處理按時率', data.all.resolution]] as const)" :key="name">
          <dt>{{ name }}</dt>
          <dd v-if="value.eligible">{{ shownPercent(percent(value)!) }}<span>{{ value.onTime }}／{{ value.eligible }} 件按時</span></dd>
          <dd v-else class="none">{{ none }}</dd>
          <dd class="note">另有 {{ value.pending }} 件未到期</dd>
        </div>
        <div><dt>平均處理時間</dt><dd :class="{ none: !data.all.resolved }">{{ mean(data.all) }}</dd>
          <dd v-if="data.all.resolved" class="note">{{ data.all.resolved }} 件已解決，只計工作時間</dd></div>
        <div><dt>重開</dt><dd>{{ data.all.reopened.toLocaleString() }} 次</dd></div>
      </dl>
    </section>
    <template v-if="data.all.cases">
      <section class="charts" aria-label="趨勢">
        <TrendChart v-for="chart in charts" :key="chart.title" v-bind="chart" :labels="data.labels" />
      </section>
      <section aria-labelledby="spans">
        <h2 id="spans">區間統計</h2>
        <p class="sub">未列出的區間沒有案件。同一異常若跨區間，會在各區間各計一次。</p>
        <div class="records" tabindex="0" role="region" aria-labelledby="spans">
          <table>
            <thead><tr><th>區間</th><th>案件</th><th>異常</th><th>首次回應按時率</th><th>處理按時率</th><th>平均處理時間</th><th>重開</th><th>明細</th></tr></thead>
            <tbody>
              <tr v-for="{ key, name, span } in rows" :key="key">
                <th scope="row">{{ name }}</th>
                <td data-label="案件">{{ span.cases }}</td>
                <td data-label="異常">{{ span.incidents }}</td>
                <td v-for="[title, value] in ([['首次回應按時率', span.first], ['處理按時率', span.resolution]] as const)" :key="title" :data-label="title">
                  {{ rate(value) }}<div v-if="value.pending" class="sub">未到期 {{ value.pending }}</div></td>
                <td data-label="平均處理時間">{{ mean(span) }}</td>
                <td data-label="重開">{{ span.reopened }}</td>
                <td><ElButton size="small" :aria-label="'查看 ' + name + ' 的明細'" @click="show(key)">查看明細</ElButton></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <section aria-labelledby="details">
        <div class="bar">
          <h2 id="details" ref="heading" tabindex="-1">案件明細 · {{ chosen ? label(chosen, data.query.bucket) : '整個期間' }}</h2>
          <ElButton v-if="chosen" size="small" @click="show('')">顯示整個期間</ElButton>
        </div>
        <MetricCases :query="data.query" :time-zone="data.timeZone" :bucket="chosen" :count="chosen ? data.spans.get(chosen)!.cases : data.all.cases"
          :systems="scope?.systems ?? []" :teams="scope?.teams ?? []" />
      </section>
    </template>
  </div>
</template>

<style scoped src="./records.css"></style>
<style scoped>
div > section { margin-top: 20px; }
.stale { opacity: .6; }
.tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 130px), 1fr)); gap: 20px; margin: 0; }
dt { color: var(--muted); font-size: 14px; }
dd { margin: 0; font-size: 24px; font-weight: 600; }
dd span { display: block; font-size: 14px; font-weight: 400; }
dd.none { font-size: 16px; }
dd.note { color: var(--muted); font-size: 13px; font-weight: 400; }
.charts {
  --series-1: #257de0; --series-2: #d35a17; --series-3: #008f72; --series-4: #6a4ce2;
  display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: 28px;
}
:root.dark .charts { --series-1: #338ced; --series-2: #e76624; --series-3: #00a888; --series-4: #9887ef; }
</style>
