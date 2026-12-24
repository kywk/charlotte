<script setup lang="ts">
import { useRoute } from 'vue-router'
import CaseList from './CaseList.vue'
import { useDesk } from './desk'
import { ElButton } from 'element-plus'
import { api } from './api'
import { useSession } from './session'
import { useResource } from './useResource'

const session = useSession()
const route = useRoute()
const desk = useDesk()
const { data, error, run } = useResource(async signal => {
  if (!session.canRead) return
  const [systems, teams] = await Promise.all([api.systems(signal), api.teams(signal)])
  return { systems, teams }
})
</script>

<template>
  <small>WORKSPACE</small>
  <h1>{{ route.path === '/' ? '工作台' : '案件中心' }}</h1>
  <section v-if="session.canRead">
    <h2>選擇工作範圍</h2>
    <div v-if="data" class="choices">
      <label>發生系統
        <select v-model="desk.filters.systemId" :disabled="!data.systems.length">
          <option value="">{{ data.systems.length ? '請選擇系統' : '無可選系統' }}</option>
          <option v-for="item in data.systems" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
      <label>可分派團隊
        <select v-model="desk.team" :disabled="!data.teams.length">
          <option value="">{{ data.teams.length ? '請選擇團隊' : '無可選團隊' }}</option>
          <option v-for="item in data.teams" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
    </div>
    <p v-else-if="error" role="alert">{{ error }} <ElButton @click="run()">重新載入</ElButton></p>
    <p v-else role="status">正在載入系統與團隊…</p>
  </section>
  <section v-else-if="!session.canManage">目前帳號沒有可用的工作權限。</section>
  <CaseList v-if="session.canRead" :teams="data?.teams ?? []" />
  <section v-if="session.canManage">
    <h2>租戶管理</h2>
    <RouterLink to="/members">查看成員與帳號狀態 →</RouterLink>
  </section>
</template>

<style scoped>
.choices { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 230px), 1fr)); gap: 0 24px; }
select { display: block; width: 100%; margin-top: 10px; padding: 11px; border: 1px solid var(--muted); border-radius: 6px; background: var(--panel); color: inherit; font: inherit; }
</style>
