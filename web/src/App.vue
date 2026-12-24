<script setup lang="ts">
import UiIcon from './UiIcon.vue'
import { computed, onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { api, roleNames } from './api'
import { useDesk } from './desk'
import { useDirectory } from './directory'
import { useRouteFocus } from './focus'
import NoticeLink from './NoticeLink.vue'
import { themes, usePreferences, type Theme } from './preferences'
import { opening, unopened } from './router'
import { useSession } from './session'

const session = useSession()
const desk = useDesk()
const directory = useDirectory()
const route = useRoute()
const router = useRouter()
const prefs = usePreferences()
const media = window.matchMedia('(prefers-color-scheme: dark)')
const systemDark = shallowRef(media.matches)
media.addEventListener('change', event => { systemDark.value = event.matches })
const dark = computed(() => prefs.theme === 'dark' || prefs.theme === 'system' && systemDark.value)
const leaving = shallowRef(false)
const offline = shallowRef(!navigator.onLine)
function connectivity() {
  offline.value = !navigator.onLine
  if (!offline.value) refresh()
}
useRouteFocus()
const menu = shallowRef(false)
const words = shallowRef('')
function search() {
  if (!words.value) return
  desk.search = words.value
  desk.searches++
  if (route.path !== '/search') void router.push('/search')
}
const searchBox = useTemplateRef('searchBox')
const mac = /Mac|iP(hone|ad)/.test(navigator.userAgent)
function shortcut(event: KeyboardEvent) {
  if (event.key.toLowerCase() !== 'k' || !(mac ? event.metaKey : event.ctrlKey) || event.altKey || event.shiftKey || !searchBox.value) return
  event.preventDefault()
  searchBox.value.select()
}
function reopen() {
  location.assign(unopened.value)
}
const menuButton = useTemplateRef('menuButton')
// The case pages sit under the case list without being that link's own page.
const inCase = computed(() => route.path.startsWith('/cases/') && route.path !== '/cases/new' ? { 'aria-current': 'true' as const } : {})
watch(() => route.fullPath, () => { menu.value = false })
function closeMenu() {
  if (!menu.value) return
  menu.value = false
  menuButton.value?.focus()
}
function skip() {
  document.querySelector('main')?.focus()
}
const identity = computed(() => JSON.stringify(session.user))
const canManageSources = computed(() => session.canManage && session.user?.roles.includes('admin'))
const pageNames = { knowledge: '知識庫', metrics: '統計', settings: '站點設定', deliveries: '投遞紀錄', audit: '稽核紀錄' }
const page = computed(() => route.meta.page as keyof typeof pageNames | undefined)
const denied = computed(() => {
  if (page.value) return !session.pages[page.value]
  if (route.meta.sources) return !canManageSources.value
  if (route.meta.write) return !session.canWrite
  if (route.meta.cases) return !session.canRead
  return (route.meta.provider || route.path === '/members') && !session.canManage
})
const subject = computed(() => page.value ? pageNames[page.value] : route.meta.cases ? '案件資料' : route.meta.sources ? '日誌來源'
  : route.meta.provider ? '分析管道' : '成員清單')
watch(identity, () => {
  desk.$reset()
  directory.reset()
  words.value = ''
  prefs.reset()
  if (session.user) void prefs.load()
}, { flush: 'sync', immediate: true })
watch(dark, value => document.documentElement.classList.toggle('dark', value), { immediate: true })
watch(() => session.user, user => {
  if (!user) void router.replace('/login')
})

async function logout() {
  leaving.value = true
  session.set()
  try {
    await api.logout()
  } catch {
    session.notice = '無法確認伺服器已登出，請勿離開裝置，請重新整理後再試。'
  } finally {
    leaving.value = false
  }
}

function refresh() {
  if (session.user && !document.hidden) void session.verify()
}
let timer: number
onMounted(() => {
  window.addEventListener('focus', refresh)
  window.addEventListener('keydown', shortcut)
  window.addEventListener('online', connectivity)
  window.addEventListener('offline', connectivity)
  document.addEventListener('visibilitychange', refresh)
  timer = window.setInterval(refresh, 30000)
})
onUnmounted(() => {
  window.removeEventListener('focus', refresh)
  window.removeEventListener('keydown', shortcut)
  window.removeEventListener('online', connectivity)
  window.removeEventListener('offline', connectivity)
  document.removeEventListener('visibilitychange', refresh)
  clearInterval(timer)
})
</script>

<template>
  <a class="skip" href="#main" @click.prevent="skip">跳到主要內容</a>
  <div v-if="opening" class="opening" aria-hidden="true"></div>
  <header>
    <strong class="brand"><span aria-hidden="true"></span>Charlotte</strong>
    <div v-if="session.user" class="account">
      <b>{{ session.user.userId }}</b><span>租戶 {{ session.user.tenantId }} · {{ roleNames(session.user.roles) }}</span>
    </div>
    <form v-if="session.canRead" class="search" role="search" aria-label="全域" autocomplete="off" @submit.prevent="search">
      <input ref="searchBox" v-model.trim="words" type="search" maxlength="200" enterkeyhint="search" aria-label="全域搜尋" placeholder="案號、追蹤碼、系統或摘要"
        :aria-keyshortcuts="mac ? 'Meta+K' : 'Control+K'">
      <kbd v-if="!words" aria-hidden="true">{{ mac ? '⌘K' : 'Ctrl K' }}</kbd>
      <ElButton native-type="submit" aria-label="開始全域搜尋"><UiIcon name="search" /></ElButton>
    </form>
    <NoticeLink v-if="session.canRead" :key="identity" />
    <label class="theme">主題
      <select :value="prefs.theme" @change="prefs.setTheme(($event.target as HTMLSelectElement).value as Theme)">
        <option v-for="(label, key) in themes" :key="key" :value="key">{{ label }}</option>
      </select>
    </label>
    <ElButton v-if="session.user" plain @click="logout">登出</ElButton>
  </header>
  <p v-if="unopened" class="unopened" role="alert">無法開啟頁面，可能是連線中斷或版本剛更新。
    <ElButton @click="reopen">重新開啟</ElButton></p>
  <div v-if="session.user" class="workspace">
    <nav aria-label="主要導覽" @keydown.esc="closeMenu">
      <button ref="menuButton" type="button" class="menu" :aria-expanded="menu" aria-controls="nav-links"
        @click="menu = !menu">選單</button>
      <RouterLink v-if="session.canWrite" to="/cases/new" class="intake"><UiIcon name="add" />新增報案</RouterLink>
      <div id="nav-links" class="links" :class="{ open: menu }" @click="menu = false">
        <RouterLink to="/"><UiIcon name="home" />工作台</RouterLink>
        <template v-if="session.canRead">
          <RouterLink to="/cases" v-bind="inCase"><UiIcon name="cases" />案件中心</RouterLink>
          <RouterLink to="/incidents"><UiIcon name="incidents" />系統異常</RouterLink>
        </template>
        <RouterLink v-if="session.pages.knowledge" to="/knowledge"><UiIcon name="book" />知識庫</RouterLink>
        <RouterLink v-if="session.pages.metrics" to="/statistics"><UiIcon name="chart" />統計</RouterLink>
        <RouterLink v-if="session.canManage" to="/members"><UiIcon name="users" />成員管理</RouterLink>
        <RouterLink v-if="session.canManage" to="/analysis-provider"><UiIcon name="incidents" />分析管道</RouterLink>
        <RouterLink v-if="canManageSources" to="/log-sources"><UiIcon name="logs" />日誌來源管理</RouterLink>
        <RouterLink v-if="session.pages.settings" to="/settings"><UiIcon name="settings" />站點設定</RouterLink>
        <RouterLink v-if="session.pages.deliveries" to="/deliveries"><UiIcon name="bell" />投遞紀錄</RouterLink>
        <RouterLink v-if="session.pages.audit" to="/audit"><UiIcon name="logs" />稽核紀錄</RouterLink>
        <ElButton text :aria-busy="session.checking" @click="session.verify()"><UiIcon name="refresh" />重新驗證</ElButton>
      </div>
    </nav>
    <main id="main" :key="identity" tabindex="-1">
      <p v-if="offline" role="alert">目前離線。畫面上的輸入會保留，恢復連線後再送出。</p>
      <p v-else-if="session.unverified" role="alert">暫時無法確認登入狀態，資料可能不是最新。
        <ElButton :aria-busy="session.checking" @click="session.verify()">再次確認</ElButton></p>
      <p v-if="prefs.error" role="alert">{{ prefs.error }}
        <ElButton :disabled="prefs.busy" @click="prefs.retry()">重試</ElButton></p>
      <section v-if="denied" role="alert">
        <h1>無權讀取{{ subject }}</h1>
        <RouterLink to="/">返回工作台</RouterLink>
      </section>
      <RouterView v-else-if="route.path !== '/login'" />
    </main>
  </div>
  <main v-else-if="!leaving && route.path === '/login'" id="main" tabindex="-1"><RouterView /></main>
</template>
