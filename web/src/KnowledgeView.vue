<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { ElButton } from 'element-plus'
import { json } from './api'
import ArticleView from './ArticleView.vue'
import type { Page } from './desk'
import { articleStates, caution, type Article } from './knowledge'
import { useDetail } from './useDetail'
import { useSession } from './session'

type Scope = Article['status'] | 'mine'
const route = useRoute()
const session = useSession()
const selected = computed(() => typeof route.query.id === 'string' ? route.query.id : '')
const scopes: Partial<Record<Scope, string>> = session.canReview
  ? { proposed: '待審', approved: '已核准', rejected: '已駁回', withdrawn: '已撤回' }
  : { approved: '可參考案例', mine: '我的提案' }
const scope = shallowRef<Scope>(session.canReview ? 'proposed' : 'approved')
const text = shallowRef('')
const query = shallowRef('')
const loadingMore = shallowRef(false)

// Others only ever see approved articles, and never why they were approved.
const own = (item: Article) => item.status !== 'approved' || !!item.reviewReason

async function fetchPage(signal?: AbortSignal, cursor?: string) {
  const mine = scope.value === 'mine'
  const items: Article[] = []
  let next = cursor
  do {
    const page: Page<Article> = await json('/knowledge?' + new URLSearchParams({
      ...(mine ? { limit: '200' } : { status: scope.value }),
      ...(!mine && query.value && { q: query.value }), ...(next && { cursor: next }),
    }), { signal })
    items.push(...mine ? page.items.filter(own) : page.items)
    next = page.nextCursor
  } while (mine && next)
  return { items, cursor: next }
}

async function load(signal: AbortSignal) {
  const { items, cursor } = await fetchPage(signal)
  return { items, cursor, more: !!cursor }
}

// The search text stays in memory and never enters the address bar.
const { data, busy, error, reload } = useDetail(() => JSON.stringify([scope.value, query.value]), load, () => {},
  { 400: '搜尋文字請在 200 字以內。' })
const empty = computed(() => query.value ? '沒有符合的案例。請依本案證據繼續查證。'
  : scope.value === 'proposed' ? '目前沒有待審案例。' : scope.value === 'mine' ? '尚未提出案例。可在已解決或結案的案件中提出。' : '尚無案例。')

function search() {
  if (query.value === text.value) void reload()
  else query.value = text.value
}

function choose(next: Scope) {
  scope.value = next
  query.value = text.value = ''
}

async function more() {
  if (!data.value?.cursor || busy.value || loadingMore.value) return
  loadingMore.value = true
  try {
    const next = await fetchPage(undefined, data.value.cursor)
    if (data.value) {
      data.value = {
        items: [...data.value.items, ...next.items],
        cursor: next.cursor,
        more: !!next.cursor,
      }
    }
  } catch {
    void reload()
  } finally {
    loadingMore.value = false
  }
}
</script>

<template>
  <div class="detail">
    <h1>知識庫</h1>
    <p>{{ caution }}</p>
    <div class="columns">
      <section aria-labelledby="articles">
        <h2 id="articles">案例</h2>
        <div class="scopes" role="group" aria-label="案例範圍">
          <button v-for="(name, key) in scopes" :key="key" type="button" :aria-pressed="scope === key" @click="choose(key)">{{ name }}</button>
        </div>
        <div v-if="scope !== 'mine'" role="search">
          <form class="find" autocomplete="off" @submit.prevent="search">
            <label>搜尋症狀、錯誤碼或解法<input v-model.trim="text" type="search" maxlength="200" enterkeyhint="search"></label>
            <ElButton native-type="submit" type="primary">搜尋</ElButton>
          </form>
        </div>
        <p v-if="error" role="alert">{{ error }} <ElButton :disabled="busy" @click="reload()">重新載入</ElButton></p>
        <p role="status">{{ data ? data.items.length ? data.items.length + (data.more ? ' 筆以上' : ' 筆') : empty : busy ? '正在讀取案例…' : '' }}</p>
        <ul v-if="data?.items.length" class="list">
          <li v-for="item in data.items" :key="item.id">
            <RouterLink :to="{ path: '/knowledge', query: { id: item.id } }" :aria-current="item.id === selected ? 'true' : undefined">
              <b>{{ item.title }}</b>
              <span v-if="scope === 'mine'" class="state">{{ articleStates[item.status] }}</span>
              <span class="excerpt">{{ item.symptoms }}</span>
              <span v-if="scope === 'mine' && item.reviewReason">審核理由　{{ item.reviewReason }}</span>
            </RouterLink>
          </li>
        </ul>
        <ElButton v-if="data?.more" :disabled="busy || loadingMore" :loading="loadingMore" @click="more">載入更多</ElButton>
      </section>
      <ArticleView v-if="selected" :id="selected" @changed="reload()" />
    </div>
  </div>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.columns section + section { margin-top: 0; }
.scopes { display: flex; flex-wrap: wrap; gap: 8px; }
.scopes button { padding: 8px 14px; border: 1px solid var(--line); border-radius: 6px; background: var(--panel); color: inherit; font: inherit; cursor: pointer; }
.scopes button[aria-pressed=true] { border-color: var(--accent); color: var(--accent); font-weight: 700; text-decoration: underline; text-underline-offset: 4px; }
.find { display: flex; flex-wrap: wrap; align-items: end; gap: 0 8px; }
.find label { flex: 1 1 200px; margin-bottom: 0; }
.find .el-button { margin-bottom: 12px; }
.list { list-style: none; margin: 0 0 12px; padding: 0; }
.list a { display: grid; gap: 2px; padding: 12px 8px; border-top: 1px solid var(--line); color: inherit; text-decoration: none; }
.list a:hover b { text-decoration: underline; }
.list a[aria-current] { border-left: 4px solid var(--accent); }
.excerpt { overflow: hidden; color: var(--muted); display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.state { color: var(--accent); }
</style>
