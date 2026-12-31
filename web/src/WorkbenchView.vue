<script setup lang="ts">
import { useRoute } from 'vue-router'
import CaseList from './CaseList.vue'
import { useDesk } from './desk'
import { ElButton } from 'element-plus'
import { useDirectory } from './directory'
import { t } from './i18n'
import { useSession } from './session'

const session = useSession()
const route = useRoute()
const desk = useDesk()
const directory = useDirectory()
if (session.canRead) void directory.refresh()
</script>

<template>
  <div class="ds-head">
    <h1 class="ds-title">{{ route.path === '/' ? t('nav.workbench') : t('nav.cases') }}</h1>
    <div v-if="session.canRead && !directory.error" class="ds-actions scope" :aria-busy="!directory.systems">
      <label>{{ t('intake.system') }}
        <select v-model="desk.filters.systemId" :disabled="!directory.systems?.length">
          <option value="">{{ directory.systems && !directory.systems.length ? t('desk.noSystem') : t('desk.allSystems') }}</option>
          <option v-for="item in directory.systems" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
      <label>{{ t('desk.team') }}
        <select v-model="desk.team" :disabled="!directory.teams?.length">
          <option value="">{{ directory.teams && !directory.teams.length ? t('desk.noTeam') : t('desk.chooseTeam') }}</option>
          <option v-for="item in directory.teams" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
    </div>
  </div>
  <p v-if="session.canRead && directory.error" role="alert">{{ directory.error }} <ElButton @click="directory.refresh()">{{ t('app.reload') }}</ElButton></p>
  <section v-if="!session.canRead && !session.canManage" class="ds-panel">{{ t('desk.noPermission') }}</section>
  <CaseList v-if="session.canRead" :teams="directory.teams ?? []" />
  <section v-if="session.canManage" class="ds-panel">
    <h2>{{ t('desk.admin') }}</h2>
    <RouterLink to="/members">{{ t('desk.members') }}</RouterLink>
  </section>
</template>

<style scoped>
.scope { gap: 8px 16px; }
label { display: flex; align-items: center; gap: 8px; margin: 0; color: var(--muted); font-size: 14px; font-weight: 400; }
select { width: 176px; padding-left: 12px; border: 1px solid var(--field); border-radius: var(--radius-sm); background-color: var(--panel); color: var(--color-text-primary); font: inherit; }
@media (max-width: 650px) {
  .scope, label { width: 100%; }
  label { justify-content: space-between; }
  select { width: 62%; }
}
</style>
