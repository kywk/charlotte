<script setup lang="ts">
import { reactive } from 'vue'
import { ElButton } from 'element-plus'
import { auditAction, auditResult, time, type Audit } from './ops'
import { useFeed } from './useFeed'

const filters = reactive({ from: '', to: '', resourceId: '' })
const { rows, cursor, busy, error, search, more } = useFeed<Audit>('/audit')
const instant = (value: string) => value && new Date(value).toISOString()

function load() {
  void search({ ...filters, from: instant(filters.from), to: instant(filters.to) })
}
load()
</script>

<template>
  <div class="ds-head"><h1 class="ds-title">稽核紀錄</h1></div>
  <section class="ds-panel desk">
    <form autocomplete="off" @submit.prevent="load">
      <fieldset :disabled="busy" class="filters">
        <label>起始時間<input v-model="filters.from" type="datetime-local" :max="filters.to || undefined"></label>
        <label>結束時間<input v-model="filters.to" type="datetime-local" :min="filters.from || undefined"></label>
        <label>對象識別碼<input v-model.trim="filters.resourceId" placeholder="例如案件或成員識別碼"></label>
        <ElButton native-type="submit">查詢</ElButton>
      </fieldset>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="busy && !rows" role="status">正在讀取稽核紀錄…</p>
    <p v-else-if="rows && !rows.length">沒有符合條件的稽核紀錄。</p>
    <div v-if="rows?.length" class="records" tabindex="0" role="region" aria-label="稽核紀錄">
      <table>
        <thead><tr><th>操作</th><th>時間</th><th>操作者</th><th>對象識別碼</th><th>結果</th></tr></thead>
        <tbody>
          <tr v-for="item in rows" :key="item.id">
            <th scope="row">{{ auditAction(item.action) }}</th>
            <td data-label="時間">{{ time(item.at) }}</td>
            <td data-label="操作者">{{ item.actorId || (item.action === 'login' ? '未登入者' : '系統') }}</td>
            <td data-label="對象識別碼">{{ item.resourceId || '—' }}</td>
            <td data-label="結果" :class="{ warn: item.result !== 'success' }">{{ auditResult(item.result) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <ElButton v-if="cursor" :disabled="busy" @click="more">載入更多</ElButton>
    <p class="sub">稽核只保存操作與結果，不含案件原文。</p>
  </section>
</template>

<style scoped src="./records.css"></style>
