<script setup lang="ts">
import { computed, watch } from 'vue'
import { ElButton } from 'element-plus'
import { statuses, useDesk, type Summary } from './desk'
import { repairs, type Incident } from './detail'
import { type Article } from './knowledge'
import { useFeed } from './useFeed'
import { said, t } from './i18n'
import { useSession } from './session'

// The words stay in memory and never enter the address bar, like every other search.
const desk = useDesk()
const session = useSession()
const cases = useFeed<Summary>('/cases')
const incidents = useFeed<Incident>('/incidents')
const articles = useFeed<Article>('/knowledge')
const { rows: caseRows, cursor: caseCursor, busy: caseBusy, error: caseError } = cases
const { rows: incidentRows, cursor: incidentCursor, busy: incidentBusy, error: incidentError } = incidents
const { rows: articleRows, busy: articleBusy, error: articleError } = articles
const busy = computed(() => caseBusy.value || incidentBusy.value || articleBusy.value)

function search() {
  if (!desk.search) return
  const query = { q: desk.search, limit: '10' }
  void cases.search(query)
  void incidents.search(query)
  if (session.pages.knowledge) void articles.search(query)
}
watch(() => [desk.search, desk.searches], search, { immediate: true })

const count = (rows: unknown[] | undefined, more = '') => rows ? t(more ? 'find.countMore' : 'find.count', { n: rows.length }) : ''
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">{{ desk.search ? t('find.title', { words: desk.search }) : t('nav.search') }}</h1></div>
  <p v-if="!desk.search">{{ t('find.hint') }}</p>
  <template v-else>
    <p role="status">{{ busy ? t('find.busy') : t('find.done') }}</p>
    <section class="ds-panel" aria-labelledby="found-cases">
      <h2 id="found-cases">{{ t('find.cases', { count: count(caseRows, caseCursor) }) }}</h2>
      <p v-if="caseError" role="alert">{{ caseError }} <ElButton size="small" @click="search">{{ t('app.retry') }}</ElButton></p>
      <p v-else-if="caseRows && !caseRows.length">{{ t('find.noCases') }}</p>
      <ul v-if="caseRows?.length">
        <li v-for="row in caseRows" :key="row.id">
          <RouterLink :to="'/cases/' + encodeURIComponent(row.id)">{{ row.number }}</RouterLink>
          <span class="state">{{ statuses[row.status] }} · {{ row.priority }}</span>
          <div>{{ said(row.summary, row.summaryCode) }}</div>
        </li>
      </ul>
      <ElButton v-if="caseCursor" :disabled="caseBusy" @click="cases.more">{{ t('find.moreCases') }}</ElButton>
    </section>
    <section class="ds-panel" aria-labelledby="found-incidents">
      <h2 id="found-incidents">{{ t('find.incidents', { count: count(incidentRows, incidentCursor) }) }}</h2>
      <p v-if="incidentError" role="alert">{{ incidentError }} <ElButton size="small" @click="search">{{ t('app.retry') }}</ElButton></p>
      <p v-else-if="incidentRows && !incidentRows.length">{{ t('incidents.noMatch') }}</p>
      <ul v-if="incidentRows?.length">
        <li v-for="row in incidentRows" :key="row.id">
          <RouterLink :to="{ path: '/incidents', query: { id: row.id } }">{{ row.title }}</RouterLink>
          <span class="state">{{ repairs[row.status] }}</span>
        </li>
      </ul>
      <ElButton v-if="incidentCursor" :disabled="incidentBusy" @click="incidents.more">{{ t('find.moreIncidents') }}</ElButton>
    </section>
    <section v-if="session.pages.knowledge" class="ds-panel" aria-labelledby="found-articles">
      <h2 id="found-articles">{{ t('find.articles', { count: count(articleRows) }) }}</h2>
      <p>{{ t('article.caution') }}</p>
      <p v-if="articleError" role="alert">{{ articleError }} <ElButton size="small" @click="search">{{ t('app.retry') }}</ElButton></p>
      <p v-else-if="articleRows && !articleRows.length">{{ t('find.noArticles') }}</p>
      <ul v-if="articleRows?.length">
        <li v-for="row in articleRows" :key="row.id">
          <RouterLink :to="{ path: '/knowledge', query: { id: row.id } }">{{ row.title }}</RouterLink>
          <div>{{ row.symptoms }}</div>
        </li>
      </ul>
    </section>
  </template>
</template>

<style scoped>
h1 { overflow-wrap: anywhere; }
ul { list-style: none; margin: 0 0 12px; padding: 0; overflow-wrap: anywhere; }
li { padding: 10px 0; border-top: 1px solid var(--line); }
li a { display: inline-block; font-weight: 600; }
.state { margin-left: 12px; color: var(--muted); }
</style>
