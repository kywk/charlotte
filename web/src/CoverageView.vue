<script setup lang="ts">
import { t } from './i18n'
import { sourceStates, type Coverage } from './detail'

defineProps<{ coverage: Coverage[]; technical: boolean }>()
const completeness = { get complete() { return t('coverage.complete') }, get partial() { return t('coverage.partial') }, get unknown() { return t('coverage.unknown') } }
</script>

<template>
  <div v-for="phase in coverage" :key="phase.phase" class="phase">
    <strong :class="{ gap: phase.coverage !== 'complete' }">
      {{ phase.phase === 'candidate_search' ? t('coverage.entry') : t('coverage.downstream') }} · {{ completeness[phase.coverage] }}
    </strong>
    <template v-if="phase.phase === 'candidate_search'">
      {{ t('coverage.candidates', { count: phase.candidateCount }) }}
      <p v-if="phase.coverage !== 'complete'">{{ t('coverage.ambiguous') }}</p>
      <p v-else-if="phase.candidateCount > 1">{{ t('coverage.ask') }}</p>
    </template>
    <p v-else-if="phase.coverage !== 'complete'">{{ t('coverage.gap') }}</p>
    <template v-if="technical">
      <div v-for="source in phase.sources" :key="source.sourceId" class="source">
        <b>{{ source.sourceId }}</b> ·
        <span :class="{ gap: source.status !== 'complete' || source.truncated }">
          {{ sourceStates[source.status] }}{{ source.truncated && source.status !== 'truncated' ? t('coverage.truncated') : '' }}
        </span>
        · {{ source.hits === null ? t('coverage.noResult') : t('coverage.hits', { count: source.hits }) }}
        <span v-if="source.elapsedMs != null"> · {{ source.elapsedMs }} ms</span>
        <div v-if="source.from && source.to" class="window">{{ t('coverage.window', { from: source.from, to: source.to }) }}</div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.phase + .phase { margin-top: 16px; }
.gap { color: var(--danger); font-weight: 600; }
.source { border-top: 1px solid var(--line); padding-block: 8px; }
.window { color: var(--muted); font-size: 13px; }
</style>
