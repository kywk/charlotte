<script setup lang="ts">
import { computed, onMounted, onUnmounted, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { api, roleNames } from './api'
import { useSession } from './session'

const session = useSession()
const route = useRoute()
const router = useRouter()
const dark = shallowRef(false)
const leaving = shallowRef(false)
const identity = computed(() => JSON.stringify(session.user))
const denied = computed(() => route.path === '/members' && !session.canManage)
watch(dark, value => document.documentElement.classList.toggle('dark', value))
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
  document.addEventListener('visibilitychange', refresh)
  timer = window.setInterval(refresh, 30000)
})
onUnmounted(() => {
  window.removeEventListener('focus', refresh)
  document.removeEventListener('visibilitychange', refresh)
  clearInterval(timer)
})
</script>

<template>
  <header>
    <strong class="brand"><span aria-hidden="true"></span>Charlotte</strong>
    <div v-if="session.user" class="account">
      租戶 {{ session.user.tenantId }}　<b>{{ session.user.userId }}</b> · {{ roleNames(session.user.roles) }}
    </div>
    <ElButton text @click="dark = !dark">{{ dark ? '淺色' : '深色' }}模式</ElButton>
    <ElButton v-if="session.user" plain @click="logout">登出</ElButton>
  </header>
  <div v-if="session.user" class="workspace">
    <nav aria-label="主要導覽">
      <RouterLink to="/">工作台</RouterLink>
      <RouterLink v-if="session.canManage" to="/members">成員管理</RouterLink>
      <ElButton text :loading="session.checking" @click="session.verify()">重新驗證</ElButton>
    </nav>
    <main :key="identity">
      <section v-if="denied" role="alert">
        <h1>無權讀取成員清單</h1>
        <RouterLink to="/">返回工作台</RouterLink>
      </section>
      <RouterView v-else-if="route.path !== '/login'" />
    </main>
  </div>
  <main v-else-if="!leaving && route.path === '/login'"><RouterView /></main>
</template>
