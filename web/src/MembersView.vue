<script setup lang="ts">
import { ElButton } from 'element-plus'
import { api, roleNames, type Member } from './api'
import { useSession } from './session'
import { useResource } from './useResource'

const session = useSession()
const { data, busy, error, run } = useResource(api.members)

function disable(member: Member) {
  if (!window.confirm(`確定停用「${member.principalId}」？此成員將無法繼續使用工作台。`)) return
  void run(async signal => {
    const updated = await api.disable(member, signal)
    return data.value!.map(row => row.id === updated.id ? updated : row)
  })
}
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">成員管理</h1></div>
  <section class="ds-panel">
    <h2>成員清單</h2>
    <p v-if="error" role="alert">{{ error }} <ElButton @click="run()">重新載入</ElButton></p>
    <p v-else-if="!data" role="status">正在載入成員…</p>
    <p v-else-if="!data.length">目前沒有成員。</p>
    <div v-else class="scroll" tabindex="0" role="region" aria-label="成員清單">
      <table aria-label="成員清單">
        <thead><tr><th>帳號識別碼</th><th>角色</th><th>團隊代碼</th><th>狀態</th><th>操作</th></tr></thead>
        <tbody>
          <tr v-for="member in data" :key="member.id">
            <th scope="row" data-label="帳號識別碼">{{ member.principalId }}</th>
            <td data-label="角色">{{ roleNames(member.roles) }}</td>
            <td data-label="團隊代碼">{{ member.teamIds.join('、') || '—' }}</td>
            <td data-label="狀態" :class="{ inactive: !member.active }">{{ member.active ? '使用中' : '已停用' }}</td>
            <td data-label="操作">
              <ElButton v-if="member.active && member.principalId !== session.user?.userId"
                type="danger" plain size="small" :disabled="busy" @click="disable(member)">停用</ElButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.scroll { overflow: auto; max-height: 65vh; }
table { width: 100%; border-spacing: 0; white-space: nowrap; text-align: left; }
th,td { padding: 11px; border-bottom: 1px solid var(--line); }
thead th { position: sticky; top: 0; background: var(--soft); color: var(--muted); }
.inactive { color: var(--danger); }
@media (max-width: 760px) {
  .scroll { max-height: none; overflow: visible; }
  table, tbody, tr, th, td { display: block; white-space: normal; }
  thead { position: absolute; clip-path: inset(50%); height: 1px; overflow: hidden; }
  tr { padding: 10px 0; border-bottom: 1px solid var(--line); }
  th, td { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; padding: 4px 0; border: 0; }
  th::before, td::before { content: attr(data-label); color: var(--muted); font-size: 13px; font-weight: 400; flex: none; }
}
</style>
