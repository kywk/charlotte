<script setup lang="ts">
import { onMounted, reactive, shallowRef } from 'vue'
import { useRouter } from 'vue-router'
import { ElButton, ElInput } from 'element-plus'
import 'element-plus/theme-chalk/el-input.css'
import { api, outage, type Login } from './api'
import { useI18n } from './i18n'
import { useSession } from './session'

const { t, locale } = useI18n()
const session = useSession()
const router = useRouter()
const form = reactive<Login>({ tenant: '', username: '', password: '' })
const method = shallowRef<'login' | 'ldap'>('login')
const busy = shallowRef(false)

const isDemo = import.meta.env.VITE_DEMO_MODE === '1'
const demoIdentities = [
  { id: 'support', label: 'Support Agent', username: 'support.agent' },
  { id: 'support_lead', label: 'Support Lead', username: 'support.lead' },
  { id: 'engineer', label: 'On-Call Engineer', username: 'eng.oncall' },
  { id: 'admin', label: 'System Admin', username: 'sys.admin' },
] as const
const selectedIdentity = shallowRef<string>(demoIdentities[0].id)

function applyDemoIdentity() {
  if (!isDemo) return
  const chosen = demoIdentities.find(item => item.id === selectedIdentity.value) ?? demoIdentities[0]
  form.tenant = 'demo-tenant'
  form.username = chosen.username
  form.password = 'demo-synthetic-pass'
}

onMounted(() => {
  if (isDemo) applyDemoIdentity()
})

async function login() {
  if (busy.value) return
  busy.value = true
  session.notice = ''
  try {
    session.set(await api[method.value](form))
    await router.replace('/')
  } catch (cause) {
    session.notice = outage(cause) ? outage(cause) + t('login.outageSuffix') : t('login.failed')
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
    <span>{{ t('app.subtitle') }}</span>
  </div>
  <div class="login">
    <h1>{{ t('login.heading') }}</h1>
    <p v-if="session.notice" role="alert">{{ session.notice }}</p>
    <div v-if="isDemo" class="demo-picker">
      <label for="demo-identity">{{ locale === 'en' ? 'Demo Identity (Synthetic Data)' : '示範身分（合成資料）' }}</label>
      <select id="demo-identity" v-model="selectedIdentity" :disabled="busy" @change="applyDemoIdentity">
        <option v-for="identity in demoIdentities" :key="identity.id" :value="identity.id">{{ identity.label }}</option>
      </select>
      <p class="demo-note">{{ locale === 'en' ? 'Select a role to populate synthetic credentials and sign in below.' : '切換角色將自動帶入對應的合成帳號，直接點擊下方登入即可體驗。' }}</p>
    </div>
    <label for="tenant">{{ t('login.tenantLabel') }}</label>
    <ElInput id="tenant" v-model.trim="form.tenant" maxlength="128" :placeholder="t('login.tenantPlaceholder')" />
    <ElButton class="wide" plain :disabled="busy || !form.tenant" @click="enterprise">{{ t('login.enterprise') }}</ElButton>
    <div class="divider">{{ t('login.divider') }}</div>
    <form @submit.prevent="login">
      <div class="methods" role="radiogroup" :aria-label="t('login.methodGroup')">
        <label><input v-model="method" type="radio" name="method" value="login" :disabled="busy" />{{ t('login.methodLocal') }}</label>
        <label><input v-model="method" type="radio" name="method" value="ldap" :disabled="busy" />{{ t('login.methodLdap') }}</label>
      </div>
      <label for="username">{{ t('login.username') }}</label>
      <ElInput id="username" v-model.trim="form.username" autocomplete="username" required />
      <label for="password">{{ t('login.password') }}</label>
      <ElInput id="password" v-model="form.password" type="password" autocomplete="current-password" required />
      <ElButton class="wide" type="primary" native-type="submit" :loading="busy"
        :disabled="!form.tenant || !form.username || !form.password">{{ method === 'ldap' ? t('login.submitLdap') : t('login.submitLocal') }}</ElButton>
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
.demo-picker { margin-top: 16px; padding: 12px 14px; border-radius: var(--radius-md); border: 1px solid var(--accent); background: var(--tint); }
.demo-picker label { margin: 0 0 6px; font-size: 13px; color: var(--accent); }
.demo-picker select { width: 100%; height: 42px; padding: 6px 10px; border: 1px solid var(--field); border-radius: var(--radius-sm); background: var(--panel); color: var(--color-text-primary); font: inherit; }
.demo-note { margin: 6px 0 0; font-size: 12.5px; color: var(--muted); }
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
