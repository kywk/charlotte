<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import FaultSpace from './FaultSpace.vue'
import type { FaultGraph } from './fault'
import type { Evidence } from './detail'

const props = defineProps<{ graph: FaultGraph; evidence?: Evidence[]; engineer: boolean }>()
const selected = shallowRef('')
const list = shallowRef(false)
const spatial = shallowRef(false)
const expanded = shallowRef(false)
const roles: Record<string,string> = { report:'回報', relay:'轉傳', suspect:'疑似來源', segment:'逾時區段',
  rejected:'拒絕', success:'成功', excluded:'已排除', unknown:'未知' }
const links: Record<string,string> = { call:'呼叫', propagation:'傳播', async:'非同步', association:'共用識別' }
const nodes = computed(() => new Map(props.graph.nodes.map(n => [n.id,n])))
const focus = computed(() => nodes.value.get(selected.value) ?? nodes.value.get(props.graph.candidates[0]?.targetAttemptId ?? '') ?? props.graph.nodes[0])
const candidate = computed(() => props.graph.candidates.find(c => c.targetAttemptId === focus.value?.id))
const shown = computed(() => props.graph.nodes.filter(n => expanded.value || list.value || n.id === focus.value?.id || !['success','excluded','unknown'].includes(n.role)))
const connections = computed(() => props.graph.edges.filter(e => [e.from,e.to].includes(focus.value?.id ?? '')))
const proof = computed(() => props.evidence?.filter(e => focus.value?.evidenceIds?.includes(e.id) || candidate.value?.support?.includes(e.id) || candidate.value?.against?.includes(e.id)))
const title = (id: string) => nodes.value.get(id)?.service || '未知服務'
const labels = (id: string) => {
  const c = props.graph.candidates.find(item => item.targetAttemptId === id)
  return c ? (c.confidence === 'high' ? '高信心' : '中信心') : ''
}
watch(() => props.graph.runId, () => { selected.value = '' })
</script>

<template>
  <section class="fault" aria-label="故障定位">
    <div class="bar">
      <h2>故障定位 <small>初步研判</small></h2>
      <div v-if="engineer" class="modes">
        <button :aria-pressed="!list && !spatial" @click="list = false; spatial = false">呼叫圖</button>
        <button :aria-pressed="spatial" @click="list = false; spatial = true">3D</button>
        <button :aria-pressed="list" @click="list = true; spatial = false">清單</button>
        <button v-if="!list" :aria-pressed="expanded" @click="expanded = !expanded">{{ expanded ? '聚焦失敗分支' : '展開所有嘗試' }}</button>
      </div>
    </div>
    <p v-if="graph.candidates.length > 1">有多個候選，請核對各分支與反證。</p>
    <div class="layout">
      <FaultSpace v-if="spatial && engineer && focus" class="calls" :nodes="shown" :edges="graph.edges" :selected="focus.id" @select="selected = $event" />
      <div v-else class="calls" :class="{ list }">
        <div v-for="n in shown" :key="n.id" class="step">
          <small v-if="engineer && !list" class="parents">
            <span v-for="edge in graph.edges.filter(e => e.to === n.id && ['call','async'].includes(e.kind))" :key="edge.from">
              {{ title(edge.from) }} {{ links[edge.kind] }} ↓
            </span>
          </small>
          <button :data-role="n.role" :aria-pressed="n.id === focus?.id" @click="selected = n.id">
            <strong>{{ n.service || '未知服務' }}</strong> · {{ roles[n.role] }} {{ labels(n.id) }}
            <small v-if="n.attempt">第 {{ n.attempt }} 次</small>
            <small v-if="n.operationId">{{ n.operationId }}</small>
          </button>
        </div>
      </div>
      <aside v-if="engineer && focus" aria-live="polite">
        <strong>{{ title(focus.id) }} · {{ roles[focus.role] }}</strong>
        <p>{{ focus.operationId || '操作待查' }}　{{ focus.statusCode }} {{ focus.errorCode }}</p>
        <p>{{ focus.startedAt }} {{ focus.endedAt }} · 版本 {{ focus.version === 'unknown' ? '待查' : focus.version }}</p>
        <div v-for="(edge,i) in connections" :key="i" :class="edge.kind">
          {{ title(edge.from) }} {{ edge.kind === 'association' ? '—' : '→' }} {{ title(edge.to) }} · {{ links[edge.kind] }}（{{ edge.basis }}）
        </div>
        <details v-for="e in proof" :key="e.id">
          <summary>{{ candidate?.against?.includes(e.id) ? '反證' : '引用' }} · {{ e.service }} {{ e.basis || e.at }}</summary>
          {{ e.summary }} {{ e.deployment?.commit }}
          <code v-if="e.location">{{ e.location.file }}:{{ e.location.line }} {{ e.location.symbol }} · {{ e.location.commit }}</code>
        </details>
      </aside>
    </div>
    <p v-for="gap in [...graph.gaps, ...(candidate?.gaps ?? [])]" :key="gap">{{ gap }}</p>
  </section>
</template>

<style scoped>
.fault { margin-block: 16px; overflow-wrap: anywhere; }
.fault small { display: block; font-size: .9rem; color: var(--muted); font-weight: 400; }
.layout { display: flex; flex-wrap: wrap; gap: 16px; align-items: start; }
.calls { display: grid; gap: 6px; flex: 2 1 22rem; min-width: 0; }
.step { min-width: 0; }
.calls:not(.list) .step:has(.parents span) { margin-inline-start: 1.5rem; }
.modes { display: flex; flex-wrap: wrap; gap: 6px; }
.fault button { background: var(--panel); color: inherit; border: 1px solid var(--line); border-radius: 6px; padding: 9px 12px; font: inherit; cursor: pointer; }
.step button { width: 100%; text-align: left; border-inline-start: 5px solid var(--muted); }
.step [data-role=suspect] { border-inline-start-color: var(--danger); }
.step [data-role=relay], .step [data-role=report] { border-inline-start-color: #da762b; }
.step [data-role=segment] { border-inline-start-color: #cca000; }
.step [data-role=success] { border-inline-start-color: var(--accent); }
.fault [aria-pressed=true] { box-shadow: inset 0 0 0 2px var(--accent); }
.fault aside { flex: 3 1 22rem; min-width: 0; border-inline-start: 2px solid var(--line); padding-inline-start: 12px; }
.propagation { color: var(--danger); }
.association { border-bottom: 1px dashed var(--muted); }
.fault summary { cursor: pointer; padding-block: 6px; }
@media(max-width:600px){ .calls:not(.list) .step:has(.parents span){margin:0} }
</style>
