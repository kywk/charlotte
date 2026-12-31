<script setup lang="ts">
import { ElButton } from 'element-plus'
import SourceForm from './SourceForm.vue'
import { t } from './i18n'
import { useSources } from './useSources'

const { rows, editing, busy, error, notice, load, edit, save, cancel, test, disable } = useSources()
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">{{ t('nav.logSources') }}</h1></div>
  <p v-if="notice" role="status">{{ notice }}</p>
  <p v-if="error && editing === undefined" role="alert">{{ error }}</p>
  <section v-if="editing === undefined" class="ds-panel">
    <div class="ds-panel-head">
      <h2>{{ t('sources.list') }}</h2>
      <div class="ds-actions">
        <ElButton :loading="busy" @click="load">{{ t('app.reload') }}</ElButton>
        <ElButton type="primary" :disabled="busy" @click="edit()">{{ t('sources.add') }}</ElButton>
      </div>
    </div>
    <div v-if="rows.length" class="scroll" tabindex="0" role="region" :aria-label="t('sources.region')">
      <table :aria-label="t('sources.list')">
        <thead><tr><th>{{ t('sources.name') }}</th><th>{{ t('routing.environment') }}</th><th>{{ t('common.system') }}</th><th>{{ t('deliveries.state') }}</th><th>{{ t('common.action') }}</th></tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id">
            <th scope="row" :data-label="t('sources.name')">{{ row.name }}</th>
            <td :data-label="t('routing.environment')">{{ row.environment }}</td>
            <td :data-label="t('common.system')">{{ row.systemIds.join(t('list.separator')) }}</td>
            <td :data-label="t('deliveries.state')">{{ row.enabled ? t('common.enabled') : t('common.disabled') }}</td>
            <td :data-label="t('common.action')" class="ops">
              <ElButton size="small" :disabled="busy" @click="edit(row)">{{ t('sources.change') }}</ElButton>
              <ElButton size="small" :disabled="busy" @click="test(row)">{{ t('sources.test') }}</ElButton>
              <ElButton v-if="row.enabled" size="small" type="danger" plain :disabled="busy"
                @click="disable(row)">{{ t('common.disable') }}</ElButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else-if="busy" role="status">{{ t('sources.loading') }}</p>
    <p v-else-if="!error">{{ t('sources.none') }}</p>
  </section>
  <SourceForm v-else :source="editing" :error="error" :busy="busy" @save="save" @cancel="cancel" />
</template>

<style scoped>
.scroll { overflow: auto; }
table { width: 100%; border-spacing: 0; text-align: left; white-space: nowrap; }
th,td { padding: 12px 8px; border-bottom: 1px solid var(--line); }
thead { background: var(--soft); color: var(--muted); }
@media (max-width: 760px) {
  .scroll { overflow: visible; }
  table, tbody, tr, th, td { display: block; white-space: normal; }
  thead { position: absolute; clip-path: inset(50%); height: 1px; overflow: hidden; }
  tr { padding: 10px 0; border-bottom: 1px solid var(--line); }
  th, td { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; padding: 4px 0; border: 0; }
  th::before, td::before { content: attr(data-label); color: var(--muted); font-size: 13px; font-weight: 400; flex: none; }
  td.ops { flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
}
</style>
