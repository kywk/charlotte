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
  <div class="scope">
  <h1>{{ route.path === '/' ? '工作台' : '案件中心' }}</h1>
  <template v-if="session.canRead">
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
  </template>
  <section v-else-if="!session.canManage">目前帳號沒有可用的工作權限。</section>
  </div>
  <CaseList v-if="session.canRead" :teams="data?.teams ?? []" />
  <section v-if="session.canManage">
    <h2>租戶管理</h2>
    <RouterLink to="/members">查看成員與帳號狀態 →</RouterLink>
  </section>
</template>

<style scoped>
.scope, .choices, label { display:flex; flex-wrap:wrap; align-items:center; gap:12px; }
.scope { margin-bottom:20px; justify-content:space-between; }
h1, label { margin:0; }
label { color:var(--muted); font-weight:500; font-size:14px; gap:8px; }
select { padding:8px 12px; min-width:130px; max-width:100%; border:1px solid var(--field); border-radius:7px; background:var(--panel); color:inherit; font:inherit; }
@media(max-width:650px){.choices,label {width:100%;justify-content:space-between} select{width:62%}}
</style>
