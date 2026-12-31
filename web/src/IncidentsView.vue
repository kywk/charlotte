<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { json } from './api'
import { repairs, resource, type Incident } from './detail'
import { useDetail } from './useDetail'
import { useFeed } from './useFeed'
import { useSession } from './session'
import { useI18n } from './i18n'
import TabList from './TabList.vue'
import TabPanel from './TabPanel.vue'

const route = useRoute()
const router = useRouter()
const session = useSession()
const { t } = useI18n()
const engineer = computed(() => session.user?.roles.some(role => role === 'engineer' || role === 'engineering_lead'))
const selected = computed(() => typeof route.query.id === 'string' ? route.query.id : '')
const candidateId = computed(() => typeof route.query.caseId === 'string' ? route.query.caseId : undefined)
const create = reactive({ title: '', description: '' })
const link = reactive({ ids: '', reason: '' })
const update = reactive({ dirty: false, status: '', cause: '', progress: '', suggestedReply: '' })
const caseIds = computed(() => [...new Set(link.ids.split(/[\s,，、]+/).filter(Boolean))])

// The list stays while one incident after another is opened.
const { rows, cursor, busy: listing, error: listError, search, more } = useFeed<Incident>('/incidents')
const scope = shallowRef('active')
const words = shallowRef('')
const scopes = { get active() { return t('incidents.active') }, get fixed() { return t('incident.status.fixed') }, get ''() { return t('common.all') } }
function find() {
  void search({ status: scope.value, q: words.value, limit: '50' })
}
find()

async function load(signal: AbortSignal) {
  const id = selected.value
  return { item: id ? await json<Incident>(resource('/incidents', id), { signal }) : undefined }
}

function resetUpdate() {
  Object.assign(update, { dirty: false, status: '', cause: '', progress: '', suggestedReply: '' })
}

const { data, busy, error, notice, savedMessage, reload, save } = useDetail(() => route.fullPath, load, () => {
  Object.assign(create, { title: '', description: '' })
  Object.assign(link, { ids: '', reason: '' })
  resetUpdate()
})
const item = computed(() => data.value?.item)
const tab = shallowRef('progress')
const tabs = computed(() => [
  { key: 'progress', label: t('incident.tab.progress') },
  { key: 'cases', label: t('incident.tab.cases'), count: item.value?.caseIds.length },
])
watch(item, (value, old) => {
  if (!value) return
  // Someone who comes from a case that is not linked yet is here to link it.
  if (value.id !== old?.id) tab.value = engineer.value && candidateId.value && !value.caseIds.includes(candidateId.value) ? 'cases' : 'progress'
  // A saved change shows in the list without reading it again.
  if (rows.value?.some(row => row.id === value.id)) rows.value = rows.value.map(row => row.id === value.id ? value : row)
  if (!update.dirty) {
    update.status = value.status === 'open' ? 'investigating' : value.status
    update.progress = value.progress ?? ''
    update.cause = value.cause ?? ''
    update.suggestedReply = value.suggestedReply ?? ''
  }
  const candidate = route.query.caseId
  if (!link.ids && typeof candidate === 'string' && !value.caseIds.includes(candidate)) link.ids = candidate
})

function register() {
  if (!create.title) return
  void save('/incidents', { title: create.title, description: create.description || undefined }, undefined, result => {
    Object.assign(create, { title: '', description: '' })
    find()
    void router.push({ path: '/incidents', query: { id: (result as Incident).id, caseId: candidateId.value } })
  })
}

function repair() {
  if (!item.value || !update.progress) return
  void save(resource('/incidents', item.value.id), {
    status: update.status, progress: update.progress, cause: update.cause || undefined,
    suggestedReply: update.suggestedReply || undefined,
  }, item.value.version, resetUpdate, 'PATCH')
}

function associate() {
  if (!item.value || !caseIds.value.length || !link.reason) return
  if (caseIds.value.some(id => !/^[\w.-]{1,128}$/.test(id) || item.value?.caseIds.includes(id))) {
    error.value = () => t('incidents.error.cases')
    return
  }
  void save(resource('/incidents', item.value.id) + '/cases', {
    caseIds: caseIds.value, reason: link.reason,
  }, item.value.version, () => Object.assign(link, { ids: '', reason: '' }))
}

function unlink(caseId: string) {
  if (!item.value || !window.confirm(t('incidents.unlinkConfirm', { id: caseId }))) return
  const path = resource('/incidents', item.value.id) + '/cases'
  void save(resource(path, caseId), undefined, item.value.version, () => {}, 'DELETE')
}
</script>

<template>
  <div class="detail">
    <div class="ds-head">
      <h1 class="ds-title">{{ t('nav.incidents') }}</h1>
      <div class="ds-actions"><ElButton :disabled="busy" @click="find(); reload()">{{ t('app.reload') }}</ElButton></div>
    </div>
    <p v-if="candidateId && engineer && data">{{ t('incidents.pendingCase') }}　<RouterLink :to="'/cases/' + encodeURIComponent(candidateId)">{{ candidateId }}</RouterLink></p>
    <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
    <p v-if="error" class="flash" role="alert">{{ error }} <RouterLink v-if="selected" to="/incidents">{{ t('incidents.back') }}</RouterLink></p>
    <p v-if="busy && !data" role="status">{{ t('incidents.loadingOne') }}</p>
    <div class="columns">
      <div>
        <section class="ds-panel">
          <div class="ds-panel-head">
            <h2>{{ t('incidents.list') }}<template v-if="rows"> · {{ rows.length }}{{ cursor ? '+' : '' }}</template></h2>
            <RouterLink v-if="engineer && selected" :to="{ path: '/incidents', query: { caseId: candidateId } }">{{ t('incidents.new') }}</RouterLink>
          </div>
          <form class="find" role="search" :aria-label="t('incidents.region')" autocomplete="off" @submit.prevent="find">
            <select v-model="scope" :aria-label="t('incidents.filter')" @change="find">
              <option v-for="(name, key) in scopes" :key="key" :value="key">{{ name }}</option>
            </select>
            <input v-model.trim="words" type="search" maxlength="200" :aria-label="t('incidents.search')" :placeholder="t('incidents.searchHint')">
            <ElButton native-type="submit">{{ t('nav.search') }}</ElButton>
          </form>
          <p v-if="listError && !error" role="alert">{{ listError }}</p>
          <p v-if="listing && !rows" role="status">{{ t('incidents.loading') }}</p>
          <p v-else-if="rows && !rows.length">{{ words ? t('incidents.noMatch') : scope === 'active' ? t('incidents.noneActive') : t('incidents.none') }}</p>
          <div class="list" :class="{ stale: listing && rows }">
            <RouterLink v-for="entry in rows" :key="entry.id" :to="{ path: '/incidents', query: { id: entry.id, caseId: candidateId } }"
              :aria-current="entry.id === selected ? 'true' : undefined">
              <b>{{ entry.title }}</b>
              <div>{{ t('incidents.linked', { state: repairs[entry.status], n: entry.caseIds.length }) }}</div>
            </RouterLink>
          </div>
          <ElButton v-if="cursor" class="more" :disabled="listing" @click="more">{{ t('common.more') }}</ElButton>
        </section>
      </div>
      <div v-if="item">
        <section class="ds-panel">
          <small>{{ t('incidents.version', { state: repairs[item.status], n: item.version }) }}</small>
          <h2>{{ item.title }}</h2>
          <p v-if="item.description">{{ item.description }}</p>
          <TabList id="incident" v-model="tab" :label="t('incident.tabs')" :tabs="tabs" />
          <TabPanel id="incident" v-model="tab" name="progress">
            <dl class="ds-facts">
              <dt>{{ t('incidents.cause') }}</dt><dd>{{ item.cause || t('incidents.causeUnknown') }}</dd>
              <dt>{{ t('incident.tab.progress') }}</dt><dd>{{ item.progress || t('incidents.notUpdated') }}</dd>
              <dt>{{ t('incidents.reply') }}</dt><dd>{{ item.suggestedReply || t('incidents.notProvided') }}</dd>
            </dl>
            <form v-if="engineer" @input="update.dirty = true" @submit.prevent="repair">
              <fieldset :disabled="busy">
                <label>{{ t('incidents.status') }}<select v-model="update.status" required>
                  <option value="investigating">{{ t('incident.status.investigating') }}</option>
                  <option value="mitigated">{{ t('incident.status.mitigated') }}</option>
                  <option value="fixed">{{ t('incident.status.fixed') }}</option>
                </select></label>
                <label>{{ t('incidents.cause') }}<textarea v-model.trim="update.cause" /></label>
                <label>{{ t('incident.tab.progress') }}<textarea v-model.trim="update.progress" required /></label>
                <label>{{ t('incidents.reply') }}<textarea v-model.trim="update.suggestedReply" /></label>
                <p>{{ t('incidents.note') }}</p>
                <ElButton type="primary" native-type="submit" :disabled="busy || !update.progress">{{ t('incidents.save') }}</ElButton>
              </fieldset>
            </form>
          </TabPanel>
          <TabPanel id="incident" v-model="tab" name="cases">
            <h3>{{ t('incidents.linkedTitle', { n: item.caseIds.length }) }}</h3>
            <div class="list">
              <div v-for="caseId in item.caseIds" :key="caseId" class="bar">
                <RouterLink :to="'/cases/' + encodeURIComponent(caseId)">{{ caseId }}</RouterLink>
                <ElButton v-if="engineer" size="small" :disabled="busy" @click="unlink(caseId)">{{ t('incidents.unlink') }}</ElButton>
              </div>
            </div>
            <form v-if="engineer" @submit.prevent="associate">
              <fieldset :disabled="busy">
                <label>{{ t('incidents.caseIds') }}<textarea v-model.trim="link.ids" rows="3" required /></label>
                <label>{{ t('incidents.linkReason') }}<textarea v-model.trim="link.reason" required /></label>
                <ElButton type="primary" native-type="submit" :disabled="busy || !caseIds.length || !link.reason">
                  {{ t('incidents.link', { count: caseIds.length }) }}
                </ElButton>
              </fieldset>
            </form>
          </TabPanel>
        </section>
      </div>
      <div v-else-if="engineer && data && !selected">
        <section class="ds-panel">
          <h2>{{ t('incidents.register') }}</h2>
          <form @submit.prevent="register">
            <fieldset :disabled="busy">
              <label>{{ t('incidents.title') }}<input v-model.trim="create.title" required /></label>
              <label>{{ t('incidents.impact') }}<textarea v-model.trim="create.description" rows="4" /></label>
              <ElButton type="primary" native-type="submit" :disabled="busy || !create.title">{{ t('incidents.submit') }}</ElButton>
            </fieldset>
          </form>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.list { max-height: 60vh; overflow: auto; }
.stale { opacity: .55; }
.more { margin-top: 12px; }
.find { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 12px; }
.find select { width: 120px; margin: 0; }
.find input { flex: 1 1 140px; width: auto; margin: 0; }
.list > div { padding: 10px 0; border-top: 1px solid var(--line); }
.list > a { display: block; padding: 10px 11px; border: 1px solid transparent; border-radius: 8px; color: inherit; text-decoration: none; }
.list > a:hover b { color: var(--accent); }
.list > a div { color: var(--muted); }
.list > a[aria-current=true] { border-color: color-mix(in srgb, var(--accent) 45%, var(--line)); background: var(--tint); }
h3 { margin: 0 0 12px; font-size: 15px; }
.ds-tabs { margin-top: 16px; }
</style>
