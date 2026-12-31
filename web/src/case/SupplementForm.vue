<script setup lang="ts">
import { computed } from 'vue'
import { ElButton } from 'element-plus'
import { exact } from '../clock'
import { fields, type Investigation } from '../detail'
import type { SupplementDraft } from './useSupplement'

const draft = defineModel<SupplementDraft>({ required: true })
const props = defineProps<{ busy: boolean; running: boolean; choosing: boolean; run?: Investigation; runId?: string }>()
const emit = defineEmits<{ submit: [] }>()
const candidates = computed(() => props.choosing ? props.run?.candidates ?? [] : [])
const prefixPattern = String.raw`(?:\S{6}|\S{8})`
</script>

<template>
  <section class="ds-panel">
    <h2 id="supplement" tabindex="-1">補件與確認候選</h2>
    <p v-if="run">目前調查 · 第 {{ run.run.revision }} 版</p>
    <form @submit.prevent="emit('submit')">
      <fieldset :disabled="busy || running">
        <label v-if="candidates.length">候選操作
          <select v-model="draft.candidateId" @change="draft.previousRunId = runId || ''">
            <option value="">僅補件</option>
            <option v-for="(item, index) in candidates" :key="item.id" :value="item.id">
              候選 {{ index + 1 }} ·
              {{ exact(item.at) }} · 相差 {{ item.offsetSeconds }} 秒 · {{ item.basis?.join('、') }}
            </option>
          </select>
        </label>
        <p v-if="draft.candidateId">只確認所選候選，不會送出其他線索。</p>
        <div v-else class="clues">
          <label v-for="(name, key) in fields" :key="key">{{ name }}
            <input v-model.trim="draft.clues[key]" :type="key === 'occurredAt' ? 'datetime-local' : 'text'"
              :pattern="key === 'tracePrefix' ? prefixPattern : undefined" />
          </label>
        </div>
        <label>{{ draft.candidateId ? '確認原因' : '補件原因' }}<textarea v-model.trim="draft.reason" required /></label>
        <ElButton type="primary" native-type="submit" :disabled="busy || !draft.reason">{{ draft.candidateId ? '確認候選' : '送出調查' }}</ElButton>
      </fieldset>
    </form>
  </section>
</template>

<style scoped src="../detail.css"></style>
<style scoped>
.clues { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(160px, 100%), 1fr)); gap: 0 12px; }
.clues label { margin: 6px 0; min-width: 0; }
</style>
