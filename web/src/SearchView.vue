<script setup lang="ts">
import { computed, watch } from 'vue'
import { ElButton } from 'element-plus'
import { statuses, useDesk, type Summary } from './desk'
import { repairs, type Incident } from './detail'
import { caution, type Article } from './knowledge'
import { useFeed } from './useFeed'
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

const count = (rows: unknown[] | undefined, more = '') => rows ? '（' + rows.length + (more ? ' 筆以上' : ' 筆') + '）' : ''
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">搜尋{{ desk.search ? '「' + desk.search + '」' : '' }}</h1></div>
  <p v-if="!desk.search">請在上方輸入案號、追蹤碼、錯誤碼、系統或摘要。</p>
  <template v-else>
    <p role="status">{{ busy ? '正在搜尋…' : '搜尋完成' }}</p>
    <section class="ds-panel" aria-labelledby="found-cases">
      <h2 id="found-cases">案件{{ count(caseRows, caseCursor) }}</h2>
      <p v-if="caseError" role="alert">{{ caseError }} <ElButton size="small" @click="search">重試</ElButton></p>
      <p v-else-if="caseRows && !caseRows.length">沒有符合的案件。</p>
      <ul v-if="caseRows?.length">
        <li v-for="row in caseRows" :key="row.id">
          <RouterLink :to="'/cases/' + encodeURIComponent(row.id)">{{ row.number }}</RouterLink>
          <span class="state">{{ statuses[row.status] }} · {{ row.priority }}</span>
          <div>{{ row.summary }}</div>
        </li>
      </ul>
      <ElButton v-if="caseCursor" :disabled="caseBusy" @click="cases.more">載入更多案件</ElButton>
    </section>
    <section class="ds-panel" aria-labelledby="found-incidents">
      <h2 id="found-incidents">系統異常{{ count(incidentRows, incidentCursor) }}</h2>
      <p v-if="incidentError" role="alert">{{ incidentError }} <ElButton size="small" @click="search">重試</ElButton></p>
      <p v-else-if="incidentRows && !incidentRows.length">沒有符合的系統異常。</p>
      <ul v-if="incidentRows?.length">
        <li v-for="row in incidentRows" :key="row.id">
          <RouterLink :to="{ path: '/incidents', query: { id: row.id } }">{{ row.title }}</RouterLink>
          <span class="state">{{ repairs[row.status] }}</span>
        </li>
      </ul>
      <ElButton v-if="incidentCursor" :disabled="incidentBusy" @click="incidents.more">載入更多異常</ElButton>
    </section>
    <section v-if="session.pages.knowledge" class="ds-panel" aria-labelledby="found-articles">
      <h2 id="found-articles">歷史案例{{ count(articleRows) }}</h2>
      <p>{{ caution }}</p>
      <p v-if="articleError" role="alert">{{ articleError }} <ElButton size="small" @click="search">重試</ElButton></p>
      <p v-else-if="articleRows && !articleRows.length">沒有符合的案例。</p>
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
