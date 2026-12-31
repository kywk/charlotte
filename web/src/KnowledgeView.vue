<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { useRoute } from 'vue-router'
import { ElButton } from 'element-plus'
import { json } from './api'
import ArticleView from './ArticleView.vue'
import type { Page } from './desk'
import { articleStates, type Article } from './knowledge'
import { useDetail } from './useDetail'
import { useSession } from './session'
import TabList from './TabList.vue'
import { t } from './i18n'
import { tabId } from './tabs'

type Scope = Article['status'] | 'mine'
const route = useRoute()
const session = useSession()
const selected = computed(() => typeof route.query.id === 'string' ? route.query.id : '')
const scopes: Partial<Record<Scope, string>> = session.canReview
  ? { get proposed() { return t('knowledge.tab.proposed') }, get approved() { return t('article.status.approved') }, get rejected() { return t('article.status.rejected') }, get withdrawn() { return t('article.status.withdrawn') } }
  : { get approved() { return t('knowledge.tab.reference') }, get mine() { return t('knowledge.tab.mine') } }
const tabs = Object.entries(scopes).map(([key, label]) => ({ key, label }))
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
  { get 400() { return t('knowledge.error.query') } })
const empty = computed(() => query.value ? t('knowledge.noMatch')
  : scope.value === 'proposed' ? t('knowledge.noneToReview') : scope.value === 'mine' ? t('knowledge.noneMine') : t('knowledge.none'))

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
    <div class="ds-head"><h1 class="ds-title">{{ t('nav.knowledge') }}</h1><p class="ds-lead">{{ t('article.caution') }}</p></div>
    <TabList id="articles" :model-value="scope" :label="t('knowledge.scope')" :tabs="tabs" panel="articles-panel" @update:model-value="choose($event as Scope)" />
    <div class="columns">
      <section id="articles-panel" class="ds-panel" role="tabpanel" :aria-labelledby="tabId('articles', scope)">
        <div v-if="scope !== 'mine'" role="search">
          <form class="find" autocomplete="off" @submit.prevent="search">
            <label>{{ t('knowledge.search') }}<input v-model.trim="text" type="search" maxlength="200" enterkeyhint="search"></label>
            <ElButton native-type="submit">{{ t('nav.search') }}</ElButton>
          </form>
        </div>
        <p v-if="error" role="alert">{{ error }} <ElButton :disabled="busy" @click="reload()">{{ t('app.reload') }}</ElButton></p>
        <p role="status">{{ data ? data.items.length ? t(data.more ? 'knowledge.countMore' : 'knowledge.count', { n: data.items.length, count: data.items.length }) : empty : busy ? t('article.loadingList') : '' }}</p>
        <ul v-if="data?.items.length" class="list">
          <li v-for="item in data.items" :key="item.id">
            <RouterLink :to="{ path: '/knowledge', query: { id: item.id } }" :aria-current="item.id === selected ? 'true' : undefined">
              <b>{{ item.title }}</b>
              <span v-if="scope === 'mine'" class="state">{{ articleStates[item.status] }}</span>
              <span class="excerpt">{{ item.symptoms }}</span>
              <span v-if="scope === 'mine' && item.reviewReason">{{ t('knowledge.reason', { text: item.reviewReason }) }}</span>
            </RouterLink>
          </li>
        </ul>
        <ElButton v-if="data?.more" :disabled="busy || loadingMore" :loading="loadingMore" @click="more">{{ t('common.more') }}</ElButton>
      </section>
      <ArticleView v-if="selected" :id="selected" @changed="reload()" />
    </div>
  </div>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
.columns > .ds-panel { margin-top: 0; }
.find { display: flex; flex-wrap: wrap; align-items: end; gap: 0 8px; }
.find label { flex: 1 1 200px; margin-bottom: 0; }
.find .el-button { margin-bottom: 12px; }
.list { list-style: none; margin: 0 0 12px; padding: 0; }
.list a { display: grid; gap: 2px; padding: 11px; border: 1px solid transparent; border-radius: 8px; color: inherit; text-decoration: none; }
.list a:hover b { text-decoration: underline; }
.list a[aria-current] { border-color: color-mix(in srgb, var(--accent) 45%, var(--line)); background: var(--tint); }
.excerpt { overflow: hidden; color: var(--muted); display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; }
.state { color: var(--accent); }
</style>
