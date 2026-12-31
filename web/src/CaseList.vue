<script setup lang="ts">
import { computed, nextTick, shallowRef, watch } from 'vue'
import { ElButton } from 'element-plus'
import { json, type Choice } from './api'
import { countdown, moment, soon, useNow } from './clock'
import { emptyFilters, priorities, progress, statuses, useDesk, useOperation, write,
  type BatchResult, type Page, type Summary } from './desk'
import { keepFocus } from './focus'
import { said, t } from './i18n'
import { useCaseCounts } from './caseCounts'
import { useSession } from './session'
import { formFilters, usePreferences, type Column } from './preferences'
import UiIcon from './UiIcon.vue'
import ViewsPanel from './ViewsPanel.vue'

const props = defineProps<{ teams: Choice[] }>()
const session = useSession()
const desk = useDesk()
const prefs = usePreferences()
const visibleColumns = computed(() => prefs.data ? new Set(prefs.data.columns) : undefined)
const shown = (column: Column) => visibleColumns.value ? visibleColumns.value.has(column) : true
const { busy, error, run } = useOperation({ get reason_required() { return t('cases.error.reason') } })
const rows = shallowRef<Summary[]>([])
// False until the first answer, so an empty list is never announced too early.
const loaded = shallowRef(false)
const filtersOpen = shallowRef(false)
const filterCount = computed(() => Object.entries(desk.filters)
  .filter(([key, value]) => key !== 'systemId' && value).length)
const checked = shallowRef(new Set<string>())
const owner = shallowRef('')
const results = shallowRef<(() => string)[]>([])
const cursor = shallowRef('')
const now = useNow()
const mayAssign = computed(() => session.canWrite && session.user?.roles.some(role =>
  role === 'support_lead' || role === 'engineering_lead'))
const selected = computed(() => rows.value.filter(row => checked.value.has(row.id)))

const teamNames = computed(() => new Map(props.teams.map(team => [team.id, team.name])))

function clearSelection() {
  document.querySelector<HTMLInputElement>('.case-list .c-select input:checked')?.focus()
  checked.value = new Set()
}

function claimable(row: Summary) {
  return !row.ownerId && (row.status === 'new' || row.status === 'queued')
}
// The server lists and counts these, so that a to-do is never missed for being on a later page.
const views = [
  { key: '', icon: 'home', get name() { return t('common.all') } }, { key: 'mine', icon: 'check', get name() { return t('cases.view.mine') } }, { key: 'unclaimed', icon: 'cases', get name() { return t('cases.view.unclaimed') } },
  { key: 'urgent', icon: 'bolt', get name() { return t('cases.view.urgent') } }, { key: 'soon', icon: 'time', get name() { return t('cases.view.soon') }, get title() { return t('cases.view.soonHint') } },
  { key: 'overdue', icon: 'alert', get name() { return t('cases.view.overdue') } }, { key: 'reply', icon: 'reply', get name() { return t('cases.view.reply') } },
] as const
const { counts, uncounted, count } = useCaseCounts()

// Typing in the form and selecting cases do not change the deadline clocks.
function deadlinesFor(row: Summary) {
  return [[t('common.firstReply'), row.firstReplyDue], [t('common.resolution'), row.resolutionDue]]
    .flatMap(([name, due]) => due ? [{ name, due, left: countdown(due, now.value), at: moment(due, now.value),
      tone: Date.parse(due) < now.value ? 'warn' : soon(due, now.value) ? 'soon' : '' }] : [])
}
const deadlines = computed(() => rows.value.map(deadlinesFor))

let applied = new URLSearchParams()

async function retryCounts() {
  const restore = keepFocus()
  await count(applied)
  await restore()
}

async function load(signal: AbortSignal, more = false) {
  if (!more) {
    checked.value = new Set()
    applied = new URLSearchParams()
    for (const [key, value] of Object.entries(desk.filters)) {
      if (value) applied.set(key, key === 'from' || key === 'to' ? new Date(value).toISOString() : value)
    }
    if (desk.quick) applied.set('view', desk.quick)
    void count(applied)
  }
  const params = new URLSearchParams(applied)
  if (more && cursor.value) params.set('cursor', cursor.value)
  try {
    // The rows on screen stay until the next ones arrive.
    const page = await json<Page<Summary>>('/cases?' + params, { signal })
    rows.value = more ? [...rows.value, ...page.items] : page.items
    cursor.value = page.nextCursor ?? ''
    loaded.value = true
  } catch (cause) {
    // Rows of an earlier search must not pass for the answer to this one.
    if (!more) {
      rows.value = []
      cursor.value = ''
    }
    throw cause
  }
}

function search(clear = false) {
  if (clear) {
    desk.filters = emptyFilters()
  }
  choose('')
}

function choose(view: string) {
  results.value = []
  desk.quick = view
  void run(signal => load(signal))
}

// Deadlines pass while the page is open.
watch(now, () => {
  if (loaded.value && !document.hidden) void count(applied)
})

function moreCases() {
  void run(signal => load(signal, true))
}

function remember(row: Summary) {
  desk.lastCase = row.id
  desk.lastNumber = row.number
}

function claim(row: Summary) {
  results.value = []
  // The button goes away once the case is claimed, so its focus moves to the case.
  document.getElementById('case-' + row.id)?.focus({ preventScroll: true })
  void run(async signal => {
    const { record } = await write<{ record: Summary }>('/cases/' + encodeURIComponent(row.id) + '/actions',
      { action: 'claim' }, signal, { version: row.version })
    // Only this row changed. Reading the list again would drop the loaded pages and the place in them.
    rows.value = rows.value.map(old => old.id === record.id ? record : old)
    results.value = [() => t('cases.claimed', { number: row.number })]
    void count(applied)
  })
}

function assign() {
  if (!desk.team || !selected.value.length) return
  const assignments = selected.value.map(({ id, version }) => ({
    caseId: id, version, teamId: desk.team, ownerId: owner.value || undefined,
  }))
  const numbers = new Map(selected.value.map(row => [row.id, row.number]))
  results.value = []
  void run(async signal => {
    const batch = await write<BatchResult[]>('/cases/batch-assign', { assignments }, signal)
    results.value = batch.map(item => () => {
      const message = item.status >= 200 && item.status < 300 ? t('cases.assigned')
        : [409, 412].includes(item.status) ? t('cases.assignConflict') : t('cases.assignFailed', { code: (item.code || item.status) })
      return numbers.get(item.caseId) + ' · ' + message
    })
    await load(signal)
  })
}

// The system above the list applies at once. One chosen during a request follows when that ends.
watch(() => [desk.filters.systemId, busy.value], () => {
  if (loaded.value && !busy.value && (applied.get('systemId') ?? '') !== desk.filters.systemId) search()
})

// The default view applies once per sign-in. A slow or failed read must not hold the list back.
async function applyDefault() {
  if (desk.defaulted) return
  await Promise.race([prefs.ready(), new Promise(resolve => window.setTimeout(resolve, 2000))])
  const view = prefs.data?.views.find(item => item.default)
  if (view && Object.values(desk.filters).every(value => !value)) desk.filters = formFilters(view)
  desk.defaulted = true
}

void run(async signal => {
  await applyDefault()
  await load(signal)
  if (desk.lastCase) {
    await nextTick()
    const untouched = [document.body, document.querySelector('main h1')].includes(document.activeElement as HTMLElement)
    if (untouched) document.getElementById('case-' + desk.lastCase)?.focus()
  }
})
</script>

<template>
  <section class="ds-panel desk case-list">
    <RouterLink v-if="desk.lastCase" :to="'/cases/' + desk.lastCase">{{ t('cases.last', { number: desk.lastNumber }) }}</RouterLink>
    <div class="ds-tabs" role="group" :aria-label="t('cases.quick')">
      <button v-for="view in views" :key="view.key" type="button" class="ds-tab" :data-filter="view.key" :disabled="busy"
        :aria-pressed="desk.quick === view.key" :aria-current="desk.quick === view.key ? 'true' : undefined"
        :title="'title' in view ? view.title : undefined" @click="choose(view.key)">
        <UiIcon :name="view.icon" />{{ view.name }} <span class="ds-tab-count">{{ counts?.[view.key || 'all'] ?? '–' }}</span>
      </button>
    </div>
    <div v-if="uncounted" class="tools partial">
      <span role="status">{{ t('cases.countFailed') }}</span>
      <ElButton @click="retryCounts">{{ t('cases.countRetry') }}</ElButton>
    </div>
    <div class="list-heading">
      <h2>{{ t('cases.list') }}</h2>
      <ElButton class="filter-toggle" aria-controls="case-filters" :aria-expanded="filtersOpen" @click="filtersOpen = !filtersOpen">
        {{ filtersOpen ? t('cases.hideFilters') : t('cases.showFilters') }}{{ filterCount ? t('common.count', { n: filterCount }) : '' }}
      </ElButton>
    </div>
    <div id="case-filters" :class="{ folded: !filtersOpen }">
      <form autocomplete="off" @submit.prevent="search()">
        <fieldset :disabled="busy">
          <div class="query">
          <label>{{ t('cases.search') }}<input v-model.trim="desk.filters.q" type="search" :placeholder="t('cases.searchHint')"></label>
            <label>{{ t('common.status') }}<select v-model="desk.filters.caseStatus">
              <option value="">{{ t('common.all') }}</option><option v-for="(name, key) in statuses" :key="key" :value="key">{{ name }}</option>
            </select></label>
            <label>{{ t('common.progress') }}<select v-model="desk.filters.progress">
              <option value="">{{ t('common.all') }}</option><option v-for="(name, key) in progress" :key="key" :value="key">{{ name }}</option>
            </select></label>
            <label>{{ t('common.priority') }}<select v-model="desk.filters.priority">
              <option value="">{{ t('common.all') }}</option><option v-for="p in priorities" :key="p">{{ p }}</option>
            </select></label>
            <ElButton native-type="submit">{{ t('common.query') }}</ElButton>
            <ElButton @click="search(true)">{{ t('cases.clear') }}</ElButton>
          </div>
          <details :open="!!(desk.filters.from || desk.filters.to || desk.filters.due || desk.filters.teamId || desk.filters.ownerId)">
            <summary>{{ t('cases.moreFilters') }}</summary>
            <div class="filters">
            <label>{{ t('cases.team') }}<select v-model="desk.filters.teamId">
              <option value="">{{ t('common.all') }}</option><option v-for="t in teams" :key="t.id" :value="t.id">{{ t.name }}</option>
            </select></label>
            <label>{{ t('common.owner') }}<input v-model.trim="desk.filters.ownerId"></label>
            <label>{{ t('cases.due') }}<select v-model="desk.filters.due">
              <option value="">{{ t('cases.due.any') }}</option>
              <option value="overdue">{{ t('cases.due.overdue') }}</option>
              <option value="first">{{ t('cases.due.first') }}</option>
              <option value="resolution">{{ t('cases.due.resolution') }}</option>
            </select></label>
            <label>{{ t('cases.from') }}<input v-model="desk.filters.from" type="datetime-local"></label>
            <label>{{ t('cases.to') }}<input v-model="desk.filters.to" type="datetime-local"></label>
            </div>
          </details>
        </fieldset>
      </form>
      <ViewsPanel @apply="search()" />
    </div>
    <div v-if="checked.size" class="tools">
      <span>{{ t('cases.assignTo', { team: teamNames.get(desk.team) || t('cases.assignChoose') }) }}</span>
      <label>{{ t('cases.assignOwner') }}<input v-model.trim="owner" :disabled="busy" :placeholder="t('cases.assignOwnerHint')"></label>
      <ElButton :disabled="busy || !desk.team || !selected.length" type="primary" @click="assign">{{ t('cases.assign', { n: selected.length }) }}</ElButton>
      <ElButton :disabled="busy" @click="clearSelection">{{ t('cases.deselect') }}</ElButton>
    </div>
    <div role="status"><div v-for="(result, i) in results" :key="i">{{ result() }}</div></div>
    <p v-if="error" role="alert">{{ error }} <ElButton @click="search()">{{ t('app.reload') }}</ElButton></p>
    <div class="scroll" :class="{ stale: busy && loaded }" tabindex="0" role="region" :aria-label="t('cases.list')" :aria-busy="busy">
      <table>
        <thead><tr><th v-if="mayAssign" class="c-select">{{ t('cases.select') }}</th><th class="c-title">{{ t('cases.numberSummary') }}</th><th v-if="shown('priority')">{{ t('common.priority') }}</th>
          <th v-if="shown('owner')">{{ t('cases.owner') }}</th><th v-if="shown('status')">{{ t('common.status') }}</th><th v-if="shown('progress')">{{ t('common.progress') }}</th>
          <th v-if="shown('due')" class="c-due">{{ t('cases.deadline') }}</th></tr></thead>
        <tbody v-if="busy && !loaded" aria-hidden="true">
          <tr v-for="n in 6" :key="n" class="ghost"><td colspan="7"><i></i><i></i></td></tr>
        </tbody>
        <tbody v-else>
          <tr v-for="(row, index) in rows" :key="row.id">
            <td v-if="mayAssign" class="c-select"><input v-model="checked" type="checkbox" :value="row.id" :disabled="busy" :aria-label="t('cases.selectNamed', { number: row.number })"></td>
            <td class="c-title"><RouterLink :id="'case-' + row.id" :to="'/cases/' + row.id" @click="remember(row)">{{ row.number }}</RouterLink>
              <div>{{ said(row.summary, row.summaryCode) }}</div>
              <ElButton v-if="!shown('owner') && session.canWrite && claimable(row)" :disabled="busy" @click="claim(row)">{{ t('action.claim') }}</ElButton></td>
            <td v-if="shown('priority')"><span class="ds-status" :data-tone="row.priority === 'P1' ? 'danger' : undefined">{{ row.priority }}</span></td>
            <td v-if="shown('owner')" class="c-owner">{{ row.ownerId || (row.teamId && teamNames.get(row.teamId)) || row.teamId || t('cases.unassigned') }}
              <ElButton v-if="session.canWrite && claimable(row)" :disabled="busy" @click="claim(row)">{{ t('action.claim') }}</ElButton></td>
            <td v-if="shown('status')" class="c-status" :data-label="t('common.status')"><span class="ds-status" :data-tone="row.status === 'new' ? 'accent' : undefined">{{ statuses[row.status] }}</span></td>
            <td v-if="shown('progress')" class="c-progress" :data-label="t('common.progress')">{{ progress[row.progress] }}</td>
            <td v-if="shown('due')" class="c-due">
              <div v-for="item in deadlines[index]" :key="item.name"><span :class="item.tone">{{ item.name }} {{ item.left }}</span>
                <time :datetime="item.due">{{ item.at }}</time></div>
              <span v-if="!row.firstReplyDue && !row.resolutionDue">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="busy" role="status">{{ t('cases.working') }}</p>
    <p class="empty" role="status" v-else-if="loaded && !rows.length && !error">
      {{ desk.quick === 'mine' ? t('cases.none') : t('cases.noMatch') }}
      <ElButton v-if="filterCount || desk.quick" size="small" @click="search(true)">{{ t('cases.clear') }}</ElButton>
    </p>
    <p v-else-if="!error" role="status" class="partial">{{ t('cases.loaded', { count: rows.length, more: cursor ? t('cases.hasMore') : '' }) }}</p>
    <ElButton v-if="cursor" :disabled="busy" @click="moreCases">{{ t('common.more') }}</ElButton>
  </section>
</template>

<style scoped>
.filters { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 184px), 1fr)); gap: 0 12px; margin-bottom: 12px; }
.tools { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 18px 0; }
.tools .el-button { margin: 0; }
.scroll { overflow: auto; max-height: 65vh; }
table { border-collapse: collapse; width: 100%; text-align: left; font-size: 14px; }
th, td { padding: 9px 7px; border-bottom: 1px solid var(--line); min-width: 5em; }
th { position: sticky; top: 0; background: var(--panel); z-index: 1; }
td.c-select, th.c-select { min-width: 3.5em; }
td.c-title, td.c-due { min-width: 12em; overflow-wrap: anywhere; }
.warn { color: var(--danger); font-weight: 600; }
.soon { color: var(--warn); font-weight: 600; }
.c-due time { margin-left: 6px; color: var(--muted); white-space: nowrap; }
.stale table { opacity: .55; }
.ghost i { display: block; width: 34%; height: 12px; margin: 5px 0; border-radius: 4px; background: var(--line); animation: wait 1.2s ease-in-out infinite alternate; }
.ghost i + i { width: 58%; opacity: .7; }
@keyframes wait { to { opacity: .35; } }
@media (max-width: 760px) {
  table, tbody { display: block; }
  thead { position: absolute; clip-path: inset(50%); height: 1px; overflow: hidden; }
  tr { display: grid; grid-template-columns: 1fr 1fr; border-bottom: 1px solid var(--line); padding: 10px 0; }
  tr td { min-width: 0; border: 0; padding: 5px; overflow-wrap: anywhere; }
  tr td.c-title, tr td.c-due, tr td.c-owner { grid-column: span 2; }
  td.c-title { order: -2; }
  td[data-label]::before { content: attr(data-label) '　'; color: var(--muted); }
}
summary { cursor:pointer; color:var(--accent); margin-top:14px; }
.query { display:flex; gap:12px; align-items:end; flex-wrap:wrap; }
.query label { flex:1 1 110px; margin:0; min-width:0; font-size:14px; }
.query label:first-child { flex:2 1 190px; }
.query .el-button { margin:0; }
.case-list .ds-tabs { margin-top:-8px; }
.case-list .ds-tab:disabled { cursor:default; }
.desk :deep(.views) { margin:10px 0; }
.partial { color:var(--muted); font-weight:400; }
.empty { color:var(--muted); text-align:center; margin:36px 0; }
th { background:var(--soft); color:var(--muted); }
td { padding-block:14px; }
.c-title a { text-decoration:none; font-weight:600; }
tr:hover td {background:var(--soft)}
#app .filter-toggle { display: none; }
@media (max-width: 760px) {
  .list-heading { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; margin-bottom: 12px; }
  .list-heading h2 { margin: 0; }
  #app .filter-toggle { display: inline-flex; }
  .folded { display: none; }
  .query label:first-child { flex-basis: 100%; }
}
</style>
