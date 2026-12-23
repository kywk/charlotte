<script setup lang="ts">
import { ElButton } from 'element-plus'
import SourceForm from './SourceForm.vue'
import { useSources } from './useSources'

const { rows, editing, busy, error, notice, load, edit, save, cancel, test, disable } = useSources()
</script>

<template>
  <small>ADMINISTRATION</small>
  <h1>日誌來源管理</h1>
  <p v-if="notice" role="status">{{ notice }}</p>
  <p v-if="error && editing === undefined" role="alert">{{ error }}</p>
  <section v-if="editing === undefined">
    <div class="toolbar">
      <h2>來源清單</h2>
      <ElButton :loading="busy" @click="load">重新載入</ElButton>
      <ElButton type="primary" :disabled="busy" @click="edit()">新增來源</ElButton>
    </div>
    <div v-if="rows.length" class="scroll">
      <table aria-label="來源清單">
        <thead><tr><th>來源名稱</th><th>環境</th><th>系統</th><th>狀態</th><th>操作</th></tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id">
            <th scope="row">{{ row.name }}</th>
            <td>{{ row.environment }}</td>
            <td>{{ row.systemIds.join('、') }}</td>
            <td>{{ row.enabled ? '已啟用' : '已停用' }}</td>
            <td>
              <ElButton size="small" :disabled="busy" @click="edit(row)">修改</ElButton>
              <ElButton size="small" :disabled="busy" @click="test(row)">測試連線</ElButton>
              <ElButton v-if="row.enabled" size="small" type="danger" plain :disabled="busy"
                @click="disable(row)">停用</ElButton>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else-if="busy" role="status">正在載入來源…</p>
    <p v-else-if="!error">目前沒有日誌來源。</p>
  </section>
  <SourceForm v-else :source="editing" :error="error" :busy="busy" @save="save" @cancel="cancel" />
</template>

<style scoped>
.toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 16px; }
.toolbar h2 { margin: 0 auto 0 0; }
.scroll { overflow: auto; }
table { width: 100%; border-spacing: 0; text-align: left; white-space: nowrap; }
th,td { padding: 12px 8px; border-bottom: 1px solid var(--line); }
thead { background: var(--el-fill-color-light); color: var(--muted); }
</style>
