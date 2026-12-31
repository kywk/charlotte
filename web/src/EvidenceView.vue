<script setup lang="ts">
import { computed, nextTick, shallowRef } from 'vue'
import { said, saidAll, t } from './i18n'
import { grounds, sourceStates, told, type Analysis, type Evidence, type Coverage } from './detail'

const props = defineProps<{ evidence: Evidence[]; coverage: Coverage[]; analysis?: Analysis }>()
const deploymentStates = { get complete() { return t('case.confirmed') }, get ambiguous_version() { return t('evidence.version.ambiguous') }, get snapshot_not_ready() { return t('evidence.version.noSnapshot') } }
// The service answers with these four words.
const levels = { get 高() { return t('evidence.level.high') }, get 中() { return t('evidence.level.medium') }, get 低() { return t('evidence.level.low') }, get 證據不足() { return t('evidence.level.insufficient') } }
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

const names = { get event() { return t('evidence.kind.event') }, get location() { return t('evidence.kind.location') }, get deployment() { return t('evidence.kind.deployment') }, get link() { return t('evidence.kind.link') } }
const describe = (id: string) => {
  const item = byId.value.get(id)
  return item && told(item)
}
const cite = (id: string) => {
  const item = byId.value.get(id)
  return item ? `${names[item.kind]} · ${item.service || t('fault.unknownService')} · ${told(item)}` : id
}
const statements = computed(() => {
  const { facts = [], impact } = props.analysis ?? {}
  return [...facts.map(fact => ({ label: t('evidence.fact'), fact })), ...(impact ? [{ label: t('evidence.impact'), fact: impact }] : [])]
})
const findings = computed(() => props.analysis?.hypotheses.map(item => ({
  item, sides: [{ label: t('evidence.support'), ids: item.support }, { label: t('evidence.against'), ids: item.against }],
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
  <section v-if="analysis" class="ds-panel" :aria-label="t('evidence.analysis')">
    <h2>{{ t('evidence.analysisTitle') }}</h2>
    <p>{{ said(analysis.summary, analysis.summaryCode) }}</p>
    <h3>{{ t('evidence.facts') }}</h3>
    <p v-if="!statements.length">{{ t('evidence.noFacts') }}</p>
    <article v-for="({ label, fact }, index) in statements" :key="index">
      <div>{{ label }}　{{ fact.statement }}</div>
      <div class="citations">
        <button v-for="id in fact.evidenceIds" :key="id" @click="openCitation(id)">{{ cite(id) }}</button>
      </div>
    </article>
    <h3>{{ t('evidence.hypotheses') }}</h3>
    <p v-if="!findings.length">{{ t('evidence.noHypotheses') }}</p>
    <article v-for="({ item, sides }, index) in findings" :key="index">
      <strong>{{ item.cause }}</strong>
      <div>{{ t('evidence.confidence', { level: levels[item.confidence] ?? item.confidence, system: item.suspectedSystem }) }}</div>
      <div>{{ t('evidence.basis', { text: item.basis }) }}</div>
      <div v-if="item.counterpoint">{{ t('evidence.counterpoint', { text: item.counterpoint }) }}</div>
      <template v-for="{ label, ids } in sides" :key="label">
        <div>{{ label }}<template v-if="!ids.length">　{{ t('evidence.notProvided') }}</template></div>
        <div class="citations">
          <button v-for="id in ids" :key="id" @click="openCitation(id)">{{ cite(id) }}</button>
        </div>
      </template>
    </article>
    <template v-if="analysis.gaps.length">
      <h3>{{ t('evidence.gaps') }}</h3>
      <ul><li v-for="gap in saidAll(analysis.gaps, analysis.gapCodes)" :key="gap">{{ gap }}</li></ul>
    </template>
    <template v-if="analysis.nextSteps.length">
      <h3>{{ t('evidence.steps') }}</h3>
      <ul><li v-for="step in saidAll(analysis.nextSteps, analysis.nextStepCodes)" :key="step">{{ step }}</li></ul>
    </template>
  </section>
  <section class="ds-panel">
    <h2>{{ t('evidence.graph') }}</h2>
    <p v-if="!events.length">{{ t('evidence.noEvents') }}</p>
    <div v-for="{ item, nodes, inferred } in links" :key="item.id" class="edge">
      <div class="nodes" :class="{ inferred }">
        <button v-for="node in nodes" :key="node.id" :aria-pressed="selected?.id === node.id"
          @click="openCitation(node.id)">{{ node.service || t('fault.unknownService') }} · {{ node.id }}</button>
      </div>
      <div v-if="item.kind === 'link' && item.basis">{{ told(item) }}</div>
      <div>{{ inferred ? t('evidence.inferred') : t('evidence.linkBasis') }} · {{ grounds(item) || told(item) }}</div>
      <div v-if="nodes.length < 2">{{ t('evidence.missingEnd') }}</div>
    </div>
    <div class="isolated">
      <button v-for="node in isolated" :key="node.id" :aria-pressed="selected?.id === node.id"
        @click="openCitation(node.id)">{{ node.service || t('fault.unknownService') }} · {{ node.id }}</button>
    </div>
    <h2 id="timeline" tabindex="-1">{{ t('evidence.timeline') }}</h2>
    <label>{{ t('evidence.filterService') }}
      <select v-model="service">
        <option value="">{{ t('evidence.allServices') }}</option>
        <option v-for="name in services" :key="name">{{ name }}</option>
      </select>
    </label>
    <ol class="timeline">
      <li v-for="item in timeline" :key="item.id">
        <button :aria-pressed="selected?.id === item.id" @click="selectedId = item.id">
          <time>{{ item.at }}</time> · {{ item.service }} · {{ told(item) }}
        </button>
      </li>
    </ol>
    <div v-if="selected" aria-live="polite">
      <h3 :id="'evidence-' + selected.id" tabindex="-1">{{ t('evidence.event', { id: selected.id }) }}</h3>
      <b>{{ t('evidence.eventAt', { service: selected.service || t('fault.unknownService'), at: selected.at || t('evidence.absent') }) }}</b>
      <p>{{ told(selected) }}</p>
      <p v-if="selected.basis">{{ t('evidence.identified', { text: grounds(selected) }) }}</p>
      <div v-for="{ phase, source } in selectedSources" :key="phase + ':' + source.sourceId">
        {{ phase === 'downstream' ? t('evidence.downstream') : t('evidence.entry') }} · {{ source.sourceId }} · {{ sourceStates[source.status] }}
      </div>
      <div v-if="!selectedSources.length && selected.sourceIds?.length">{{ t('evidence.source', { sources: selected.sourceIds.join(t('list.separator')) }) }}</div>
      <ul>
        <li v-for="origin in selected.origins" :key="JSON.stringify(origin)">
          {{ t('evidence.origin', { source: origin.sourceId, index: origin.index, document: origin.documentId }) }}
          <div>{{ t('evidence.originalTime', { at: origin.originalTime }) }}</div>
        </li>
      </ul>
      <h3>{{ t('evidence.versions') }}</h3>
      <p v-if="!deployments.length">{{ t('evidence.noDeployment') }}</p>
      <article v-for="{ item, id, deployment, at } in deployments.map(item => ({ ...item, item }))" :key="id">
        <strong>{{ told(item) }}</strong> · {{ id }}
        <div v-if="at">{{ t('evidence.at', { at }) }}</div>
        <template v-if="deployment">
          <div>{{ t('evidence.deployState', { state: deploymentStates[deployment.status] }) }}</div>
          <div>{{ t('evidence.deployPeriod', { from: deployment.startedAt || t('evidence.noStart'), to: deployment.endedAt || t('evidence.noEnd') }) }}</div>
          <div>Commit　{{ deployment.commit || t('evidence.unconfirmed') }}</div>
          <div v-if="deployment.release">{{ t('evidence.release', { name: deployment.release }) }}</div>
          <div v-if="deployment.instance">{{ t('evidence.instance', { name: deployment.instance }) }}</div>
          <div v-if="deployment.artifact">{{ t('evidence.artifact', { name: deployment.artifact }) }}</div>
        </template>
        <div v-if="item.basis">{{ t('evidence.versionBasis', { text: grounds(item) }) }}</div>
      </article>
      <h3>{{ t('evidence.kind.location') }}</h3>
      <p v-if="!locations.length">{{ t('evidence.noLocation') }}</p>
      <p v-else>{{ t('evidence.static') }}</p>
      <article v-for="{ item, id, location, at } in locations.map(item => ({ ...item, item }))" :id="'evidence-' + id" :key="id" tabindex="-1">
        <strong>{{ told(item) }}</strong> · {{ id }}
        <div v-if="at">{{ t('evidence.at', { at }) }}</div>
        <template v-if="location">
          <div>{{ location.service }} · Commit　{{ location.commit }}</div>
          <code>{{ location.file }}<template v-if="location.line != null">:{{ location.line }}</template> {{ location.symbol }}</code>
          <details>
            <summary>{{ t('evidence.snapshot') }}</summary>
            <div>{{ location.snapshotRef }}</div>
            <code>{{ location.digest }}</code>
          </details>
        </template>
        <div v-if="item.basis">{{ t('evidence.locationBasis', { text: grounds(item) }) }}</div>
      </article>
      <h3>{{ t('evidence.related') }}</h3>
      <p v-if="deployments.some(item => item.deployment?.status === 'ambiguous_version')">{{ t('evidence.otherVersions') }}</p>
      <p v-else-if="locations.some(item => item.basis?.includes('raises'))">{{ t('evidence.disprove') }}</p>
      <p v-else-if="!hypotheses.length">{{ t('evidence.noRelated') }}</p>
      <article v-for="(item, index) in hypotheses" :key="index">
        <strong>{{ item.cause }}</strong> {{ t('evidence.withConfidence', { level: levels[item.confidence] ?? item.confidence }) }}
        <div>{{ t('evidence.hypothesisBasis', { text: item.basis }) }}</div>
        <div v-if="item.counterpoint">{{ t('evidence.counterpoint', { text: item.counterpoint }) }}</div>
        <div v-for="id in item.against" :key="id">{{ t('evidence.counterItem', { id, text: describe(id) || t('evidence.noSummary') }) }}</div>
        <div v-if="!item.against.length && !item.counterpoint">{{ t('evidence.noCounter') }}</div>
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
