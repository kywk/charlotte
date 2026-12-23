import { computed, shallowRef } from 'vue'
import { defineStore } from 'pinia'
import { api, HttpError, type Session } from './api'

export const useSession = defineStore('session', () => {
  const user = shallowRef<Session>()
  const notice = shallowRef('')
  const checking = shallowRef(false)
  const canManage = computed(() => user.value?.permissions.includes('members:manage'))
  const canRead = computed(() => user.value?.permissions.includes('cases:read'))
  const canWrite = computed(() => canRead.value && user.value?.permissions.includes('cases:write'))
  const canReview = computed(() => user.value?.permissions.includes('knowledge:review'))

  function set(next?: Session, message = '') {
    user.value = next
    notice.value = message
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
      set(undefined, denied
        ? previous ? '登入已失效或帳號已停用，請重新登入。' : ''
        : '無法確認登入狀態，請檢查連線後再試。')
    } finally {
      checking.value = false
    }
  }

  return { user, notice, checking, canManage, canRead, canWrite, canReview, set, verify }
})
