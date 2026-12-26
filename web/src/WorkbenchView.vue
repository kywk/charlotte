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
  <div class="scope">
  <h1>{{ route.path === '/' ? '工作台' : '案件中心' }}</h1>
  <template v-if="session.canRead">
    <p v-if="directory.error" role="alert">{{ directory.error }} <ElButton @click="directory.refresh()">重新載入</ElButton></p>
    <div v-else class="choices" :aria-busy="!directory.systems">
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
  </template>
  <section v-else-if="!session.canManage">目前帳號沒有可用的工作權限。</section>
  </div>
  <CaseList v-if="session.canRead" :teams="directory.teams ?? []" />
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
select { padding:8px 12px; min-width:130px; max-width:100%; border:1px solid var(--field); border-radius:var(--radius-sm); background:var(--panel); color:inherit; font:inherit; }
@media(max-width:650px){.choices,label {width:100%;justify-content:space-between} select{width:62%}}
</style>
