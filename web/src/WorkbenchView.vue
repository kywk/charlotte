<script setup lang="ts">
import { useRoute } from 'vue-router'
import CaseList from './CaseList.vue'
import { useDesk } from './desk'
import { ElButton } from 'element-plus'
import { useDirectory } from './directory'
import { useSession } from './session'

const session = useSession()
const route = useRoute()
const desk = useDesk()
const directory = useDirectory()
if (session.canRead) void directory.refresh()
</script>

<template>
  <div class="ds-head">
    <h1 class="ds-title">{{ route.path === '/' ? '工作台' : '案件中心' }}</h1>
    <div v-if="session.canRead && !directory.error" class="ds-actions scope" :aria-busy="!directory.systems">
      <label>發生系統
        <select v-model="desk.filters.systemId" :disabled="!directory.systems?.length">
          <option value="">{{ directory.systems && !directory.systems.length ? '無可選系統' : '全部系統' }}</option>
          <option v-for="item in directory.systems" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
      <label>可分派團隊
        <select v-model="desk.team" :disabled="!directory.teams?.length">
          <option value="">{{ directory.teams && !directory.teams.length ? '無可選團隊' : '請選擇團隊' }}</option>
          <option v-for="item in directory.teams" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
    </div>
  </div>
  <p v-if="session.canRead && directory.error" role="alert">{{ directory.error }} <ElButton @click="directory.refresh()">重新載入</ElButton></p>
  <section v-if="!session.canRead && !session.canManage" class="ds-panel">目前帳號沒有可用的工作權限。</section>
  <CaseList v-if="session.canRead" :teams="directory.teams ?? []" />
  <section v-if="session.canManage" class="ds-panel">
    <h2>租戶管理</h2>
    <RouterLink to="/members">查看成員與帳號狀態</RouterLink>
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
