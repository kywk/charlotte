<script setup lang="ts">
import { reactive, shallowRef } from 'vue'
import { useRouter } from 'vue-router'
import { ElButton, ElInput } from 'element-plus'
import 'element-plus/theme-chalk/el-input.css'
import { api, outage, type Login } from './api'
import { useSession } from './session'

const session = useSession()
const router = useRouter()
const form = reactive<Login>({ tenant: '', username: '', password: '' })
const method = shallowRef<'login' | 'ldap'>('login')
const busy = shallowRef(false)

async function login() {
  if (busy.value) return
  busy.value = true
  session.notice = ''
  try {
    session.set(await api[method.value](form))
    await router.replace('/')
  } catch (cause) {
    session.notice = outage(cause) ? outage(cause) + '請稍後再登入。' : '登入失敗，請確認租戶、帳號與密碼，或聯絡管理員。'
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
  <div class="poster">
    <img src="/brand/login-art.png" alt="">
    <strong>Charlotte</strong>
    <span>事件調查工作台</span>
  </div>
  <div class="login">
    <h1>登入工作台</h1>
    <p v-if="session.notice" role="alert">{{ session.notice }}</p>
    <label for="tenant">租戶代碼</label>
    <ElInput id="tenant" v-model.trim="form.tenant" maxlength="128" placeholder="輸入所屬租戶代碼" />
    <ElButton class="wide" plain :disabled="busy || !form.tenant" @click="enterprise">企業登入</ElButton>
    <div class="divider">或選擇登入方式</div>
    <form @submit.prevent="login">
      <div class="methods" role="radiogroup" aria-label="登入方式">
        <label><input v-model="method" type="radio" name="method" value="login" :disabled="busy" />本機</label>
        <label><input v-model="method" type="radio" name="method" value="ldap" :disabled="busy" />LDAP</label>
      </div>
      <label for="username">帳號</label>
      <ElInput id="username" v-model.trim="form.username" autocomplete="username" required />
      <label for="password">密碼</label>
      <ElInput id="password" v-model="form.password" type="password" autocomplete="current-password" required />
      <ElButton class="wide" type="primary" native-type="submit" :loading="busy"
        :disabled="!form.tenant || !form.username || !form.password">{{ method === 'ldap' ? 'LDAP 登入' : '本機登入' }}</ElButton>
    </form>
  </div>
</template>

<style scoped>
.poster {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  gap: 12px; padding: 32px; color: var(--accent); background: var(--tint);
  font-size: 18px; font-weight: 600; letter-spacing: 2px;
}
.poster strong { font: 700 clamp(36px, 4vw, 54px)/1.1 Inter, sans-serif; color: var(--color-text-primary); letter-spacing: -.04em; }
.poster img { width: min(100%, 670px); height: min(46dvh, 430px); object-fit: contain; mix-blend-mode: multiply; }
:global(html.dark) .poster img { mix-blend-mode: normal; padding: 12px; border-radius: var(--radius-lg); background: #f3f1f8; }
.login { align-self: center; width: min(calc(100% - 48px), 400px); margin: 68px auto 40px; --el-component-size: 48px; }
.login h1 { font-size: 28px; }
.login :deep(.el-input__wrapper) { border-radius: var(--radius-sm); }
.wide { width: 100%; margin-top: 20px; height: 48px; }
.wide.is-plain:not(:disabled) { color: var(--accent); border-color: currentColor; }
.methods { display: flex; justify-content: center; gap: 24px; }
.methods label { display: flex; align-items: center; gap: 6px; margin-bottom: 0; cursor: pointer; }
.divider { display: flex; gap: 12px; align-items: center; margin-top: 24px; color: var(--muted); }
.divider::before,.divider::after { content: ''; flex: 1; border-top: 1px solid var(--line); }
@media (max-width: 800px) {
  .poster { padding: 16px; font-size: 14px; gap: 4px; }
  .poster strong { font-size: 28px; }
  .poster img { height: 114px; max-width: calc(100vw - 200px); }
  .login { margin: 24px auto; }
}
@media (max-height: 720px) and (max-width: 800px), (max-height: 480px) {
  .poster { display: none; }
  .login { margin-top: 64px; }
}
</style>
