<script setup lang="ts">
import { computed, triggerRef } from 'vue'
import { useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { HttpError, outage } from './api'
import { useNotices } from './notices'
import { noticeKinds, time, type Notice } from './ops'
import { said, t, useMessage } from './i18n'
import { useFeed } from './useFeed'

const notices = useNotices()
const router = useRouter()
const { rows, cursor, busy, error, search, more } = useFeed<Notice>('/notifications')
const failed = useMessage()
const arrived = computed(() => rows.value && notices.newest && !rows.value.some(row => row.id === notices.newest))

function reload() {
  failed.value = ''
  void search()
  void notices.refresh()
}

async function mark(item: Notice) {
  failed.value = ''
  // The button goes away once the notice is read, so its focus moves to the case.
  document.getElementById('notice-' + item.id)?.focus()
  try {
    Object.assign(item, await notices.mark(item.id))
    triggerRef(rows)
  } catch (cause) {
    failed.value = () => cause instanceof HttpError && cause.status === 404
      ? t('notices.missing') : t('notices.markFailed', { outage: outage(cause) })
  }
}

const title = (item: Notice) => said(item.title, item.titleCode, item.titleParams)
function open(item: Notice) {
  if (!item.read) void notices.mark(item.id).catch(() => {})
  void router.push('/cases/' + encodeURIComponent(item.caseId!))
}
void search()
</script>

<template>
  <div class="ds-head">
    <h1 class="ds-title">{{ t('nav.notifications') }}</h1>
    <div class="ds-actions"><ElButton :disabled="busy" @click="reload">{{ t('app.reload') }}</ElButton></div>
  </div>
  <section class="ds-panel">
    <p role="status" class="live"><template v-if="arrived">{{ t('notices.newer') }}<ElButton size="small" @click="reload">{{ t('notices.show') }}</ElButton></template></p>
    <p v-if="failed || error" role="alert">{{ failed || error }}</p>
    <p v-if="busy && !rows" role="status">{{ t('notices.loading') }}</p>
    <p v-else-if="rows && !rows.length">{{ t('notices.none') }}</p>
    <ul v-if="rows?.length" :aria-label="t('notices.list')">
      <li v-for="item in rows" :key="item.id" :class="{ unread: !item.read }">
        <div>
          <a :id="'notice-' + item.id" v-if="item.caseId" :href="'/cases/' + encodeURIComponent(item.caseId)"
            @click.exact.prevent="open(item)">{{ title(item) }}</a>
          <span v-else :id="'notice-' + item.id" tabindex="-1">{{ title(item) }}</span>
          <p>{{ item.read ? t('notices.read') : t('notices.unread') }} · {{ noticeKinds[item.kind] }} · <time :datetime="item.at">{{ time(item.at) }}</time></p>
        </div>
        <ElButton v-if="!item.read" size="small" :aria-label="t('notices.markNamed', { title: title(item) })" @click="mark(item)">{{ t('notices.mark') }}</ElButton>
      </li>
    </ul>
    <ElButton v-if="cursor" :disabled="busy" @click="more">{{ t('common.more') }}</ElButton>
  </section>
</template>

<style scoped>
ul { list-style: none; margin: 0 0 16px; padding: 0; }
li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; padding: 12px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
li p { margin: 2px 0 0; color: var(--muted); font-size: 14px; }
.unread { background: var(--tint); }
.unread a { font-weight: 700; }
.live { margin: 0; }
.live:not(:empty) { margin-bottom: 12px; }
</style>
