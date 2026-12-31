<script setup lang="ts">
import { computed } from 'vue'
import { exact } from '../clock'
import UiIcon from '../UiIcon.vue'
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

const completeness = { complete: '已查完', partial: '部分來源未查完', unknown: '完整度未知' }

const guidance = computed(() => {
  if (props.showNext) return props.run.nextStep
  if (!props.running) return ''
  if (props.run.run.progress === 'searching') return '正在查詢日誌，比對這次操作的線索。'
  if (props.run.run.progress === 'verifying') return '正在核對事件與可用證據。'
  if (props.run.providerState === 'pending') return '調查資料已備妥，等待送交 AI。'
  return '正在等待 AI 研判可能原因與後續查證建議。'
})

// Rebuild from this revision's projection, never from previously visible evidence.
const stages = computed(() => {
  const { run, coverage, providerState, selectedId, assessment } = props.run
  const items = [{ label: '受理', result: exact(props.receivedAt), gap: false }]
  for (const phase of coverage) {
    const entry = phase.phase === 'candidate_search'
    const match = selectedId ? '，已確認操作' : `，${phase.candidateCount} 筆候選`
    items.push({
      label: entry ? '入口日誌' : '下游日誌',
      result: completeness[phase.coverage] + (entry ? match : ''),
      gap: phase.coverage !== 'complete',
    })
  }
  if (providerState && run.progress !== 'verifying') {
    let result = props.waiting ? '等待回應' : providerStates[providerState]
    if (providerState === 'completed') {
      result = assessment?.aiAssisted ? '已取得初判，仍待查證' : '本輪結束，無可顯示的初判'
    }
    items.push({
      label: 'AI 研判', result,
      gap: !props.waiting && ['unknown', 'failed', 'cancelled'].includes(providerState),
    })
  } else {
    items.push({
      label: '自動調查', result: run.progress === 'completed' ? '調查結束' : progress[run.progress],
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
      <h2 id="investigation-history">盤查歷程</h2>
      <small>第 {{ run.run.revision }} 版</small>
      <progress v-if="running" aria-label="調查進行中" />
    </div>
    <ol class="stages">
      <li v-for="step in stages" :key="step.label" class="stage" :class="{ gap: step.gap }">
        <strong><UiIcon :name="step.icon" width="16" height="16" />{{ step.label }}</strong>
        <span>{{ step.result }}</span>
      </li>
    </ol>
    <div role="status">
      <p v-if="guidance" class="next">{{ guidance }}</p>
      <small v-if="running">{{ failedRefresh ? '暫時無法更新，請重新載入。' : paused ? '編輯期間暫停自動更新，仍可重新載入。' : '進度會自動更新，無須重複報案。' }}</small>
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
