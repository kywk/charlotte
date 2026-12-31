<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { t } from './i18n'
import type { FaultGraph, FaultNode } from './fault'

const props = defineProps<{
  nodes: FaultNode[]; edges: FaultGraph['edges']; selected: string; spatial: boolean
  roles: Record<string, string>
}>()
defineEmits<{ select: [id: string] }>()
const angle = shallowRef(22)
const tilt = shallowRef(18)
const viewport = ref<HTMLElement>()
const topology = computed(() => {
  const depth = new Map<string, number>()
  const rows = new Map<number, number>()
  // Only observed calls define the hierarchy. A shared trace is not a call.
  function level(id: string, path = new Set<string>()): number {
    if (path.has(id) || path.size >= 16) return 0
    const known = depth.get(id)
    if (known != null) return known
    const parent = props.edges.find(e => e.to === id && e.kind === 'call')
    const value = parent ? 1 + level(parent.from, path.add(id)) : 0
    depth.set(id, value)
    return value
  }
  const ordered = props.nodes.slice().sort((a, b) => level(a.id) - level(b.id) ||
    Number(a.role === 'success') - Number(b.role === 'success'))
  const placed = ordered.map(node => {
    const col = level(node.id)
    const row = rows.get(col) ?? 0
    rows.set(col, row + 1)
    return { node, col, row }
  })
  return { ordered, placed }
})

const layout = computed(() => {
  const { ordered, placed } = topology.value
  const yaw = props.spatial ? angle.value * Math.PI / 180 : 0
  const pitch = props.spatial ? tilt.value * Math.PI / 180 : 0
  const points = new Map(placed.map(({ node, col, row }) => {
    const x = col * 204
    const z = node.role === 'suspect' ? 48 : 0
    const depth = z * Math.cos(yaw) - x * Math.sin(yaw)
    return [node.id, {
      x: 93 + x * Math.cos(yaw) + z * Math.sin(yaw),
      y: 78 + row * 126 * Math.cos(pitch) - depth * Math.sin(pitch),
      scale: 1 + Math.max(-.15, depth / 1600),
    }]
  }))
  const lines = props.edges.flatMap(e => {
    const a = points.get(e.from), b = points.get(e.to)
    if (!a || !b || e.kind === 'association') return []
    const direction = b.x >= a.x ? 1 : -1
    const back = e.kind === 'propagation'
    const x1 = a.x + direction * 71 * a.scale
    const x2 = b.x - direction * (71 * b.scale + 3)
    const y1 = a.y + (back ? 13 : -9), y2 = b.y + (back ? 13 : -9)
    const mid = (x1+x2)/2
    return [{ kind:e.kind, path:`M${x1} ${y1} C${mid} ${y1},${mid} ${y2},${x2} ${y2}`,
      tip:`M${x2-direction*6} ${y2-4} L${x2} ${y2} L${x2-direction*6} ${y2+4}` }]
  })
  const all = [...points.values()]
  return { ordered, points, lines, width:Math.max(200,...all.map(p=>p.x+95)), height:Math.max(166,...all.map(p=>p.y+78)) }
})
function resetView() {
  angle.value = 22
  tilt.value = 18
}
function centerSelection() {
  const el = viewport.value, point = layout.value.points.get(props.selected)
  if (!el || !point) return
  el.scrollTo({left:point.x - el.clientWidth/2,top:point.y - el.clientHeight/2})
}
onMounted(centerSelection)
watch([() => props.selected, () => props.spatial, () => props.nodes], centerSelection, { flush:'post' })
</script>

<template>
  <div>
    <div v-if="spatial" class="controls">
      <label>{{ t('fault.rotate') }} <input type="range" min="0" max="40" v-model.number="angle"></label>
      <label>{{ t('fault.tilt') }} <input type="range" min="0" max="35" v-model.number="tilt"></label>
      <button type="button" class="reset" @click="resetView">{{ t('fault.reset') }}</button>
    </div>
    <div ref="viewport" class="space" tabindex="0" :aria-label="spatial ? t('fault.graph3d') : t('fault.graph2d')">
      <div class="scene" :style="{width: layout.width+'px', height: layout.height+'px'}">
        <svg width="100%" height="100%" aria-hidden="true" fill="none" stroke-width="2">
          <g v-for="(line,i) in layout.lines" :key="i" :class="line.kind">
            <path :d="line.path" :stroke-dasharray="line.kind==='call' ? undefined : '5 4'" />
            <path :d="line.tip" />
          </g>
        </svg>
        <button v-for="n in layout.ordered" :key="n.id" :aria-pressed="selected === n.id" @click="$emit('select', n.id)"
          :data-role="n.role" :title="[n.service,n.operationId,n.attempt].filter(Boolean).join(' · ')"
          :style="{left: layout.points.get(n.id)?.x+'px',top:layout.points.get(n.id)?.y+'px',transform:'translate(-50%,-50%) scale('+layout.points.get(n.id)!.scale+')'}">
          <strong>{{ n.service || t('fault.unknownService') }} · {{ roles[n.role] }}</strong>
          <span>{{ n.operationId || t('fault.unknownOperation') }}</span>
          <span v-if="n.attempt">{{ t('fault.attempt', { n: n.attempt }) }}</span>
        </button>
      </div>
    </div>
    <div class="key">
      <span><i></i>{{ t('fault.link.call') }}</span><span class="error"><i></i>{{ t('fault.errorPropagation') }}</span>
      <span v-if="layout.lines.some(l=>l.kind==='async')"><i class="async"></i>{{ t('fault.link.async') }}</span>

    </div>
  </div>
</template>

<style scoped>
.controls,.controls label,.key,.key span { display:flex; align-items:center; flex-wrap:wrap; gap:8px; }
.controls label { margin:0 8px 10px 0; }
.controls input { width:100px; }
.controls .reset { position:static; width:auto; padding:4px 10px; margin-bottom:10px; font-size:13px; cursor:pointer; }
.space { overflow:auto; max-height:340px; border:1px solid var(--line); border-radius:9px;
  background:var(--soft); }
.scene { position:relative; margin:auto; }
.scene svg { stroke:var(--muted); }
.propagation { stroke:var(--danger); }
button { position:absolute; width:142px; padding:12px; text-align:left; color:inherit; background:var(--panel);
  border:1px solid var(--field); border-radius:9px; font:inherit; }
button>* { display:block; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
/* The role is a status, so it wraps instead of being cut. */
button strong { white-space:normal; overflow-wrap:anywhere; }
button span { font-size:13px; margin-top:3px; }
button:hover { border-color:var(--accent); }
button[aria-pressed=true] { outline:2px solid var(--accent); outline-offset:2px; }
[data-role=suspect] { color:var(--danger); border-color:currentColor; background:color-mix(in srgb,var(--danger) 6%,var(--panel)); }
[data-role=suspect][aria-pressed=true] { outline-color:var(--danger); }
[data-role=relay] strong,[data-role=report] strong { color:var(--warn); }
[data-role=success],.ok { color:var(--ok); }
.key { gap:18px; font-size:13px; color:var(--muted); padding-top:9px; }
.key i { width:22px; border-top:2px solid; }
.key .error { color:var(--danger); }
.key .error i,.key i.async { border-top-style:dashed; }
</style>
