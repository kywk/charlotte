<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import type { FaultGraph, FaultNode } from './fault'

const props = defineProps<{ nodes: FaultNode[]; edges: FaultGraph['edges']; selected: string }>()
defineEmits<{ select: [id: string] }>()
const angle = shallowRef(20)
const tilt = shallowRef(10)
const layout = computed(() => {
  const positions = new Map<string, { x:number; y:number; z:number }>()
  const depth = new Map<string, number>()
  const rows = new Map<number,number>()
  function level(id:string, path:Set<string>):number {
    if (path.has(id) || path.size >= 16) return 0
    const known = depth.get(id)
    if (known != null) return known
    const parent = props.edges.find(e => e.to === id && e.kind === 'call')
    const value = parent ? 1 + level(parent.from, path.add(id)) : 0
    depth.set(id,value)
    return value
  }
  for (const node of props.nodes) {
    const col = level(node.id, new Set())
    const row = rows.get(col) ?? 0
    rows.set(col,row+1)
    positions.set(node.id,{ x:100+col*165,y:80+row*112,z:node.role === 'suspect' ? 70 : -row*15 })
  }
  const yaw = angle.value * Math.PI/180, pitch = tilt.value * Math.PI/180
  const points = new Map([...positions].map(([id,p]) => {
    const x = p.x*Math.cos(yaw) + p.z*Math.sin(yaw)
    const z = p.z*Math.cos(yaw) - p.x*Math.sin(yaw)
    return [id,{ x:x+80, y:p.y*Math.cos(pitch)-z*Math.sin(pitch)+120, z }]
  }))
  const lines = props.edges.flatMap(e => {
    const a = points.get(e.from), b = points.get(e.to)
    return a && b && e.kind !== 'association' ? [{a,b,kind:e.kind}] : []
  })
  const all = [...points.values()]
  return { points, lines, width:Math.max(360,...all.map(p=>p.x+120)), height:Math.max(260,...all.map(p=>p.y+60)) }
})
</script>

<template>
  <div>
    <label>旋轉 <input type="range" min="0" max="45" v-model.number="angle"></label>
    <label>俯角 <input type="range" min="0" max="35" v-model.number="tilt"></label>
    <div class="space" tabindex="0" aria-label="三維呼叫圖">
      <div :style="{width: layout.width+'px', height: layout.height+'px'}" class="scene">
        <svg width="100%" height="100%" aria-hidden="true">
          <line v-for="(l,i) in layout.lines" :key="i" :x1="l.a.x" :y1="l.a.y" :x2="l.b.x" :y2="l.b.y"
            :stroke="l.kind==='propagation'?'var(--danger)':'var(--muted)'" stroke-width="2" :stroke-dasharray="l.kind==='async'?'6 5':undefined" />
        </svg>
        <button v-for="n in nodes" :key="n.id" :aria-pressed="selected === n.id" @click="$emit('select', n.id)"
          :style="{left: layout.points.get(n.id)?.x+'px',top:layout.points.get(n.id)?.y+'px',transform:'translate(-50%,-50%) scale('+(1+Math.max(-.18,layout.points.get(n.id)!.z/1600))+')'}">
          {{ n.service || '未知服務' }} · {{ n.outcome }} {{ n.attempt }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.space { overflow: auto; max-height: 26rem; border:1px solid var(--line); }
.scene { position:relative; }
.scene button { position:absolute; width:135px; padding:8px; color:inherit; background:var(--panel); border:1px solid var(--muted); border-radius:8px; cursor:pointer; }
.scene [aria-pressed=true] { border:3px solid var(--accent); }
</style>
