<script setup lang="ts">
import { computed, shallowRef, triggerRef } from 'vue'
import { useRouter } from 'vue-router'
import { ElButton } from 'element-plus'
import { HttpError, outage } from './api'
import { useNotices } from './notices'
import { noticeKinds, time, type Notice } from './ops'
import { useFeed } from './useFeed'

const notices = useNotices()
const router = useRouter()
const { rows, cursor, busy, error, search, more } = useFeed<Notice>('/notifications')
const failed = shallowRef('')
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
    failed.value = cause instanceof HttpError && cause.status === 404
      ? '這則通知已無法存取，請重新載入。' : outage(cause) + '尚未標為已讀，請重試。'
  }
}

function open(item: Notice) {
  if (!item.read) void notices.mark(item.id).catch(() => {})
  void router.push('/cases/' + encodeURIComponent(item.caseId!))
}
void search()
</script>

<template>
  <div class="bar">
    <h1>通知</h1>
    <ElButton :disabled="busy" @click="reload">重新載入</ElButton>
  </div>
  <section>
    <p role="status" class="live"><template v-if="arrived">有新的通知。<ElButton size="small" @click="reload">顯示新通知</ElButton></template></p>
    <p v-if="failed || error" role="alert">{{ failed || error }}</p>
    <p v-if="busy && !rows" role="status">正在讀取通知…</p>
    <p v-else-if="rows && !rows.length">目前沒有通知。案件指派、期限將至或異常修復時，會在這裡提醒你。</p>
    <ul v-if="rows?.length" aria-label="通知清單">
      <li v-for="item in rows" :key="item.id" :class="{ unread: !item.read }">
        <div>
          <a :id="'notice-' + item.id" v-if="item.caseId" :href="'/cases/' + encodeURIComponent(item.caseId)"
            @click.exact.prevent="open(item)">{{ item.title }}</a>
          <span v-else :id="'notice-' + item.id" tabindex="-1">{{ item.title }}</span>
          <p>{{ item.read ? '已讀' : '未讀' }} · {{ noticeKinds[item.kind] }} · <time :datetime="item.at">{{ time(item.at) }}</time></p>
        </div>
        <ElButton v-if="!item.read" size="small" :aria-label="'將「' + item.title + '」標為已讀'" @click="mark(item)">標為已讀</ElButton>
      </li>
    </ul>
    <ElButton v-if="cursor" :disabled="busy" @click="more">載入更多</ElButton>
  </section>
</template>

<style scoped>
.bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
ul { list-style: none; margin: 0 0 16px; padding: 0; }
li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; padding: 12px; border-bottom: 1px solid var(--line); overflow-wrap: anywhere; }
li p { margin: 2px 0 0; color: var(--muted); font-size: 14px; }
.unread { border-left: 4px solid var(--accent); }
.unread a { font-weight: 700; }
.live { margin: 0; }
.live:not(:empty) { margin-bottom: 12px; }
</style>
