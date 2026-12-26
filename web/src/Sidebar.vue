<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { roleNames } from './api'
import { useSession } from './session'
import ThemeSelect from './ThemeSelect.vue'
import UiIcon from './UiIcon.vue'

const props = defineProps<{ drawer: boolean; canManageSources: boolean }>()
const emit = defineEmits<{ close: []; logout: [] }>()
const session = useSession()
const route = useRoute()
const more = shallowRef(false)
const trigger = useTemplateRef('trigger')
const panel = useTemplateRef('panel')
const signout = useTemplateRef('signout')
const sidebar = useTemplateRef('sidebar')
const groups = computed(() => [
  { title: '工作區', links: [
    ['/', 'home', '工作台', true],
    ['/cases', 'cases', '案件中心', session.canRead],
    ['/incidents', 'incidents', '系統異常', session.canRead],
    ['/knowledge', 'book', '知識庫', session.pages.knowledge],
    ['/statistics', 'chart', '統計', session.pages.metrics],
  ] as const },
  { title: '管理', links: [
    ['/members', 'users', '成員管理', session.canManage],
    ['/analysis-provider', 'network', '分析管道', session.canManage],
    ['/log-sources', 'logs', '日誌來源管理', props.canManageSources],
    ['/settings', 'settings', '站點設定', session.pages.settings],
    ['/deliveries', 'bell', '投遞紀錄', session.pages.deliveries],
    ['/audit', 'audit', '稽核紀錄', session.pages.audit],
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
    <RouterLink class="brand" to="/" aria-label="Charlotte 首頁" @click="navigate">
      <img src="/brand/mark.svg" width="38" height="38" alt=""><span>Charlotte</span>
    </RouterLink>
    <button v-if="drawer" class="close" aria-label="關閉導覽" @click="emit('close')"><UiIcon name="close" /></button>
    <nav aria-label="主要導覽">
      <RouterLink v-if="session.canWrite" to="/cases/new" class="intake" aria-label="新增報案" @click="navigate">
        <UiIcon name="add" /><span>新增報案</span>
      </RouterLink>
      <template v-for="group in groups" :key="group.title">
        <div class="group">{{ group.title }}</div>
        <RouterLink v-for="[to, icon, label] in group.links" :key="to" :to="to" :aria-label="label"
          v-bind="to === '/cases' && route.path.startsWith('/cases/') && route.path !== '/cases/new' ? { 'aria-current': 'true' } : {}"
          @click="navigate"><UiIcon :name="icon" /><span>{{ label }}</span></RouterLink>
      </template>
      <button aria-label="重新驗證" :aria-busy="session.checking" @click="session.verify()">
        <UiIcon name="refresh" /><span>重新驗證</span>
      </button>
    </nav>
    <button ref="trigger" class="more" aria-label="更多功能" :aria-expanded="more" aria-controls="extra" @click="more = !more">
      <UiIcon name="more" /><span>更多功能</span>
    </button>
    <div v-if="more && session.user" id="extra" ref="panel" role="group" aria-label="更多功能">
      <b>{{ session.user.userId }}</b>
      <div>租戶 {{ session.user.tenantId }} · {{ roleNames(session.user.roles) }}</div>
      <template v-for="group in groups" :key="group.title">
        <div class="group">{{ group.title }}</div>
        <RouterLink v-for="[to, icon, label] in group.links" :key="to" :to="to" @click="navigate">
          <UiIcon :name="icon" />{{ label }}
        </RouterLink>
      </template>
      <div class="group">個人</div>
      <RouterLink v-if="session.canRead" to="/notifications" @click="navigate"><UiIcon name="bell" />通知</RouterLink>
      <ThemeSelect label="外觀設定" />
      <button ref="signout" class="signout" @click="emit('logout')"><UiIcon name="logout" />登出</button>
    </div>
  </aside>
</template>
