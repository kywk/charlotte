<script setup lang="ts">
import UiIcon from './UiIcon.vue'
import { onScopeDispose } from 'vue'
import { useI18n } from './i18n'
import { useNotices } from './notices'

const { t } = useI18n()
const notices = useNotices()
let lastPoll = 0
function poll() {
  if (document.hidden) return
  const now = Date.now()
  if (now - lastPoll < 5000) return
  lastPoll = now
  void notices.refresh()
}
poll()
const timer = window.setInterval(poll, 30000)
document.addEventListener('visibilitychange', poll)
onScopeDispose(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', poll)
  notices.reset()
})
</script>

<template>
  <RouterLink to="/notifications" class="notices">
    <UiIcon name="bell" /><span class="label">{{ t('nav.notifications') }}<template v-if="notices.unread">　</template></span><b v-if="notices.unread">{{ notices.unread }}{{ notices.older ? '+' : '' }}<span>{{ t('notices.unreadSuffix') }}</span></b>
  </RouterLink>
</template>

<style scoped>
.notices { display: inline-flex; align-items: center; gap: 5px; margin-right: 12px; padding: 8px; text-decoration: none; }
.notices b { padding: 2px 8px; border-radius: 10px; background: var(--danger); color: var(--panel); font-size: 13px; }
@media (max-width: 480px) {
  .notices { margin: 0; padding: 4px; white-space: nowrap; }
  /* The English word would push the page header onto a third row. */
  .notices b span, .notices:lang(en) .label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
}
</style>
