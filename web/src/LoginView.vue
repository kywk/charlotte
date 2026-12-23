<script setup lang="ts">
import { reactive, shallowRef } from 'vue'
import { useRouter } from 'vue-router'
import { ElButton, ElInput } from 'element-plus'
import { api, type Login } from './api'
import { useSession } from './session'

const session = useSession()
const router = useRouter()
const form = reactive<Login>({ tenant: '', username: '', password: '' })
const busy = shallowRef(false)

async function login() {
  if (busy.value) return
  busy.value = true
  session.notice = ''
  try {
    session.set(await api.login(form))
    await router.replace('/')
  } catch {
    session.notice = '登入失敗，請確認租戶、帳號與密碼，或聯絡管理員。'
  } finally {
    form.password = ''
    busy.value = false
  }
}
function enterprise() {
  location.assign('/api/v1/auth/oidc/start?' + new URLSearchParams({ tenant: form.tenant }))
}
</script>

<template>
  <section class="login">
    <small>CHARLOTTE　/　報案與調查</small>
    <h1>登入工作台</h1>
    <p v-if="session.notice" role="alert">{{ session.notice }}</p>
    <label for="tenant">租戶代碼</label>
    <ElInput id="tenant" v-model.trim="form.tenant" maxlength="128" placeholder="輸入所屬租戶代碼" />
    <ElButton class="wide" plain :disabled="busy || !form.tenant" @click="enterprise">企業登入</ElButton>
    <div class="divider">或使用本機帳號</div>
    <form @submit.prevent="login">
      <label for="username">帳號</label>
      <ElInput id="username" v-model.trim="form.username" autocomplete="username" required />
      <label for="password">密碼</label>
      <ElInput id="password" v-model="form.password" type="password" autocomplete="current-password" required />
      <ElButton class="wide" type="primary" native-type="submit" :loading="busy"
        :disabled="!form.tenant || !form.username || !form.password">本機登入</ElButton>
    </form>
  </section>
</template>

<style scoped>
.login { width: min(100%, 420px); margin: 5vh auto; border-top: 4px solid var(--accent); }
.wide { width: 100%; margin-top: 20px; height: 42px; }
.divider { display: flex; gap: 12px; align-items: center; margin-top: 24px; color: var(--muted); font-size: 13px; }
.divider::before,.divider::after { content: ''; flex: 1; border-top: 1px solid var(--line); }
</style>
