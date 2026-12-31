<script setup lang="ts">
import { computed, nextTick, shallowRef } from 'vue'
import { sourceStates, type Analysis, type Evidence, type Coverage } from './detail'

const props = defineProps<{ evidence: Evidence[]; coverage: Coverage[]; analysis?: Analysis }>()
const deploymentStates = { complete: '已確認', ambiguous_version: '版本並存', snapshot_not_ready: '尚無正式快照' }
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
    return { item, nodes, inferred: /static|infer|推測|靜態/i.test([item.basis, item.summary].join(' ')) }
  }))
const isolated = computed(() => {
  const connected = new Set(links.value.flatMap(link => link.nodes.map(node => node.id)))
  return events.value.filter(item => !connected.has(item.id))
})
const references = computed(() => {
  const event = selected.value
  if (!event) return []
  return props.evidence.filter(item => (item.kind === 'deployment' || item.kind === 'location') &&
    item.relatedIds?.includes(event.id))
})
const deployments = computed(() => references.value.filter(item => item.kind === 'deployment'))
const locations = computed(() => references.value.filter(item => item.kind === 'location'))
const hypotheses = computed(() => {
  const event = selected.value
  if (!event) return []
  const ids = new Set([event.id, ...references.value.map(item => item.id)])
  for (const { item, nodes } of links.value) {
    if (item.kind === 'link' && nodes.includes(event)) ids.add(item.id)
  }
  return props.analysis?.hypotheses.filter(item => [...item.support, ...item.against].some(id => ids.has(id))) ?? []
})

function focusEvent(node: Evidence) {
  service.value = node.service ?? ''
  selectedId.value = node.id
}

const names = { event: '事件', location: '程式位置', deployment: '部署', link: '關聯' }
const cite = (id: string) => {
  const item = byId.value.get(id)
  return item ? `${names[item.kind]} · ${item.service || '未知服務'} · ${item.summary}` : id
}
const statements = computed(() => {
  const { facts = [], impact } = props.analysis ?? {}
  return [...facts.map(fact => ({ label: '事實', fact })), ...(impact ? [{ label: '影響範圍', fact: impact }] : [])]
})
const findings = computed(() => props.analysis?.hypotheses.map(item => ({
  item, sides: [{ label: '支持證據', ids: item.support }, { label: '反對證據', ids: item.against }],
})) ?? [])

// A location is only listed under the event it belongs to.
async function openCitation(id: string) {
  const item = byId.value.get(id)
  const event = item?.kind === 'event' ? item : item?.relatedIds?.map(key => byId.value.get(key)).find(node => node?.kind === 'event')
  if (!item || !event) return
  focusEvent(event)
  await nextTick()
  const target = document.getElementById('evidence-' + id)
  target?.scrollIntoView({ block: 'center' })
  target?.focus({ preventScroll: true })
}
</script>

<template>
  <section v-if="analysis" class="ds-panel" aria-label="分析結果">
    <h2>分析結果 · 初步研判</h2>
    <p>{{ analysis.summary }}</p>
    <h3>事實</h3>
    <p v-if="!statements.length">尚無可引用的事實。</p>
    <article v-for="({ label, fact }, index) in statements" :key="index">
      <div>{{ label }}　{{ fact.statement }}</div>
      <div class="citations">
        <button v-for="id in fact.evidenceIds" :key="id" @click="openCitation(id)">{{ cite(id) }}</button>
      </div>
    </article>
    <h3>原因假設</h3>
    <p v-if="!findings.length">證據不足，尚無可引用的假設。</p>
    <article v-for="({ item, sides }, index) in findings" :key="index">
      <strong>{{ item.cause }}</strong>
      <div>信心　{{ item.confidence }}　疑似系統　{{ item.suspectedSystem }}</div>
      <div>判斷依據　{{ item.basis }}</div>
      <div v-if="item.counterpoint">反證說明　{{ item.counterpoint }}</div>
      <template v-for="{ label, ids } in sides" :key="label">
        <div>{{ label }}<template v-if="!ids.length">　尚未提供</template></div>
        <div class="citations">
          <button v-for="id in ids" :key="id" @click="openCitation(id)">{{ cite(id) }}</button>
        </div>
      </template>
    </article>
    <template v-if="analysis.gaps.length">
      <h3>待補資料</h3>
      <ul><li v-for="gap in analysis.gaps" :key="gap">{{ gap }}</li></ul>
    </template>
    <template v-if="analysis.nextSteps.length">
      <h3>處理建議</h3>
      <ul><li v-for="step in analysis.nextSteps" :key="step">{{ step }}</li></ul>
    </template>
  </section>
  <section class="ds-panel">
    <h2>服務呼叫圖</h2>
    <p v-if="!events.length">尚無可查核的事件。</p>
    <div v-for="{ item, nodes, inferred } in links" :key="item.id" class="edge">
      <div class="nodes" :class="{ inferred }">
        <button v-for="node in nodes" :key="node.id" :aria-pressed="selected?.id === node.id"
          @click="openCitation(node.id)">{{ node.service || '未知服務' }} · {{ node.id }}</button>
      </div>
      <div v-if="item.kind === 'link' && item.basis">{{ item.summary }}</div>
      <div>{{ inferred ? '推測路徑，待查證' : '關聯依據' }} · {{ item.basis || item.summary }}</div>
      <div v-if="nodes.length < 2">缺少關聯端點</div>
    </div>
    <div class="isolated">
      <button v-for="node in isolated" :key="node.id" :aria-pressed="selected?.id === node.id"
        @click="openCitation(node.id)">{{ node.service || '未知服務' }} · {{ node.id }}</button>
    </div>
    <h2 id="timeline" tabindex="-1">事件時間線</h2>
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
      <h3 :id="'evidence-' + selected.id" tabindex="-1">事件證據 · {{ selected.id }}</h3>
      <b>{{ selected.service || '未知服務' }} · 事件時間　{{ selected.at || '未提供' }}</b>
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
      <h3>事發版本候選</h3>
      <p v-if="!deployments.length">尚無可查證的部署紀錄。</p>
      <article v-for="{ id, summary, basis, deployment, at } in deployments" :key="id">
        <strong>{{ summary }}</strong> · {{ id }}
        <div v-if="at">證據時間　{{ at }}</div>
        <template v-if="deployment">
          <div>部署狀態　{{ deploymentStates[deployment.status] }}</div>
          <div>部署時段　{{ deployment.startedAt || '起始時間未知' }} 至 {{ deployment.endedAt || '結束時間未提供' }}</div>
          <div>Commit　{{ deployment.commit || '未確認' }}</div>
          <div v-if="deployment.release">發行版本　{{ deployment.release }}</div>
          <div v-if="deployment.instance">實例　{{ deployment.instance }}</div>
          <div v-if="deployment.artifact">建置產物　{{ deployment.artifact }}</div>
        </template>
        <div v-if="basis">版本依據　{{ basis }}</div>
      </article>
      <h3>程式位置</h3>
      <p v-if="!locations.length">尚無可查證的程式位置。</p>
      <p v-else>靜態分析只指出可能路徑，實際是否執行仍待查證。</p>
      <article v-for="{ id, summary, basis, location, at } in locations" :id="'evidence-' + id" :key="id" tabindex="-1">
        <strong>{{ summary }}</strong> · {{ id }}
        <div v-if="at">證據時間　{{ at }}</div>
        <template v-if="location">
          <div>{{ location.service }} · Commit　{{ location.commit }}</div>
          <code>{{ location.file }}<template v-if="location.line != null">:{{ location.line }}</template> {{ location.symbol }}</code>
          <details>
            <summary>快照參照與摘要</summary>
            <div>{{ location.snapshotRef }}</div>
            <code>{{ location.digest }}</code>
          </details>
        </template>
        <div v-if="basis">定位依據　{{ basis }}</div>
      </article>
      <h3>相關假設與反證</h3>
      <p v-if="deployments.some(item => item.deployment?.status === 'ambiguous_version')">同時有其他版本提供服務。請比對事件的實例或建置產物，才能確認是哪一版。</p>
      <p v-else-if="locations.some(item => item.basis?.includes('raises'))">若執行軌跡顯示沒有進入拋錯分支，就能排除該位置。請核對同一請求的堆疊。</p>
      <p v-else-if="!hypotheses.length">尚無引用此事件或相關證據的假設。</p>
      <article v-for="(item, index) in hypotheses" :key="index">
        <strong>{{ item.cause }}</strong> · 信心 {{ item.confidence }}
        <div>假設依據　{{ item.basis }}</div>
        <div v-if="item.counterpoint">反證說明　{{ item.counterpoint }}</div>
        <div v-for="id in item.against" :key="id">反證　{{ id }} · {{ byId.get(id)?.summary || '無可讀摘要' }}</div>
        <div v-if="!item.against.length && !item.counterpoint">尚未提供反證。</div>
      </article>
    </div>
  </section>
</template>

<style scoped src="./detail.css"></style>
<style scoped>
button { font: inherit; color: inherit; background: var(--panel); border: 1px solid var(--line); border-radius: 8px; padding: 8px; text-align: left; cursor: pointer; overflow-wrap: anywhere; }
button[aria-pressed=true] { color: var(--accent); border-color: currentColor; background: var(--tint); }
.edge { margin-bottom: 14px; color: var(--muted); }
.nodes, .isolated { display: flex; align-items: center; gap: 24px; }
.isolated { flex-wrap: wrap; gap: 6px; margin-bottom: 20px; }
.citations { display: flex; flex-wrap: wrap; gap: 6px; margin-block: 6px; }
.nodes { overflow-x: auto; padding: 6px; }
.nodes button { position: relative; flex: 1; min-width: 6rem; }
.nodes button + button::before { content: ''; position: absolute; right: 100%; width: 24px; top: 50%; border-top: 2px solid var(--muted); }
.inferred button + button::before { border-top-style: dashed; }
.timeline { padding-left: 22px; max-height: 20rem; overflow: auto; }
.timeline li { color: var(--muted); padding: 4px; }
.timeline button { width: 100%; }
article { padding-block: 12px; border-top: 1px solid var(--line); line-height: 1.65; }
summary { cursor: pointer; color: var(--accent); }
</style>
