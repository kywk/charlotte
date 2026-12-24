import { computed, shallowRef } from 'vue'
import { defineStore } from 'pinia'
import { api, HttpError, type Session } from './api'

export const useSession = defineStore('session', () => {
  const user = shallowRef<Session>()
  const notice = shallowRef('')
  const checking = shallowRef(false)
  // The last check got no answer. Nothing was revoked, so work in progress stays.
  const unverified = shallowRef(false)
  const canManage = computed(() => user.value?.permissions.includes('members:manage'))
  const canRead = computed(() => user.value?.permissions.includes('cases:read'))
  const has = (grant: string) => user.value?.permissions.includes(grant)
  // Mirrors the server's checks for whole pages.
  const pages = computed(() => ({
    metrics: canRead.value && has('metrics:read'),
    knowledge: canRead.value || has('knowledge:review'),
    settings: canManage.value || user.value?.roles.includes('support_lead'),
    deliveries: canManage.value,
    audit: has('audit:read'),
  }))
  const canReview = computed(() => has('knowledge:review'))
  const canWrite = computed(() => canRead.value && user.value?.permissions.includes('cases:write'))

  function set(next?: Session, message = '') {
    user.value = next
    notice.value = message
    unverified.value = false
  }

  async function verify() {
    if (checking.value) return
    const previous = user.value
    checking.value = true
    try {
      const next = await api.me()
      if (previous === user.value) set(next)
    } catch (error) {
      if (previous !== user.value) return
      const denied = error instanceof HttpError && [401, 403].includes(error.status)
      // The server still authorizes every request, so keeping the screen grants nothing new.
      if (!denied && previous) unverified.value = true
      else set(undefined, denied
        ? previous ? '登入已失效或帳號已停用，請重新登入。' : ''
        : '無法確認登入狀態，請檢查連線後再試。')
    } finally {
      checking.value = false
    }
  }

  return { user, notice, checking, unverified, canManage, canRead, canWrite, canReview, pages, set, verify }
})
