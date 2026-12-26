<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { json } from './api'
import { repairs, resource, type Incident } from './detail'
import { useDetail } from './useDetail'
import { useFeed } from './useFeed'
import { useSession } from './session'

const route = useRoute()
const router = useRouter()
const session = useSession()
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
const scopes = { active: '未修復', fixed: '已修復', '': '全部' }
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
watch(item, value => {
  if (!value) return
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
    error.value = '請檢查案件識別碼，並移除已關聯的案件。'
    return
  }
  void save(resource('/incidents', item.value.id) + '/cases', {
    caseIds: caseIds.value, reason: link.reason,
  }, item.value.version, () => Object.assign(link, { ids: '', reason: '' }))
}

function unlink(caseId: string) {
  if (!item.value || !window.confirm('確定解除案件「' + caseId + '」與此異常的關聯？')) return
  const path = resource('/incidents', item.value.id) + '/cases'
  void save(resource(path, caseId), undefined, item.value.version, () => {}, 'DELETE')
}
</script>

<template>
  <div class="detail">
    <div class="bar">
      <h1>系統異常</h1>
      <ElButton :disabled="busy" @click="find(); reload()">重新載入</ElButton>
    </div>
    <p v-if="candidateId && engineer && data">待確認案件　<RouterLink :to="'/cases/' + encodeURIComponent(candidateId)">{{ candidateId }}</RouterLink></p>
    <p v-if="notice" class="flash" :class="{ success: notice === savedMessage }" role="status">{{ notice }}</p>
    <p v-if="error" class="flash" role="alert">{{ error }} <RouterLink v-if="selected" to="/incidents">返回清單</RouterLink></p>
    <p v-if="busy && !data" role="status">正在讀取系統異常…</p>
    <div class="columns">
      <div>
        <section>
          <div class="bar">
            <h2>異常清單<template v-if="rows"> · {{ rows.length }}{{ cursor ? '+' : '' }}</template></h2>
            <RouterLink v-if="engineer && selected" :to="{ path: '/incidents', query: { caseId: candidateId } }">新增異常</RouterLink>
          </div>
          <form class="find" role="search" aria-label="異常" autocomplete="off" @submit.prevent="find">
            <select v-model="scope" aria-label="修復進度篩選" @change="find">
              <option v-for="(name, key) in scopes" :key="key" :value="key">{{ name }}</option>
            </select>
            <input v-model.trim="words" type="search" maxlength="200" aria-label="搜尋標題或說明" placeholder="標題或說明">
            <ElButton native-type="submit">搜尋</ElButton>
          </form>
          <p v-if="listError && !error" role="alert">{{ listError }}</p>
          <p v-if="listing && !rows" role="status">正在讀取清單…</p>
          <p v-else-if="rows && !rows.length">{{ words ? '沒有符合的系統異常。' : scope === 'active' ? '目前沒有未修復的系統異常。' : '尚無系統異常。' }}</p>
          <div class="list" :class="{ stale: listing && rows }">
            <RouterLink v-for="entry in rows" :key="entry.id" :to="{ path: '/incidents', query: { id: entry.id, caseId: candidateId } }"
              :aria-current="entry.id === selected ? 'true' : undefined">
              <b>{{ entry.title }}</b>
              <div>{{ repairs[entry.status] }} · {{ entry.caseIds.length }} 件關聯</div>
            </RouterLink>
          </div>
          <ElButton v-if="cursor" class="more" :disabled="listing" @click="more">載入更多</ElButton>
        </section>
      </div>
      <div v-if="item">
        <section>
          <small>{{ repairs[item.status] }} · 版本 {{ item.version }}</small>
          <h2>{{ item.title }}</h2>
          <p>{{ item.description }}</p>
          <p>共同原因　{{ item.cause || '待查證' }}</p>
          <p>修復進度　{{ item.progress || '尚未更新' }}</p>
          <p>建議回覆　{{ item.suggestedReply || '尚未提供' }}</p>
          <form v-if="engineer" @input="update.dirty = true" @submit.prevent="repair">
            <fieldset :disabled="busy">
              <label>修復狀態<select v-model="update.status" required>
                <option value="investigating">調查中</option>
                <option value="mitigated">已緩解</option>
                <option value="fixed">已修復</option>
              </select></label>
              <label>共同原因<textarea v-model.trim="update.cause" /></label>
              <label>修復進度<textarea v-model.trim="update.progress" required /></label>
              <label>建議回覆<textarea v-model.trim="update.suggestedReply" /></label>
              <p>進度共用於關聯案件，回覆與結案仍須逐案處理。</p>
              <ElButton type="primary" native-type="submit" :disabled="busy || !update.progress">更新修復進度</ElButton>
            </fieldset>
          </form>
        </section>
        <section>
          <h2>關聯案件 · {{ item.caseIds.length }}</h2>
          <div class="list">
            <div v-for="caseId in item.caseIds" :key="caseId" class="bar">
              <RouterLink :to="'/cases/' + encodeURIComponent(caseId)">{{ caseId }}</RouterLink>
              <ElButton v-if="engineer" size="small" :disabled="busy" @click="unlink(caseId)">解除關聯</ElButton>
            </div>
          </div>
          <form v-if="engineer" @submit.prevent="associate">
            <fieldset :disabled="busy">
              <label>案件識別碼（以逗號或換行分隔）<textarea v-model.trim="link.ids" rows="3" required /></label>
              <label>關聯原因<textarea v-model.trim="link.reason" required /></label>
              <ElButton type="primary" native-type="submit" :disabled="busy || !caseIds.length || !link.reason">
                確認關聯 {{ caseIds.length }} 件
              </ElButton>
            </fieldset>
          </form>
        </section>
      </div>
      <div v-else-if="engineer && data && !selected">
        <section>
          <h2>登記系統異常</h2>
          <form @submit.prevent="register">
            <fieldset :disabled="busy">
              <label>異常標題<input v-model.trim="create.title" required /></label>
              <label>影響範圍與說明<textarea v-model.trim="create.description" rows="4" /></label>
              <ElButton type="primary" native-type="submit" :disabled="busy || !create.title">登記異常</ElButton>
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
.find select { width: auto; margin: 0; }
.find input { flex: 1 1 140px; width: auto; margin: 0; }
.list > a, .list > div { padding: 10px; border-top: 1px solid var(--line); }
.list > a { display: block; text-decoration: none; }
.list > a div { color: var(--muted); }
.list > a[aria-current=true] { border-left: 4px solid var(--accent); background: color-mix(in srgb, var(--accent) 9%, transparent); }
</style>
