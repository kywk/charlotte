<script setup lang="ts">
import { computed } from 'vue'
import { exact } from '../clock'
import UiIcon from '../UiIcon.vue'
import { said, t } from '../i18n'
import { progress, providerStates, type Investigation } from '../detail'

const props = defineProps<{
  run: Investigation
  receivedAt: string
  running: boolean
  waiting: boolean
  paused: boolean
  failedRefresh: boolean
  showNext: boolean
}>()

const completeness = { get complete() { return t('history.complete') }, get partial() { return t('history.partial') }, get unknown() { return t('coverage.unknown') } }

const guidance = computed(() => {
  if (props.showNext) return said(props.run.nextStep, props.run.nextStepCode)
  if (!props.running) return ''
  if (props.run.run.progress === 'searching') return t('history.searching')
  if (props.run.run.progress === 'verifying') return t('history.verifying')
  if (props.run.providerState === 'pending') return t('history.ready')
  return t('history.analyzing')
})

// Rebuild from this revision's projection, never from previously visible evidence.
const stages = computed(() => {
  const { run, coverage, providerState, selectedId, assessment } = props.run
  const items = [{ label: t('event.received'), result: exact(props.receivedAt), gap: false }]
  for (const phase of coverage) {
    const entry = phase.phase === 'candidate_search'
    const match = selectedId ? t('history.confirmed') : t('history.candidates', { count: phase.candidateCount })
    items.push({
      label: entry ? t('history.entry') : t('history.downstream'),
      result: completeness[phase.coverage] + (entry ? match : ''),
      gap: phase.coverage !== 'complete',
    })
  }
  if (providerState && run.progress !== 'verifying') {
    let result = props.waiting ? t('history.waiting') : providerStates[providerState]
    if (providerState === 'completed') {
      result = assessment?.aiAssisted ? t('history.preliminary') : t('history.nothing')
    }
    items.push({
      label: t('history.ai'), result,
      gap: !props.waiting && ['unknown', 'failed', 'cancelled'].includes(providerState),
    })
  } else {
    items.push({
      label: t('common.progress'), result: run.progress === 'completed' ? t('history.ended') : progress[run.progress],
      gap: run.progress === 'failed' || run.progress === 'insufficient',
    })
  }
  // While the investigation runs, only its last stage is still open.
  return items.map((item, i) => ({ ...item,
    icon: item.gap ? 'alert' as const : props.running && i === items.length - 1 ? 'time' as const : 'check' as const }))
})
</script>

<template>
  <section class="ds-panel history" aria-labelledby="investigation-history">
    <div class="heading">
      <h2 id="investigation-history">{{ t('history.title') }}</h2>
      <small>{{ t('common.revision', { n: run.run.revision }) }}</small>
      <progress v-if="running" :aria-label="t('history.running')" />
    </div>
    <ol class="stages">
      <li v-for="step in stages" :key="step.label" class="stage" :class="{ gap: step.gap }">
        <strong><UiIcon :name="step.icon" width="16" height="16" />{{ step.label }}</strong>
        <span>{{ step.result }}</span>
      </li>
    </ol>
    <div role="status">
      <p v-if="guidance" class="next">{{ guidance }}</p>
      <small v-if="running">{{ failedRefresh ? t('history.refreshFailed') : paused ? t('history.paused') : t('history.auto') }}</small>
    </div>
  </section>
</template>

<style scoped>
.heading { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.heading h2 { margin: 0; }
.heading progress { width: 96px; accent-color: var(--accent); }
.stages { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr)); gap: 12px; list-style: none; padding: 0; margin: 12px 0 0; }
.stage { display: grid; align-content: start; gap: 2px; }
.stage strong { display: flex; align-items: center; gap: 6px; }
.stage svg { color: var(--accent); }
.stage.gap :is(strong, svg) { color: var(--danger); }
.stage span { padding-inline-start: 22px; color: var(--muted); }
.next { margin: 12px 0 0; }
</style>
