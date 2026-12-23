<script setup lang="ts">
import { sourceStates, type Coverage } from './detail'

defineProps<{ coverage: Coverage[]; technical: boolean }>()
const completeness = { complete: '完整', partial: '查詢不完整', unknown: '完整度未知' }
</script>

<template>
  <div v-for="phase in coverage" :key="phase.phase" class="phase">
    <strong :class="{ gap: phase.coverage !== 'complete' }">
      {{ phase.phase === 'candidate_search' ? '入口搜尋' : '下游查證' }} · {{ completeness[phase.coverage] }}
    </strong>
    <template v-if="phase.phase === 'candidate_search'">
      · 目前 {{ phase.candidateCount }} 筆候選
      <p v-if="phase.coverage !== 'complete'">仍可能有其他操作，不能判定唯一或查無結果。</p>
      <p v-else-if="phase.candidateCount > 1">請補問操作時間或追蹤碼後再確認候選。</p>
    </template>
    <p v-else-if="phase.coverage !== 'complete'">下游紀錄有缺口，無法據此判定服務故障。</p>
    <template v-if="technical">
      <div v-for="source in phase.sources" :key="source.sourceId" class="source">
        <b>{{ source.sourceId }}</b> ·
        <span :class="{ gap: source.status !== 'complete' || source.truncated }">
          {{ sourceStates[source.status] }}{{ source.truncated && source.status !== 'truncated' ? ' · 已截斷' : '' }}
        </span>
        · {{ source.hits === null ? '未取得結果' : '命中 ' + source.hits + ' 筆' }}
        <span v-if="source.elapsedMs != null"> · {{ source.elapsedMs }} ms</span>
        <div v-if="source.from && source.to" class="window">查詢時間窗　{{ source.from }} 至 {{ source.to }}</div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.phase + .phase { margin-top: 16px; }
.gap { color: var(--danger); font-weight: 600; }
.source { border-top: 1px solid var(--line); padding-block: 8px; }
.window { color: var(--muted); font-size: .9rem; }
</style>
