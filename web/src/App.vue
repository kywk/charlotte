<script setup lang="ts">
import Sidebar from './Sidebar.vue'
import UiIcon from './UiIcon.vue'
import { computed, nextTick, onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { api, roleNames } from './api'
import { useDesk } from './desk'
import { useDirectory } from './directory'
import { useRouteFocus } from './focus'
import { useI18n, type MessageKey } from './i18n'
import LocaleSelect from './LocaleSelect.vue'
import NoticeLink from './NoticeLink.vue'
import { usePreferences } from './preferences'
import ThemeSelect from './ThemeSelect.vue'
import { opening, unopened } from './router'
import { useSession } from './session'

const { t } = useI18n()
const session = useSession()
const desk = useDesk()
const directory = useDirectory()
const route = useRoute()
const router = useRouter()
const prefs = usePreferences()
const media = window.matchMedia('(prefers-color-scheme: dark)')
const systemDark = shallowRef(media.matches)
const onThemeMedia = (event: MediaQueryListEvent) => { systemDark.value = event.matches }
media.addEventListener('change', onThemeMedia)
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
  menu.value = false
  void nextTick(() => searchBox.value?.select())
}
function reopen() {
  location.assign(unopened.value)
}
const menuButton = useTemplateRef('menuButton')
const key = 'charlotte.sidebar.collapsed'
const narrow = matchMedia('(max-width: 960px)')
const compact = matchMedia('(max-width: 1279px)')
const mobile = shallowRef(narrow.matches)
const collapsed = shallowRef(false)
function layout() {
  mobile.value = narrow.matches
  menu.value = false
  let saved = null
  try { saved = localStorage.getItem(key) } catch { /* Browser storage may be disabled. */ }
  collapsed.value = !mobile.value && (saved === null ? compact.matches : saved === 'true')
}
layout()
function toggle() {
  if (mobile.value) menu.value = !menu.value
  else {
    collapsed.value = !collapsed.value
    try { localStorage.setItem(key, String(collapsed.value)) } catch { /* Keep this tab usable. */ }
  }
}
watch(() => route.fullPath, () => { menu.value = false })
function closeMenu() {
  if (!menu.value) return
  menu.value = false
  void nextTick(() => menuButton.value?.focus())
}
function skip() {
  document.querySelector('main')?.focus()
}
const identity = computed(() => JSON.stringify(session.user))
const canManageSources = computed(() => session.canManage && session.user?.roles.includes('admin'))
const pageNames: Record<string, MessageKey> = {
  knowledge: 'nav.knowledge', metrics: 'nav.metrics', settings: 'nav.settings',
  deliveries: 'nav.deliveries', audit: 'nav.audit',
}
const page = computed(() => route.meta.page as keyof typeof pageNames | undefined)
const denied = computed(() => {
  if (page.value) return !session.pages[page.value as keyof typeof session.pages]
  if (route.meta.sources) return !canManageSources.value
  if (route.meta.write) return !session.canWrite
  if (route.meta.cases) return !session.canRead
  return (route.meta.provider || route.path === '/members') && !session.canManage
})
const subject = computed(() => page.value ? t(pageNames[page.value]!) : route.meta.cases ? t('denied.cases') : route.meta.sources ? t('denied.sources')
  : route.meta.provider ? t('denied.provider') : t('denied.members'))
const routeTitle = computed(() => route.meta.titleKey ? t(route.meta.titleKey as MessageKey) : (route.meta.title as string | undefined))
watch(identity, () => {
  menu.value = false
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
    session.notice = t('alert.logoutUnconfirmed')
  } finally {
    leaving.value = false
  }
}

let lastRefresh = 0
function refresh() {
  if (!session.user || document.hidden) return
  const now = Date.now()
  if (now - lastRefresh < 5000) return
  lastRefresh = now
  void session.verify()
}
function onSearchEscape() {
  if (words.value) words.value = ''
  else searchBox.value?.blur()
}
let timer: number
onMounted(() => {
  narrow.addEventListener('change', layout)
  compact.addEventListener('change', layout)
  window.addEventListener('focus', refresh)
  window.addEventListener('keydown', shortcut)
  window.addEventListener('online', connectivity)
  window.addEventListener('offline', connectivity)
  document.addEventListener('visibilitychange', refresh)
  timer = window.setInterval(refresh, 30000)
})
onUnmounted(() => {
  media.removeEventListener('change', onThemeMedia)
  narrow.removeEventListener('change', layout)
  compact.removeEventListener('change', layout)
  window.removeEventListener('focus', refresh)
  window.removeEventListener('keydown', shortcut)
  window.removeEventListener('online', connectivity)
  window.removeEventListener('offline', connectivity)
  document.removeEventListener('visibilitychange', refresh)
  clearInterval(timer)
})
</script>

<template>
  <a :inert="menu" class="skip" href="#main" @click.prevent="skip">{{ t('app.skipToMain') }}</a>
  <div v-if="opening" class="opening" aria-hidden="true"></div>
  <p v-if="unopened" class="unopened" role="alert">{{ t('alert.unopened') }}
    <ElButton @click="reopen">{{ t('app.reopen') }}</ElButton></p>
  <div v-if="session.user" class="workspace" :class="{ collapsed }">
    <Sidebar :key="identity" :drawer="menu" :can-manage-sources="!!canManageSources" @close="closeMenu" @logout="logout" />
    <div class="content" :inert="menu">
      <header>
        <button ref="menuButton" class="toggle" aria-controls="sidebar" :aria-expanded="mobile ? menu : !collapsed"
          :aria-label="mobile ? t('nav.menu') : collapsed ? t('nav.expandSidebar') : t('nav.collapseSidebar')" @click="toggle">
          <UiIcon v-if="mobile" name="menu" />
          <svg v-else width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor"
            stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="3" y="4" width="14" height="12" rx="2" />
            <path d="M7.5 4v12" />
          </svg>
        </button>
        <strong>{{ routeTitle }}</strong>
        <RouterLink v-if="mobile && session.canWrite" to="/cases/new" class="intake"><UiIcon name="add" />{{ t('nav.newCase') }}</RouterLink>
        <div v-if="session.user" class="account">
          <b :title="session.user.userId">{{ session.user.userId }}</b><span>{{ t('app.tenant') }} {{ session.user.tenantId }} · {{ roleNames(session.user.roles) }}</span>
        </div>
        <form v-if="session.canRead" class="search" role="search" :aria-label="t('search.region')" autocomplete="off" @submit.prevent="search">
          <input ref="searchBox" v-model.trim="words" type="search" maxlength="200" enterkeyhint="search" :aria-label="t('search.label')" :placeholder="t('search.placeholder')"
            :aria-keyshortcuts="mac ? 'Meta+K' : 'Control+K'" @keydown.escape="onSearchEscape">
          <kbd v-if="!words" aria-hidden="true">{{ mac ? '⌘K' : 'Ctrl K' }}</kbd>
          <ElButton native-type="submit" :aria-label="t('search.submit')"><UiIcon name="search" /></ElButton>
        </form>
        <NoticeLink v-if="session.canRead" :key="identity" />
        <ThemeSelect :label="t('app.theme')" />
      </header>
      <main id="main" :key="identity" tabindex="-1">
        <p v-if="offline" role="alert">{{ t('alert.offline') }}</p>
        <p v-else-if="session.unverified" role="alert">{{ t('alert.unverified') }}
          <ElButton :aria-busy="session.checking" @click="session.verify()">{{ t('app.verifyAgain') }}</ElButton></p>
        <p v-if="prefs.error" role="alert">{{ prefs.error }}
          <ElButton :disabled="prefs.busy" @click="prefs.retry()">{{ t('app.retry') }}</ElButton></p>
        <section v-if="denied" role="alert">
          <h1>{{ t('denied.title', { subject }) }}</h1>
          <RouterLink to="/">{{ t('app.returnHome') }}</RouterLink>
        </section>
        <RouterView v-else-if="route.path !== '/login'" />
      </main>
    </div>
  </div>
  <main v-else-if="!leaving && route.path === '/login'" id="main" class="entry" tabindex="-1">
    <RouterView />
    <div class="entry-controls">
      <LocaleSelect :label="t('app.language')" />
      <ThemeSelect :label="t('app.theme')" />
    </div>
  </main>
</template>
