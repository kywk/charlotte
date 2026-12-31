<script setup lang="ts">
import { reactive } from 'vue'
import { ElButton } from 'element-plus'
import { auditAction, auditResult, time, type Audit } from './ops'
import { t } from './i18n'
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
  <div class="ds-head"><h1 class="ds-title">{{ t('nav.audit') }}</h1></div>
  <section class="ds-panel desk">
    <form autocomplete="off" @submit.prevent="load">
      <fieldset :disabled="busy" class="filters">
        <label>{{ t('audit.from') }}<input v-model="filters.from" type="datetime-local" :max="filters.to || undefined"></label>
        <label>{{ t('audit.to') }}<input v-model="filters.to" type="datetime-local" :min="filters.from || undefined"></label>
        <label>{{ t('audit.target') }}<input v-model.trim="filters.resourceId" :placeholder="t('audit.targetHint')"></label>
        <ElButton native-type="submit">{{ t('common.query') }}</ElButton>
      </fieldset>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="busy && !rows" role="status">{{ t('audit.loading') }}</p>
    <p v-else-if="rows && !rows.length">{{ t('audit.empty') }}</p>
    <div v-if="rows?.length" class="records" tabindex="0" role="region" :aria-label="t('nav.audit')">
      <table>
        <thead><tr><th>{{ t('audit.action') }}</th><th>{{ t('common.time') }}</th><th>{{ t('audit.actor') }}</th><th>{{ t('audit.target') }}</th><th>{{ t('audit.result') }}</th></tr></thead>
        <tbody>
          <tr v-for="item in rows" :key="item.id">
            <th scope="row">{{ auditAction(item.action) }}</th>
            <td :data-label="t('common.time')">{{ time(item.at) }}</td>
            <td :data-label="t('audit.actor')">{{ item.actorId || (item.action === 'login' ? t('audit.anonymous') : t('common.system')) }}</td>
            <td :data-label="t('audit.target')">{{ item.resourceId || '—' }}</td>
            <td :data-label="t('audit.result')" :class="{ warn: item.result !== 'success' }">{{ auditResult(item.result) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <ElButton v-if="cursor" :disabled="busy" @click="more">{{ t('common.more') }}</ElButton>
    <p class="sub">{{ t('audit.note') }}</p>
  </section>
</template>

<style scoped src="./records.css"></style>
