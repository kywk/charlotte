<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { sourceStates, type Evidence, type Coverage } from './detail'

const props = defineProps<{ evidence: Evidence[]; coverage: Coverage[] }>()
const selectedId = shallowRef('')
const service = shallowRef('')
const byId = computed(() => new Map(props.evidence.map(item => [item.id, item])))
const events = computed(() => props.evidence.filter(item => item.kind === 'event')
  .sort((a, b) => (a.at ? Date.parse(a.at) : Infinity) - (b.at ? Date.parse(b.at) : Infinity)))
const services = computed(() => [...new Set(events.value.map(item => item.service).filter((s): s is string => !!s))])
const timeline = computed(() => events.value.filter(item => !service.value || service.value === item.service))
const selected = computed(() => timeline.value.find(item => item.id === selectedId.value) ?? timeline.value[0])
const selectedSources = computed(() => {
  const ids = new Set([...(selected.value?.sourceIds ?? []), ...(selected.value?.origins ?? []).map(origin => origin.sourceId)])
  return props.coverage.flatMap(phase => (phase.sources ?? []).filter(source => ids.has(source.sourceId))
    .map(source => ({ phase: phase.phase, source })))
})
const links = computed(() => props.evidence.filter(item => item.kind === 'link' || (item.kind === 'event' && item.relatedIds?.length))
  .map(item => {
    const ids = item.kind === 'link' ? item.relatedIds ?? [] : [item.id, ...(item.relatedIds ?? [])]
    const nodes = ids.map(id => byId.value.get(id)).filter((node): node is Evidence => node?.kind === 'event')
    return { item, nodes, inferred: /static|infer|推測|靜態/i.test(item.basis ?? '') }
  }))
const isolated = computed(() => {
  const connected = new Set(links.value.flatMap(link => link.nodes.map(node => node.id)))
  return events.value.filter(item => !connected.has(item.id))
})
const references = computed(() => props.evidence.filter(item =>
  (item.kind === 'deployment' || item.kind === 'location') && selected.value &&
  (item.relatedIds?.includes(selected.value.id) || selected.value.relatedIds?.includes(item.id))))

function focusEvent(node: Evidence) {
  service.value = node.service ?? ''
  selectedId.value = node.id
}
</script>

<template>
  <section>
    <h2>服務呼叫圖</h2>
    <p v-if="!events.length">尚無可查核的事件。</p>
    <div v-for="{ item, nodes, inferred } in links" :key="item.id" class="edge">
      <div class="nodes" :class="{ inferred }">
        <button v-for="node in nodes" :key="node.id" :aria-pressed="selected?.id === node.id"
          @click="focusEvent(node)">{{ node.service || '未知服務' }} · {{ node.id }}</button>
      </div>
      <div v-if="item.kind === 'link' && item.basis">{{ item.summary }}</div>
      <div>{{ inferred ? '推測路徑，待查證' : '關聯依據' }} · {{ item.basis || item.summary }}</div>
      <div v-if="nodes.length < 2">缺少關聯端點</div>
    </div>
    <div class="isolated">
      <button v-for="node in isolated" :key="node.id" :aria-pressed="selected?.id === node.id"
        @click="focusEvent(node)">{{ node.service || '未知服務' }} · {{ node.id }}</button>
    </div>
    <h2>事件時間線</h2>
    <label>篩選服務
      <select v-model="service">
        <option value="">全部服務</option>
        <option v-for="name in services" :key="name">{{ name }}</option>
      </select>
    </label>
    <ol class="timeline">
      <li v-for="item in timeline" :key="item.id">
        <button :aria-pressed="selected?.id === item.id" @click="selectedId = item.id">
          <time>{{ item.at }}</time> · {{ item.service }} · {{ item.summary }}
        </button>
      </li>
    </ol>
    <div v-if="selected" aria-live="polite">
      <h3>事件證據 · {{ selected.id }}</h3>
      <b>{{ selected.service }} · {{ selected.at }}</b>
      <p>{{ selected.summary }}</p>
      <p v-if="selected.basis">辨識依據　{{ selected.basis }}</p>
      <div v-for="{ phase, source } in selectedSources" :key="phase + ':' + source.sourceId">
        {{ phase === 'downstream' ? '下游' : '入口' }} · {{ source.sourceId }} · {{ sourceStates[source.status] }}
      </div>
      <div v-if="!selectedSources.length && selected.sourceIds?.length">來源　{{ selected.sourceIds.join('、') }}</div>
      <ul>
        <li v-for="origin in selected.origins" :key="JSON.stringify(origin)">
          {{ origin.sourceId }} · 索引 {{ origin.index }} · 文件 {{ origin.documentId }}
          <div>原始時間　{{ origin.originalTime }}</div>
        </li>
      </ul>
      <div v-for="ref in references" :key="ref.id">
        {{ ref.summary }}
        <div v-if="ref.location">{{ ref.location.commit }} · {{ ref.location.file }} {{ ref.location.line }} {{ ref.location.symbol }}</div>
      </div>
    </div>
  </section>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
button { font: inherit; color: inherit; background: var(--panel); border: 1px solid var(--line); border-radius: 6px; padding: 8px; text-align: left; cursor: pointer; overflow-wrap: anywhere; }
button[aria-pressed=true] { color: var(--accent); border-color: currentColor; box-shadow: inset 0 0 0 1px currentColor; }
.edge { margin-bottom: 14px; color: var(--muted); }
.nodes, .isolated { display: flex; align-items: center; gap: 24px; }
.isolated { flex-wrap: wrap; gap: 6px; margin-bottom: 20px; }
.nodes { overflow-x: auto; padding: 6px; }
.nodes button { position: relative; flex: 1; min-width: 6rem; }
.nodes button + button::before { content: ''; position: absolute; right: 100%; width: 24px; top: 50%; border-top: 2px solid var(--muted); }
.inferred button + button::before { border-top-style: dashed; }
.timeline { padding-left: 22px; max-height: 20rem; overflow: auto; }
.timeline li { color: var(--muted); padding: 4px; }
.timeline button { width: 100%; }
</style>
