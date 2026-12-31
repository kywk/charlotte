<script setup lang="ts">
import { computed, nextTick, reactive, shallowRef, useTemplateRef } from 'vue'
import { ElButton } from 'element-plus'
import { json } from './api'
import { useDirectory } from './directory'
import MetricCases from './MetricCases.vue'
import TrendChart from './TrendChart.vue'
import { after, average, axis, buckets, byBucket, duration, label, percent, shownPercent, total, type Bucket, type Metric, type MetricPage, type Span } from './metrics'
import { count, t, useMessage } from './i18n'
import { useResource } from './useResource'

const filters = reactive({ systemId: '', teamId: '', days: '30', from: '', to: '', bucket: 'day' as Bucket })
const wrong = useMessage()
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
const scope = useDirectory()
void scope.refresh()

function submit() {
  const days = filters.days ? 1 : (Date.parse(filters.to) - Date.parse(filters.from)) / 86400000 + 1
  wrong.value = () => days < 1 ? t('metrics.error.order') : days > 366 ? t('metrics.error.range') : ''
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
  { title: t('metrics.chart.cases'), format: (n: number) => count(n), series: [
    { name: t('metrics.casesCount'), color: 'var(--series-1)', values: values(s => s.cases, 0) },
    { name: t('metrics.incidents'), color: 'var(--series-2)', values: values(s => s.incidents, 0) }] },
  { title: t('metrics.chart.rate'), format: (n: number) => shownPercent(n), max: 100, series: [
    { name: t('common.firstReply'), color: 'var(--series-3)', values: values(s => percent(s.first)) },
    { name: t('common.resolution'), color: 'var(--series-4)', values: values(s => percent(s.resolution)) }] },
  { title: t('metrics.average'), format: (n: number) => n < 600 ? t('time.minutes', { n: Math.round(n) }) : t('metrics.hoursShort', { n: count(Math.round(n / 60)) }), series: [
    { name: t('metrics.average'), color: 'var(--series-4)', values: values(average) }] },
  { title: t('metrics.reopens'), format: (n: number) => count(n), series: [
    { name: t('metrics.reopens'), color: 'var(--series-4)', values: values(s => s.reopened, 0) }] },
])
const rows = computed(() => data.value ? data.value.keys.flatMap((key, i) => {
  const span = data.value!.spans.get(key)
  return span ? [{ key, name: data.value!.labels[i]!, span }] : []
}).reverse() : [])
const rate = (value: Span['first']) => value.eligible ? t('metrics.rate', { percent: shownPercent(percent(value)!), done: value.onTime, total: value.eligible }) : t('metrics.none')
const mean = (span: Span) => span.resolved ? duration(average(span)!) : t('metrics.none')

async function show(key: string) {
  chosen.value = key
  await nextTick()
  heading.value?.focus()
}
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">{{ t('nav.metrics') }}</h1></div>
  <section class="ds-panel desk">
    <form @submit.prevent="submit">
      <fieldset :disabled="busy" class="filters">
        <label>{{ t('metrics.period') }}<select v-model="filters.days">
          <option value="7">{{ t('metrics.last7') }}</option><option value="30">{{ t('metrics.last30') }}</option><option value="90">{{ t('metrics.last90') }}</option><option value="">{{ t('metrics.custom') }}</option>
        </select></label>
        <template v-if="!filters.days">
          <label>{{ t('metrics.from') }}<input v-model="filters.from" type="date" required></label>
          <label>{{ t('metrics.to') }}<input v-model="filters.to" type="date" required></label>
        </template>
        <label>{{ t('metrics.bucket') }}<select v-model="filters.bucket"><option v-for="(name, key) in buckets" :key="key" :value="key">{{ name }}</option></select></label>
        <label>{{ t('common.system') }}<select v-model="filters.systemId">
          <option value="">{{ t('common.all') }}</option><option v-for="item in scope.systems" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select></label>
        <label>{{ t('common.team') }}<select v-model="filters.teamId">
          <option value="">{{ t('common.all') }}</option><option v-for="item in scope.teams" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select></label>
        <ElButton native-type="submit">{{ t('common.query') }}</ElButton>
      </fieldset>
    </form>
    <p v-if="wrong || error || scope.error" role="alert">{{ wrong || error || scope.error }}</p>
    <p class="sub">{{ t('metrics.basis', { zone: data ? t('metrics.zone', { zone: data.timeZone }) : '' }) }}</p>
    <p v-if="busy" role="status">{{ t('metrics.loading') }}</p>
  </section>
  <div v-if="data" :class="{ stale: busy }">
    <section v-if="data.paging" class="ds-panel">
      <h2>{{ t('page.title') }}</h2>
      <p>{{ t('metrics.paging', { correct: data.paging.correct, wrong: data.paging.wrong, undecided: data.paging.undecided, unsent: data.paging.unsent }) }}</p>
      <p>{{ t('metrics.p90', { value: data.paging.p90Seconds == null ? t('metrics.p90None') : t('metrics.seconds', { n: Math.round(data.paging.p90Seconds) }) }) }}</p>
    </section>
    <section class="ds-panel" :aria-label="t('metrics.total')">
      <dl class="tiles">
        <div><dt>{{ t('metrics.casesCount') }}</dt><dd>{{ t('metrics.caseTotal', { n: count(data.all.cases) }) }}</dd></div>
        <div v-for="[name, value] in ([[t('metrics.firstRate'), data.all.first], [t('metrics.resolutionRate'), data.all.resolution]] as const)" :key="name">
          <dt>{{ name }}</dt>
          <dd v-if="value.eligible">{{ shownPercent(percent(value)!) }}<span>{{ t('metrics.rateCases', { done: value.onTime, total: value.eligible }) }}</span></dd>
          <dd v-else class="none">{{ t('metrics.none') }}</dd>
          <dd class="note">{{ t('metrics.notDueCases', { n: value.pending }) }}</dd>
        </div>
        <div><dt>{{ t('metrics.average') }}</dt><dd :class="{ none: !data.all.resolved }">{{ mean(data.all) }}</dd>
          <dd v-if="data.all.resolved" class="note">{{ t('metrics.resolvedNote', { n: data.all.resolved }) }}</dd></div>
        <div><dt>{{ t('metrics.reopenCount') }}</dt><dd>{{ t('metrics.times', { n: count(data.all.reopened) }) }}</dd></div>
      </dl>
    </section>
    <template v-if="data.all.cases">
      <section class="ds-panel charts" :aria-label="t('metrics.trend')">
        <TrendChart v-for="chart in charts" :key="chart.title" v-bind="chart" :labels="data.labels" />
      </section>
      <section class="ds-panel" aria-labelledby="spans">
        <h2 id="spans">{{ t('metrics.byBucket') }}</h2>
        <p class="sub">{{ t('metrics.byBucketNote') }}</p>
        <div class="records" tabindex="0" role="region" aria-labelledby="spans">
          <table>
            <thead><tr><th>{{ t('metrics.bucket') }}</th><th>{{ t('metrics.casesCount') }}</th><th>{{ t('metrics.incidents') }}</th><th>{{ t('metrics.firstRate') }}</th><th>{{ t('metrics.resolutionRate') }}</th><th>{{ t('metrics.average') }}</th><th>{{ t('metrics.reopenCount') }}</th><th>{{ t('metrics.details') }}</th></tr></thead>
            <tbody>
              <tr v-for="{ key, name, span } in rows" :key="key">
                <th scope="row">{{ name }}</th>
                <td :data-label="t('metrics.casesCount')">{{ span.cases }}</td>
                <td :data-label="t('metrics.incidents')">{{ span.incidents }}</td>
                <td v-for="[title, value] in ([[t('metrics.firstRate'), span.first], [t('metrics.resolutionRate'), span.resolution]] as const)" :key="title" :data-label="title">
                  {{ rate(value) }}<div v-if="value.pending" class="sub">{{ t('metrics.notDueCount', { n: value.pending }) }}</div></td>
                <td :data-label="t('metrics.average')">{{ mean(span) }}</td>
                <td :data-label="t('metrics.reopenCount')">{{ span.reopened }}</td>
                <td><ElButton size="small" :aria-label="t('metrics.viewNamed', { name })" @click="show(key)">{{ t('metrics.view') }}</ElButton></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <section class="ds-panel" aria-labelledby="details">
        <div class="ds-panel-head">
          <h2 id="details" ref="heading" tabindex="-1">{{ t('metrics.casesOf', { name: chosen ? label(chosen, data.query.bucket) : t('metrics.whole') }) }}</h2>
          <ElButton v-if="chosen" size="small" @click="show('')">{{ t('metrics.showWhole') }}</ElButton>
        </div>
        <MetricCases :query="data.query" :time-zone="data.timeZone" :bucket="chosen" :count="chosen ? data.spans.get(chosen)!.cases : data.all.cases"
          :systems="scope.systems ?? []" :teams="scope.teams ?? []" />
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
dd { margin: 0; font-size: 24px; font-weight: 700; }
dd span { display: block; font-size: 14px; font-weight: 400; }
dd.none { font-size: 16px; }
dd.note { color: var(--muted); font-size: 13px; font-weight: 400; }
.charts {
  --series-1: light-dark(#257de0, #338ced); --series-2: light-dark(#d35a17, #e76624); --series-3: light-dark(#008f72, #00a888); --series-4: light-dark(#6a4ce2, #9887ef);
  display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr)); gap: 28px;
}
</style>
