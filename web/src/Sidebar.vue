<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { roleNames } from './api'
import { useI18n } from './i18n'
import LocaleSelect from './LocaleSelect.vue'
import { useSession } from './session'
import ThemeSelect from './ThemeSelect.vue'
import UiIcon from './UiIcon.vue'

const props = defineProps<{ drawer: boolean; canManageSources: boolean }>()
const emit = defineEmits<{ close: []; logout: [] }>()
const { t } = useI18n()
const session = useSession()
const route = useRoute()
const more = shallowRef(false)
const trigger = useTemplateRef('trigger')
const panel = useTemplateRef('panel')
const signout = useTemplateRef('signout')
const sidebar = useTemplateRef('sidebar')
const groups = computed(() => [
  { title: t('nav.group.workspace'), links: [
    ['/', 'home', t('nav.workbench'), true],
    ['/cases', 'cases', t('nav.cases'), session.canRead],
    ['/incidents', 'incidents', t('nav.incidents'), session.canRead],
    ['/knowledge', 'book', t('nav.knowledge'), session.pages.knowledge],
    ['/statistics', 'chart', t('nav.metrics'), session.pages.metrics],
  ] as const },
  { title: t('nav.group.admin'), links: [
    ['/members', 'users', t('nav.members'), session.canManage],
    ['/analysis-provider', 'network', t('nav.provider'), session.canManage],
    ['/log-sources', 'logs', t('nav.logSources'), props.canManageSources],
    ['/settings', 'settings', t('nav.settings'), session.pages.settings],
    ['/deliveries', 'bell', t('nav.deliveries'), session.pages.deliveries],
    ['/audit', 'audit', t('nav.audit'), session.pages.audit],
  ] as const },
].map(group => ({ title: group.title, links: group.links.filter(link => link[3]) })).filter(group => group.links.length))

function dismiss(restore = true) {
  more.value = false
  if (restore) trigger.value?.focus()
}
function escape() {
  if (more.value) dismiss()
  else emit('close')
}
function cycleDrawer(event: KeyboardEvent) {
  if (!props.drawer || event.ctrlKey || event.altKey || event.metaKey) return
  const first = sidebar.value?.querySelector('a')
  const last = signout.value ?? trigger.value
  if (event.target !== (event.shiftKey ? first : last)) return
  event.preventDefault()
  if (event.shiftKey) last?.focus()
  else first?.focus()
}
function outside(event: Event) {
  const target = event.target as Node
  if (more.value && !panel.value?.contains(target) && !trigger.value?.contains(target)) {
    dismiss(event.type === 'pointerdown')
  }
}
function navigate() {
  dismiss(false)
  emit('close')
}
watch(() => props.drawer, open => {
  dismiss(false)
  if (open) void nextTick(() => sidebar.value?.querySelector('a')?.focus())
})
watch(() => route.fullPath, () => dismiss(false))
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('focusin', outside)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('focusin', outside)
})
</script>

<template>
  <div v-if="drawer" class="shade" @click="emit('close')"></div>
  <aside id="sidebar" ref="sidebar" :class="{ drawer }" @keydown.tab="cycleDrawer" @keydown.esc.prevent="escape">
    <RouterLink class="brand" to="/" :aria-label="t('app.homeAria')" @click="navigate">
      <img src="/brand/mark.svg" width="38" height="38" alt=""><span>Charlotte</span>
    </RouterLink>
    <button v-if="drawer" class="close" :aria-label="t('nav.close')" @click="emit('close')"><UiIcon name="close" /></button>
    <nav :aria-label="t('nav.primary')">
      <RouterLink v-if="session.canWrite" to="/cases/new" class="intake" :aria-label="t('nav.newCase')" @click="navigate">
        <UiIcon name="add" /><span>{{ t('nav.newCase') }}</span>
      </RouterLink>
      <template v-for="group in groups" :key="group.title">
        <div class="group">{{ group.title }}</div>
        <RouterLink v-for="[to, icon, label] in group.links" :key="to" :to="to" :aria-label="label"
          v-bind="to === '/cases' && route.path.startsWith('/cases/') && route.path !== '/cases/new' ? { 'aria-current': 'true' } : {}"
          @click="navigate"><UiIcon :name="icon" /><span>{{ label }}</span></RouterLink>
      </template>
      <button :aria-label="t('nav.revalidate')" :aria-busy="session.checking" @click="session.verify()">
        <UiIcon name="refresh" /><span>{{ t('nav.revalidate') }}</span>
      </button>
    </nav>
    <button ref="trigger" class="more" :aria-label="t('nav.more')" :aria-expanded="more" aria-controls="extra" @click="more = !more">
      <UiIcon name="more" /><span>{{ t('nav.more') }}</span>
    </button>
    <div v-if="more && session.user" id="extra" ref="panel" role="group" :aria-label="t('nav.more')">
      <b>{{ session.user.userId }}</b>
      <div>{{ t('app.tenant') }} {{ session.user.tenantId }} · {{ roleNames(session.user.roles) }}</div>
      <template v-for="group in groups" :key="group.title">
        <div class="group">{{ group.title }}</div>
        <RouterLink v-for="[to, icon, label] in group.links" :key="to" :to="to" @click="navigate">
          <UiIcon :name="icon" />{{ label }}
        </RouterLink>
      </template>
      <div class="group">{{ t('nav.group.personal') }}</div>
      <RouterLink v-if="session.canRead" to="/notifications" @click="navigate"><UiIcon name="bell" />{{ t('nav.notifications') }}</RouterLink>
      <ThemeSelect :label="t('app.appearance')" />
      <LocaleSelect :label="t('app.language')" />
      <button ref="signout" class="signout" @click="emit('logout')"><UiIcon name="logout" />{{ t('app.logout') }}</button>
    </div>
  </aside>
</template>
