<script setup lang="ts">
import { ElButton } from 'element-plus'
import { api, roleNames, type Member } from './api'
import { useSession } from './session'
import { t } from './i18n'
import { useResource } from './useResource'

const session = useSession()
const { data, busy, error, run } = useResource(api.members)

function disable(member: Member) {
  if (!window.confirm(t('members.disableConfirm', { id: member.principalId }))) return
  void run(async signal => {
    const updated = await api.disable(member, signal)
    return data.value!.map(row => row.id === updated.id ? updated : row)
  })
}
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">{{ t('nav.members') }}</h1></div>
  <section class="ds-panel">
    <h2>{{ t('members.list') }}</h2>
    <p v-if="error" role="alert">{{ error }} <ElButton @click="run()">{{ t('app.reload') }}</ElButton></p>
    <p v-else-if="!data" role="status">{{ t('members.loading') }}</p>
    <p v-else-if="!data.length">{{ t('members.none') }}</p>
    <div v-else class="scroll" tabindex="0" role="region" :aria-label="t('members.list')">
      <table :aria-label="t('members.list')">
        <thead><tr><th>{{ t('members.id') }}</th><th>{{ t('members.role') }}</th><th>{{ t('action.team') }}</th><th>{{ t('deliveries.state') }}</th><th>{{ t('common.action') }}</th></tr></thead>
        <tbody>
          <tr v-for="member in data" :key="member.id">
            <th scope="row" :data-label="t('members.id')">{{ member.principalId }}</th>
            <td :data-label="t('members.role')">{{ roleNames(member.roles) }}</td>
            <td :data-label="t('action.team')">{{ member.teamIds.join(t('list.separator')) || '—' }}</td>
            <td :data-label="t('deliveries.state')" :class="{ inactive: !member.active }">{{ member.active ? t('members.active') : t('common.disabled') }}</td>
            <td :data-label="t('common.action')">
              <ElButton v-if="member.active && member.principalId !== session.user?.userId"
                type="danger" plain size="small" :disabled="busy" @click="disable(member)">{{ t('common.disable') }}</ElButton>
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
